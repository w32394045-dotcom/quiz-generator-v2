package agent

import (
	"context"
	"fmt"
	"strings"

	"quiz-generator/internal/provider"
)

// 子 agent 审查维度清单（精致模式注入审查 Prompt）。
const genReviewDimensions = `1. 难度匹配：逐题判断是否与要求的难度等级一致（对照审查上下文中的"难度"）——
   简单：直接套用基础知识/单一公式即可作答，单步运算，无陷阱
   中等：需 1-2 步推理、或综合两个知识点、或少量计算
   困难：需多步推理、知识综合运用、或有隐藏条件需要挖掘
   地狱：接近竞赛/压轴题，需巧妙的构造、多知识点交叉或非常规思路
   若题目过浅（简单题冒充难题）或过深（超出该难度），明确指出并给出修正方向
2. 模糊性：题干是否存在歧义、条件缺失、表述不清（如"求…的值"未指明变量）
3. 重复性：题目之间是否高度重复（同题同问、仅换数字）
4. 单选正确性：选择题是否恰好只有一个正确答案（逐题验证）
5. 选项质量：干扰项是否缺乏迷惑性（如明显离谱、字数悬殊、全是"以上都对"）
6. 填空唯一性：填空题答案是否唯一确定（多解时必须说明范围）
7. 语法拼写：中英文拼写、语法、标点错误
8. 知识点覆盖：整体考察点是否过度集中于单一知识点
9. 学段适配：是否符合该学段/年级的认知水平与知识范围
10. LaTeX 语法：公式是否合法（上下标花括号配对、不残缺）
11. 答案准确：答案是否真实正确（必要时实际解一遍）
12. 解析质量：解析是否清晰、与答案一致、有推导过程
13. 分值合理：整套试卷/每题分值是否符合该学段的卷面标准（小学100/初中中考/高中高考/大学100）
14. 类型一致：JSON type 与题目实际形态是否一致（如选择题必须 type=choice）
15. SVG 合法：图形题 SVG 是否带 viewBox、标签配对、可正常显示`

const gradeReviewDimensions = `1. 判分正确：每题对错判断与答案比对是否准确
2. 分值一致：score 是否不超过该题满分，max_score 是否与题面一致
3. 反馈质量：每题 feedback 是否具体、指出错因、给出改进建议（而非笼统"回答错误"）
4. 宽容度：对接近正确的答案（如单位漏写、括号差异）是否过于严苛
5. 评语态度：整体 comment 是否温和、鼓励、有启发性
6. 总分核算：total_score / max_score 是否等于各题之和
7. 覆盖完整：items 是否覆盖所有题目、id 是否对应`

// Reviewer 是子 agent 审查器：隔离上下文，只接收审查材料。
type Reviewer struct {
	provider provider.Provider
	model    string
}

func NewReviewer(p provider.Provider, model string) *Reviewer {
	return &Reviewer{provider: p, model: model}
}

// Review 对给定内容做一次审查，返回逐题问题清单文本。
// kind: gen / grade。params 用于说明难度/学段等上下文（不含主模型历史）。
// onDelta 可选：实时转发审查输出（终端流显示）。
func (r *Reviewer) Review(ctx context.Context, kind, content string, params map[string]string, onDelta func(string)) (string, error) {
	system, user := BuildReviewPrompt(kind, content, params)
	var sb strings.Builder
	err := r.provider.ChatStream(ctx, []provider.ChatMessage{
		{Role: "user", Content: user},
	}, system, provider.ChatOptions{
		Model: r.model,
		OnDelta: func(d string) {
			sb.WriteString(d)
			if onDelta != nil {
				onDelta(d)
			}
		},
	})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(sb.String()), nil
}

// BuildReviewPrompt 构建审查 Prompt（子 agent 只看这里的内容）。
func BuildReviewPrompt(kind, content string, params map[string]string) (system, user string) {
	if kind == "grade" {
		system = `你是试卷批改质量审查专家。请审查下面的批改结果，只输出问题清单，不要修改批改内容。
审查维度：
` + gradeReviewDimensions + `

输出格式（每条一行，可多行）：
[题号或"全局"] [维度标签] 问题描述与改进建议
例：
[3] [分值一致] 第3题满分5分但 max_score 写了6
[全局] [总分核算] total_score=14 但各题之和=13

如果全部合格，只输出一行：PASS`
	} else {
		system = `你是试卷质量审查专家。请逐题审查下面的试卷 JSON，只输出问题清单，不要修改题目、不要输出题目内容。
审查维度：
` + genReviewDimensions + `

输出格式（每条一行，可多行）：
[题号或"全局"] [维度标签] 问题描述与改进建议
例：
[2] [模糊性] 题干未说明x取值范围
[3] [单选正确性] 选项B与D都正确
[全局] [重复性] 第1题与第4题考察完全相同的知识点

如果全部合格，只输出一行：PASS`
	}

	var sb strings.Builder
	sb.WriteString("请审查以下内容：\n\n")
	sb.WriteString(content)
	sb.WriteString("\n\n审查上下文：\n")
	for k, v := range params {
		sb.WriteString(fmt.Sprintf("- %s: %s\n", k, v))
	}
	sb.WriteString("\n请按输出格式给出审查结果。")
	return system, sb.String()
}
