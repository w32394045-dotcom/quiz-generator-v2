package provider

import "context"

// QuizRequest carries everything needed to generate a quiz.
type QuizRequest struct {
	EducationLevel string // 小学 / 初中 / 高中 / 大学
	Grade          string // 具体年级：一年级…六年级 / 初一…初三 / 高一…高三 / 大一…大四
	Subject        string // 学科，如 数学 / 物理
	CustomDesc     string // 自定义出题要求，优先于 Subject
	QuestionCount  int    // 题目数量 1-20
	QuestionType   string // 练习模式：逗号分隔的允许题型（choice,fill,essay），空=混合
	TypeConfig     []TypeConfig // 试卷模式：每种题型的数量与分值配置
	SubjectTypes   []string // 练习模式：学科专有题型（如 语文-默写/作文），空=通用题型
	Difficulty     string // easy / medium / hard
	Mode           string // practice(单题练习) / exam(整套试卷)
	SearchContext  string // Tavily 搜索结果（可为空）
	MemoryContext  string // 历史经验注入（快速/精致模式都注入，可为空）
}

// TypeConfig configures one question type in exam mode.
type TypeConfig struct {
	QType string  `json:"qtype"` // choice / fill / essay
	Count int     `json:"count"` // 题数
	Score float64 `json:"score"` // 每题分值
}

// Question is one generated question in the unified JSON schema.
type Question struct {
	ID       int      `json:"id"`
	Type     string   `json:"type"`     // choice / fill / essay / image
	Stem     string   `json:"stem"`     // 题干
	Options  []string `json:"options"`  // 选项（选择题）
	Answer   string   `json:"answer"`   // 正确答案
	Analysis string   `json:"analysis"` // 解析
	Source   string   `json:"source"`   // 来源引用（搜索开启时）
	Score    float64  `json:"score,omitempty"` // 整套试卷模式下该题分值
	SVG      string   `json:"svg,omitempty"`   // 图形题（type=image）的 SVG 代码
}

// Section is one big-题 section of an exam paper.
type Section struct {
	Name         string     `json:"name"`
	Instructions string     `json:"instructions,omitempty"`
	Questions    []Question `json:"questions"`
}

// QuizResponse is the JSON wrapper the AI must return.
// 练习模式返回 questions；整套试卷模式返回 paper_title/sections。
type QuizResponse struct {
	Questions  []Question `json:"questions"`
	PaperTitle string     `json:"paper_title,omitempty"`
	TotalScore float64    `json:"total_score,omitempty"`
	Sections   []Section  `json:"sections,omitempty"`
}

// GradeRequest carries the questions and the student's answers for grading.
type GradeRequest struct {
	Questions     []Question `json:"questions"`
	Answers       []string   `json:"answers"`
	MemoryContext string     `json:"memory_context,omitempty"` // 历史经验注入
}

// GradeItem is the per-question grading feedback.
type GradeItem struct {
	ID       int     `json:"id"`
	Correct  bool    `json:"correct"`
	Score    float64 `json:"score"`
	MaxScore float64 `json:"max_score"`
	Feedback string  `json:"feedback"` // 本题批改评语（气泡内容）
}

// GradeResult is the full grading output.
type GradeResult struct {
	Items      []GradeItem `json:"items"`
	TotalScore float64     `json:"total_score"`
	MaxScore   float64     `json:"max_score"`
	Comment    string      `json:"comment"` // 整体评语
}

// GradeResponse wraps the grade result.
type GradeResponse struct {
	Result GradeResult `json:"result"`
}

// ChatMessage is one chat message (free-form, no JSON enforcement).
type ChatMessage struct {
	Role    string `json:"role"` // system / user / assistant
	Content string `json:"content"`
}

// ChatOptions carries chat-specific parameters. These are independent from
// the quiz generator's settings — only the API key is shared.
type ChatOptions struct {
	Model           string   // 覆盖 config 的模型（空 = 用 config 默认）
	ReasoningEffort string   // DeepSeek 思考强度（空 = 关闭）
	Temperature     *float64 // nil = 0.7
	TopP            *float64 // nil = 1.0
	OnDelta         func(string) // 流式回调，逐块返回文本
}

// Provider is implemented by each AI vendor.
type Provider interface {
	Name() string
	GenerateQuiz(ctx context.Context, req *QuizRequest) (*QuizResponse, error)
	GradeQuiz(ctx context.Context, req *GradeRequest) (*GradeResult, error)
	// ChatStream 自由对话（流式），不强制 JSON 输出。
	ChatStream(ctx context.Context, messages []ChatMessage, system string, opts ChatOptions) error
	// JSONChat 单轮强制 JSON 输出（供 agent 编排器做主模型调用）。
	JSONChat(ctx context.Context, system, user string) (string, error)
}

// JSONSchema is embedded into system prompts to force structured output.
// It covers both practice mode (questions) and exam mode (sections).
const JSONSchema = `{
  "questions": [
    {
      "id": 1,
      "type": "choice",
      "stem": "题目内容",
      "options": ["A. 选项一", "B. 选项二", "C. 选项三", "D. 选项四"],
      "answer": "B",
      "analysis": "答案解析",
      "source": ""
    }
  ]
}

整套试卷模式（当用户要求生成整套试卷时）输出如下结构，每题必须带 score 分值字段：
{
  "paper_title": "试卷标题",
  "total_score": 100,
  "sections": [
    {
      "name": "一、选择题",
      "instructions": "本题型说明",
      "questions": [
        {"id": 1, "type": "choice", "stem": "...", "options": ["A. ...", "B. ...", "C. ...", "D. ..."], "answer": "A", "analysis": "...", "source": "", "score": 3}
      ]
    },
    {
      "name": "二、填空题",
      "instructions": "本题型说明",
      "questions": [{"id": 6, "type": "fill", "stem": "...", "options": [], "answer": "...", "analysis": "...", "source": "", "score": 4}]
    }
  ]
}`

// TypeLabel maps internal types to display names.
var TypeLabel = map[string]string{
	"choice": "选择题",
	"fill":   "填空题",
	"essay":  "问答题",
	"image":  "图形题",
}

// DifficultyLabel maps internal difficulty to display names.
var DifficultyLabel = map[string]string{
	"easy":   "简单",
	"medium": "中等",
	"hard":   "困难",
	"hell":   "地狱",
}
