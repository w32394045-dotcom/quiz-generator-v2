package agent

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"quiz-generator/internal/provider"
)

// Orchestrator 精致模式编排器：主模型生成 → 子 agent 审查 → 修正 → 循环 → 经验整理。
type Orchestrator struct {
	Provider  provider.Provider
	Model     string // 模型（空 = provider 默认）
	Rounds    int    // 审查轮数 2-20
	Memory    *Memory
	Kind      string // gen / grade
	Recorder  *ProgressRecorder // 实时进度（可为 nil）
	SearchContext string // 联网搜索资料（修正轮保留，防止修正时丢掉资料来源）
}

func NewOrchestrator(p provider.Provider, model string, rounds int, mem *Memory, kind string, recorder *ProgressRecorder) *Orchestrator {
	return &Orchestrator{Provider: p, Model: model, Rounds: rounds, Memory: mem, Kind: kind, Recorder: recorder}
}

func (o *Orchestrator) rec(kind, msg string) {
	if o.Recorder != nil {
		o.Recorder.Emit(kind, msg)
	}
}

// jsonStreamer 由支持实时流的 provider 实现（类型断言，不改 Provider 接口）。
type jsonStreamer interface {
	JSONChatStream(ctx context.Context, system, user string, onDelta, onCot func(string)) (string, error)
}

// jsonChat 主模型调用：优先流式（实时吐字），否则回退 JSONChat。
func (o *Orchestrator) jsonChat(ctx context.Context, label, system, user string) (string, error) {
	if o.Recorder != nil {
		o.Recorder.StreamStart("main", label)
	}
	var text string
	var err error
	if js, ok := o.Provider.(jsonStreamer); ok {
		text, err = js.JSONChatStream(ctx, system, user, func(d string) {
			if o.Recorder != nil {
				o.Recorder.StreamAppend(d)
			}
		}, func(c string) {
			if o.Recorder != nil {
				o.Recorder.StreamAppendCot(c)
			}
		})
	} else {
		text, err = o.JSONChat(ctx, system, user)
	}
	if o.Recorder != nil {
		o.Recorder.StreamEnd()
	}
	return text, err
}

// RefineGen 精致出题：第一稿 → 审查 → 修正循环 → 最终 JSON。
// params 描述难度/学段等，reviewLog 收集所有审查反馈供经验整理。
func (o *Orchestrator) RefineGen(ctx context.Context, firstSystem, firstUser string, params map[string]string) (string, error) {
	reviewer := NewReviewer(o.Provider, o.Model)
	var reviewLog []string

	// 第一稿（强制 JSON，带 2 次重试）
	o.rec("main", "主模型开始生成第 1 稿…")
	var text string
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if attempt > 0 {
			o.rec("main", fmt.Sprintf("第 1 稿重试 %d/2（上次：%v）", attempt, err))
		}
		text, err = o.jsonChat(ctx, "第 1 稿生成", firstSystem, firstUser)
		if err != nil {
			continue
		}
		if _, perr := provider.ParseQuizJSON(text); perr != nil {
			err = perr
			continue
		}
		break
	}
	if err != nil {
		o.rec("error", "第 1 稿生成失败："+err.Error())
		return "", err
	}
	o.rec("main", "第 1 稿完成，进入审查循环")

	// 审查 → 修正循环
	for round := 1; round <= o.Rounds; round++ {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		log.Printf("[agent] %s 审查轮 %d/%d", o.Kind, round, o.Rounds)
		o.rec("review", fmt.Sprintf("子Agent 审查轮 %d/%d 开始…", round, o.Rounds))
		feedback, err := o.reviewWithStream(ctx, reviewer, "gen", fmt.Sprintf("子Agent 审查轮 %d/%d", round, o.Rounds), text, params)
		if err != nil {
			log.Printf("[agent] 审查轮 %d 失败: %v（跳过本轮）", round, err)
			o.rec("review", fmt.Sprintf("审查轮 %d 失败（%v），跳过", round, err))
			continue
		}
		o.rec("review", fmt.Sprintf("子Agent 审查轮 %d/%d 完成", round, o.Rounds))
		reviewLog = append(reviewLog, fmt.Sprintf("=== 审查轮 %d ===\n%s", round, feedback))
		if strings.Contains(feedback, "PASS") && len(strings.Split(feedback, "\n")) <= 1 {
			log.Printf("[agent] 审查轮 %d PASS，提前结束", round)
			o.rec("review", "审查结果 PASS，提前结束循环")
			break
		}
		// 主模型修正：接收反馈 → 重新输出完整 JSON
		o.rec("revise", fmt.Sprintf("主模型修正轮 %d 开始…", round))
		reviseUser := fmt.Sprintf(`以下是审查专家对上一版试卷的反馈意见，请逐条修正后重新输出完整试卷 JSON（仍严格遵循原格式要求）：

%s

修正后输出完整 JSON，不要输出解释。`, feedback)
		if o.SearchContext != "" {
			reviseUser += "\n\n【已联网搜索资料】修正时请继续依据这些资料（首稿的联网来源），source 字段保持标注来源标题：\n" + o.SearchContext
		}
		text, err = o.jsonChat(ctx, fmt.Sprintf("修正轮 %d", round), firstSystem, reviseUser)
		if err != nil {
			log.Printf("[agent] 修正轮 %d 失败: %v", round, err)
			o.rec("revise", fmt.Sprintf("修正轮 %d 失败（%v）", round, err))
			continue
		}
		if _, err := provider.ParseQuizJSON(text); err != nil {
			log.Printf("[agent] 修正轮 %d 输出解析失败，保留上一版", round)
			o.rec("revise", "修正轮输出解析失败，保留上一版")
		} else {
			o.rec("revise", fmt.Sprintf("修正轮 %d 完成", round))
		}
	}

	// 经验整理（全量重写 memory）
	o.rec("memory", "经验整理（子Agent 审查教训 + 自查经验合并）…")
	o.updateMemory(ctx, text, reviewLog)
	o.rec("memory", "经验已更新")
	return text, nil
}

