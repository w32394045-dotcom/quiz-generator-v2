package provider

import (
	"fmt"
	"strings"
)

// SystemPrompt is the fixed role instruction shared by every provider.
// It must contain the word "JSON" and the schema sample so that
// json_object response formats and JSON prefill behave reliably.
const SystemPrompt = `你是一位经验丰富的专业出题老师，擅长根据学生的学段和学科命制高质量题目。
你必须严格按照下面的 JSON 格式输出题目，只输出 JSON，不要输出任何解释、前言或 markdown 代码块。

JSON 格式（唯一允许的输出格式）:
` + JSONSchema + `

字段说明:
- type: 只能是 "choice"(选择题) "fill"(填空题) "essay"(问答题) 或 "image"(图形题)
- choice 类型必须有 4 个选项，且 answer 为正确选项的字母（如 "B"）
- fill 类型 options 为空数组，answer 为填空答案
- essay 类型 options 为空数组，answer 为参考答案要点
- image(图形题) 类型必须提供 svg 字段：输出标准 SVG 代码（<svg viewBox="0 0 400 300" xmlns="http://www.w3.org/2000/svg">...</svg>），用 <line>/<circle>/<polygon>/<path>/<text> 等基础元素绘制几何图形/函数图像，必须带 viewBox，颜色用黑/灰/红等基础色
- analysis 给出详细解析，帮助学生理解
- source 一般留空字符串
- score 为每题分值（仅整套试卷模式必须提供，练习模式可省略）
- id 从 1 开始连续编号（整套试卷模式按大题顺序全局连续编号）
- 题目必须贴合指定学段的认知水平，难度符合要求
- 答案必须准确无误，解析必须与答案一致
- LaTeX 公式必须规范：上下标用花括号（如 $x_{1}$、$x^{2}$），括号严格配对（如 \left\{ ... \right\} 或 \{ ... \}），禁止输出残缺的 { } 或 _ ^ 后缺内容的写法

联网搜索规则（动态状态，每次请求由用户消息中的标记决定）:
- 当用户消息包含【已联网搜索】标记和参考资料块时，代表你已通过实时网络搜索获得最新资料。你必须优先采用资料中的真实事实、数据、时政与最新信息；时效性内容（最新政策、科技进展、新闻事件、当前数据）必须取材于资料，不得凭记忆编造；资料不足时可结合自身知识补充，但不得与资料矛盾；并在每道用了资料的题目 source 字段填写来源标题。
- 当用户消息没有【已联网搜索】标记时，代表本次未联网（或未检索到资料），你只能使用自身知识出题，不得声称联网或编造最新信息。`

// BuildUser returns the user message for a quiz request.
func BuildUser(req *QuizRequest) string {
	var sb strings.Builder
	if req.QuestionCount > 0 {
		sb.WriteString(fmt.Sprintf("请生成 %d 道%s难度", req.QuestionCount, DifficultyLabel[req.Difficulty]))
	} else {
		// 全 AI 自主决定：题量 30 以内、极限 50（除非用户明确要求大量出题）
		sb.WriteString(fmt.Sprintf("请自主决定题量（控制在 30 道以内，极限不超过 50 道；除非用户明确要求出大量题目）与每题分值，生成%s难度", DifficultyLabel[req.Difficulty]))
	}
	if req.CustomDesc != "" {
		// 自定义描述优先级最高
		if d := levelWithGrade(req); d != "" {
			sb.WriteString("的" + d)
		}
		sb.WriteString("题目。\n具体要求：" + req.CustomDesc)
	} else if req.Mode == "exam" {
		sb.WriteString("的" + levelWithGrade(req) + req.Subject + "整套试卷。")
		sb.WriteString("\n\n试卷结构（务必严格按照以下配置分大题输出）：")
		var total float64
		for _, tc := range req.TypeConfig {
			if tc.Count <= 0 {
				continue
			}
			total += float64(tc.Count) * tc.Score
			fmt.Fprintf(&sb, "\n- %s：%d 道，每题 %g 分", typeName(tc.QType), tc.Count, tc.Score)
		}
		fmt.Fprintf(&sb, "\n\n试卷总分应为 %g 分，请按题型分成各大题（一、选择题 二、填空题 三、解答题...），每道题必须带 score 字段。", total)
	} else {
		sb.WriteString("的" + levelWithGrade(req) + req.Subject + "题目。")
	}
	// 学科专有题型优先：有专有题型时按专有题型出题，不再走通用类型。
	if len(req.SubjectTypes) > 0 && req.Mode != "exam" {
		sb.WriteString("\n\n本组题目请使用以下学科专有题型，每题底层 JSON type 由你按最合适的形式选择（选择/填空/问答/图形），严格遵循各题型规范：")
		for _, st := range req.SubjectTypes {
			if def := SubjectTypeDesc(req.Subject, st); def != "" {
				fmt.Fprintf(&sb, "\n- %s：%s", st, def)
			}
		}
		// 学段适配指引：同一学科在不同学段考查方式不同
		if guide := LevelGuide(req.Subject, req.EducationLevel); guide != "" {
			fmt.Fprintf(&sb, "\n\n学段适配（%s%s）：%s", req.EducationLevel, req.Grade, guide)
		}
	} else {
		sb.WriteString("\n\n题目类型：" + typeDesc(req))
	}
	fmt.Fprintf(&sb, "\n\n输出数量硬约束：questions 数组长度必须严格等于 %d 道，id 从 1 连续编号；大短文类题型（完形填空、阅读理解等）1 道题 = 1 篇完整短文（短文和全部小题写在同一道题内），严禁把一篇短文拆成多道题。", req.QuestionCount)
	sb.WriteString("\n\n请直接输出符合格式要求的 JSON。")
	if req.SearchContext != "" {
		sb.WriteString("\n\n【已联网搜索】你已通过实时网络搜索获得以下参考资料（编号[1]…[N]，来源 URL 已附）。出题时优先使用这些资料中的真实事实与最新数据，涉及时效性的内容必须以此为准；在 source 字段填写资料来源标题（如 [3] 标题）。\n\n" + req.SearchContext)
	}
	if req.MemoryContext != "" {
		sb.WriteString("\n\n" + req.MemoryContext)
	}
	return sb.String()
}

// typeName maps an internal type to its Chinese name.
func typeName(t string) string {
	if n, ok := TypeLabel[t]; ok {
		return n
	}
	return t
}

// typeDesc describes the requested question types.
func typeDesc(req *QuizRequest) string {
	if req.Mode == "exam" {
		return "按上述试卷结构分大题输出"
	}
	var parts []string
	for _, t := range strings.Split(req.QuestionType, ",") {
		switch t {
		case "choice":
			parts = append(parts, "选择题（每题 4 个选项）")
		case "fill":
			parts = append(parts, "填空题")
		case "essay":
			parts = append(parts, "问答题")
		case "image":
			parts = append(parts, "图形题（输出 SVG 几何图形，必须有 svg 字段）")
		}
	}
	if len(parts) == 0 {
		return "混合题型（选择题、填空题、问答题）"
	}
	return "包含题型：" + strings.Join(parts, "、")
}

// levelWithGrade renders "学段+年级" naturally:
// 小学→"小学三年级"；其余学段的年级名本身含学段→"初二/高二/大一"。
func levelWithGrade(req *QuizRequest) string {
	if req.Grade != "" {
		if req.EducationLevel == "小学" {
			return "小学" + req.Grade
		}
		return req.Grade
	}
	return req.EducationLevel
}


// GradeSystemPrompt instructs the AI to act as a strict grading teacher.
// Contains "JSON" and a schema sample to satisfy json_object contracts.
const GradeSystemPrompt = `你是一位严格而耐心的批改老师，负责批改学生试卷。
你必须严格按照下面的 JSON 格式输出批改结果，只输出 JSON，不要输出任何解释或 markdown 代码块。

JSON 格式（唯一允许的输出格式）:
{
  "result": {
    "items": [
      {
        "id": 1,
        "correct": true,
        "score": 5,
        "max_score": 5,
        "feedback": "回答正确，思路清晰。"
      }
    ],
    "total_score": 45,
    "max_score": 50,
    "comment": "整体评价：基础扎实，但应用题还需加强。"
  }
}

批改规则:
- 如果题目标注了满分分值（score），则以标注分值为准，max_score 必须等于该题满分
- 未标注分值时：选择题/填空题每题满分 5 分；问答题每题满分 10 分
- 逐题批改：correct 判断对错，score 给出本题得分（不超过该题满分），feedback 给出简短评语（指出错在哪、如何改进）
- 问答题按要点给分，feedback 中说明扣分原因
- items 必须覆盖试卷中的每一道题，id 与题目编号一致
- total_score 为所有题目得分之和，max_score 为所有满分之和
- comment 给出整体评价（优点 + 不足 + 建议），语言温和鼓励`

// BuildGradeUser renders the questions with the student's answers.
func BuildGradeUser(req *GradeRequest) string {
	var sb strings.Builder
	sb.WriteString("请批改以下试卷。\n\n")
	for i, q := range req.Questions {
		fmt.Fprintf(&sb, "第 %d 题 [%s]", q.ID, TypeLabel[q.Type])
		if q.Score > 0 {
			fmt.Fprintf(&sb, "（满分 %g 分）", q.Score)
		}
		fmt.Fprintf(&sb, ": %s\n", q.Stem)
		if len(q.Options) > 0 {
			for _, o := range q.Options {
				fmt.Fprintf(&sb, "  %s\n", o)
			}
		}
		fmt.Fprintf(&sb, "参考答案: %s\n", q.Answer)
		if q.Analysis != "" {
			fmt.Fprintf(&sb, "标准解析: %s\n", q.Analysis)
		}
		var ans string
		if i < len(req.Answers) {
			ans = req.Answers[i]
		}
		if ans == "" {
			ans = "（未作答）"
		}
		fmt.Fprintf(&sb, "学生答案: %s\n\n", ans)
	}
	sb.WriteString("请逐题批改并输出符合格式要求的 JSON。")
	if req.MemoryContext != "" {
		sb.WriteString("\n\n" + req.MemoryContext)
	}
	return sb.String()
}

// BuildSearchQuery builds a Tavily search query from the request.
// 尽量具体：学科 + 学段 + 难度 + 题型 + 自定义描述，提升结果相关性，
// 让 AI 有真正可用的资料（相关性低是"感觉没联网"的重要原因）。
func BuildSearchQuery(req *QuizRequest) string {
	subject := req.Subject
	if subject == "" {
		subject = "综合"
	}
	var parts []string
	if req.CustomDesc != "" {
		// 自定义描述通常最具体（如"2026年政府工作报告要点"）
		parts = append(parts, req.CustomDesc)
	} else {
		parts = append(parts, subject, "知识点")
		if d := levelWithGrade(req); d != "" {
			parts = append(parts, d)
		}
	}
	if req.Mode == "exam" {
		parts = append(parts, "试卷")
	} else if t := req.QuestionType; t != "" && t != "mixed" {
		parts = append(parts, typeName(strings.Split(t, ",")[0]))
	}
	if diff := DifficultyLabel[req.Difficulty]; diff != "" && diff != "中等" {
		parts = append(parts, diff+"难度")
	}
	return strings.Join(parts, " ")
}