// RefineGrade 精致批改：首稿批改 → 审查 → 修正循环 → 最终结果。
func (o *Orchestrator) RefineGrade(ctx context.Context, firstSystem, firstUser string, params map[string]string) (string, error) {
	reviewer := NewReviewer(o.Provider, o.Model)
	var reviewLog []string

	o.rec("main", "主模型开始批改…")
	var text string
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if attempt > 0 {
			o.rec("main", fmt.Sprintf("批改首稿重试 %d/2（上次：%v）", attempt, err))
		}
		text, err = o.jsonChat(ctx, "批改首稿", firstSystem, firstUser)
		if err != nil {
			continue
		}
		if _, perr := provider.ParseGradeJSON(text); perr != nil {
			err = perr
			continue
		}
		break
	}
	if err != nil {
		o.rec("error", "批改首稿失败："+err.Error())
		return "", err
	}
	o.rec("main", "批改首稿完成，进入审查循环")

	for round := 1; round <= o.Rounds; round++ {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		log.Printf("[agent] %s 审查轮 %d/%d", o.Kind, round, o.Rounds)
		o.rec("review", fmt.Sprintf("子Agent 审查轮 %d/%d 开始…", round, o.Rounds))
		feedback, err := o.reviewWithStream(ctx, reviewer, "grade", fmt.Sprintf("子Agent 审查轮 %d/%d", round, o.Rounds), text, params)
		if err != nil {
			log.Printf("[agent] 审查轮 %d 失败: %v（跳过本轮）", round, err)
			o.rec("review", fmt.Sprintf("审查轮 %d 失败（%v），跳过", round, err))
			continue
		}
		o.rec("review", fmt.Sprintf("子Agent 审查轮 %d/%d 完成", round, o.Rounds))
		reviewLog = append(reviewLog, fmt.Sprintf("=== 审查轮 %d ===\n%s", round, feedback))
		if strings.Contains(feedback, "PASS") && len(strings.Split(feedback, "\n")) <= 1 {
			log.Printf("[agent] 审查轮 %d PASS，提前结束", round)
			o.rec("review", "审查结果 PASS，提前结束循环")
			break
		}
		o.rec("revise", fmt.Sprintf("主模型修正轮 %d 开始…", round))
		reviseUser := fmt.Sprintf(`以下是审查专家对批改结果的反馈意见，请逐条修正后重新输出完整批改结果 JSON（仍严格遵循原格式要求）：

%s

修正后输出完整 JSON，不要输出解释。`, feedback)
		text, err = o.jsonChat(ctx, fmt.Sprintf("批改修正轮 %d", round), firstSystem, reviseUser)
		if err != nil {
			log.Printf("[agent] 批改修正轮 %d 失败: %v", round, err)
			o.rec("revise", fmt.Sprintf("修正轮 %d 失败（%v）", round, err))
			continue
		}
		if _, err := provider.ParseGradeJSON(text); err != nil {
			log.Printf("[agent] 批改修正轮 %d 输出解析失败，保留上一版", round)
			o.rec("revise", "修正轮输出解析失败，保留上一版")
		} else {
			o.rec("revise", fmt.Sprintf("修正轮 %d 完成", round))
		}
	}

	o.rec("memory", "经验整理（子Agent 审查教训 + 自查经验合并）…")
	o.updateMemory(ctx, text, reviewLog)
	o.rec("memory", "经验已更新")
	return text, nil
}

// reviewWithStream 执行审查并把子 agent 输出实时流入 recorder。
func (o *Orchestrator) reviewWithStream(ctx context.Context, reviewer *Reviewer, kind, label, content string, params map[string]string) (string, error) {
	if o.Recorder != nil {
		o.Recorder.StreamStart("review", label)
	}
	feedback, err := reviewer.Review(ctx, kind, content, params, func(d string) {
		if o.Recorder != nil {
			o.Recorder.StreamAppend(d)
		}
	})
	if o.Recorder != nil {
		o.Recorder.StreamEnd()
	}
	return feedback, err
}

// QuickGen 快速出题：带实时流记录 + 2 次重试（快速模式用）。
func (o *Orchestrator) QuickGen(ctx context.Context, system, user string) (string, error) {
	o.rec("main", "主模型开始生成…")
	var text string
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if attempt > 0 {
			o.rec("main", fmt.Sprintf("生成重试 %d/2（上次：%v）", attempt, err))
		}
		text, err = o.jsonChat(ctx, "生成", system, user)
		if err != nil {
			continue
		}
		if _, perr := provider.ParseQuizJSON(text); perr != nil {
			err = perr
			continue
		}
		break
	}
	if err != nil {
		o.rec("error", "生成失败："+err.Error())
		return "", err
	}
	o.rec("main", "生成完成")
	return text, nil
}

// QuickGrade 快速批改：带实时流记录 + 2 次重试。
func (o *Orchestrator) QuickGrade(ctx context.Context, system, user string) (string, error) {
	o.rec("main", "主模型开始批改…")
	var text string
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if attempt > 0 {
			o.rec("main", fmt.Sprintf("批改重试 %d/2（上次：%v）", attempt, err))
		}
		text, err = o.jsonChat(ctx, "批改", system, user)
		if err != nil {
			continue
		}
		if _, perr := provider.ParseGradeJSON(text); perr != nil {
			err = perr
			continue
		}
		break
	}
	if err != nil {
		o.rec("error", "批改失败："+err.Error())
		return "", err
	}
	o.rec("main", "批改完成")
	return text, nil
}

// JSONChat 主模型强制 JSON 调用（同 provider 默认模型）。
func (o *Orchestrator) JSONChat(ctx context.Context, system, user string) (string, error) {
	return o.Provider.JSONChat(ctx, system, user)
}

// updateMemory 用主模型把旧经验 + 全部审查反馈整理为完整新经验文件。
// 保护约束内置于 Prompt：合并同类、不丢旧经验、控制 token。
// 全程持有 Memory 锁：多用户并发精致任务共享同一经验文件，
// 若无锁则 读→改→写 竞态会导致后写覆盖先写、丢失一方经验。
func (o *Orchestrator) updateMemory(ctx context.Context, output string, reviewLog []string) {
	if o.Memory == nil {
		return
	}
	o.Memory.Lock()
	defer o.Memory.Unlock()
	old, err := o.Memory.Read()
	if err != nil {
		log.Printf("[agent] 读取经验失败: %v", err)
		return
	}
	label := "出题"
	if o.Kind == "grade" {
		label = "批改"
	}
	system := fmt.Sprintf(`你是经验整理助手。请把【旧经验】和【本次%s的自我反思】以及【子Agent审查发现的问题】合并整理为一份新的经验文件。
硬性规则：
- 只保留原则、模式与教训，不记录具体题目的答案或内容
- 同类问题只保留最新/最精炼的一条（合并而非追加）
- 不要删除任何旧条目，除非你同时将其精炼为更好的一条
- 总 token 数必须控制在 %d tokens 以内（超出则进一步精炼，宁可精简表述也不删条目）
- 输出格式为纯 Markdown：
  # %s经验与审查教训 (%s Memory)
  > 当前: ~N tokens / 上限 %d tokens
  > 最后更新: %s
  ## 模型自查经验
  - [维度标签] 问题描述 → 改进建议
  ## 子Agent审查教训
  - [维度标签] 问题描述 → 改进建议
- 只输出 Markdown 正文，不要输出任何解释或代码块标记`, label, o.Memory.Limit(), label, strings.ToUpper(o.Kind[:1])+o.Kind[1:], o.Memory.Limit(), time.Now().Format("2006-01-02 15:04"))

	user := fmt.Sprintf("【旧经验】\n%s\n\n【本次%s输出概要】\n%s\n\n【子Agent审查发现的问题（全部轮次）】\n%s",
		old, label, truncate(output, 1200), strings.Join(reviewLog, "\n\n"))

	var sb strings.Builder
	if o.Recorder != nil {
		o.Recorder.StreamStart("memory", "经验整理")
	}
	err = o.Provider.ChatStream(ctx, []provider.ChatMessage{{Role: "user", Content: user}}, system, provider.ChatOptions{
		Model: o.Model,
		OnDelta: func(d string) {
			sb.WriteString(d)
			if o.Recorder != nil {
				o.Recorder.StreamAppend(d)
			}
		},
	})
	if o.Recorder != nil {
		o.Recorder.StreamEnd()
	}
	if err != nil {
		log.Printf("[agent] 经验整理失败: %v", err)
		return
	}
	newMem := strings.TrimSpace(sb.String())
	if newMem == "" || !strings.Contains(newMem, "#") {
		log.Printf("[agent] 经验整理输出异常，保留旧经验")
		return
	}
	// 裁剪可能的多余解释（取第一个 # 到结尾）
	if i := strings.Index(newMem, "#"); i > 0 {
		newMem = newMem[i:]
	}
	if err := o.Memory.Write(newMem); err != nil {
		log.Printf("[agent] 写经验失败: %v", err)
		return
	}
	log.Printf("[agent] 经验已更新（%d tokens，上限 %d）", TokenCount(newMem), o.Memory.Limit())
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}
