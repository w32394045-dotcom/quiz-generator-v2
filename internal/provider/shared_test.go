package provider

import (
	"encoding/json"
	"strings"
	"testing"
)

func jsonUnmarshal(s string, v any) error {
	return json.Unmarshal([]byte(s), v)
}

// 单反斜杠 LaTeX（AI 数学题常见）不应破坏 JSON 解析。
func TestParseQuizJSON_SingleBackslashLatex(t *testing.T) {
	// \frac、\ln、\begin、\sqrt 为单反斜杠（AI 常见输出，JSON 非法转义或
	// 合法但破坏值）；\\\\ 为 LaTeX 换行（JSON 中正确的双反斜杠转义）。
	raw := `{"questions":[
		{"id":1,"type":"choice","stem":"设 f(x)=\ln x + \frac{1}{2}，求 f'(x)","options":["A. 1/x","B. \sqrt{x}"],"answer":"A","analysis":"\frac{1}{x}"},
		{"id":2,"type":"fill","stem":"\begin{cases} x=1 \\\\ y=2 \end{cases}","options":[],"answer":"2","analysis":""}
	]}`
	resp, err := ParseQuizJSON(raw)
	if err != nil {
		t.Fatalf("ParseQuizJSON 失败: %v", err)
	}
	if len(resp.Questions) != 2 {
		t.Fatalf("期望 2 题，得到 %d", len(resp.Questions))
	}
	// 修复后反斜杠应还原为单反斜杠 LaTeX
	if !strings.Contains(resp.Questions[0].Stem, `\ln`) {
		t.Errorf("stem 丢失 \\ln: %q", resp.Questions[0].Stem)
	}
	if !strings.Contains(resp.Questions[0].Stem, `\frac{1}{2}`) {
		t.Errorf("stem 丢失 \\frac: %q", resp.Questions[0].Stem)
	}
	if !strings.Contains(resp.Questions[0].Analysis, `\frac{1}{x}`) {
		t.Errorf("analysis 丢失 \\frac: %q", resp.Questions[0].Analysis)
	}
	if !strings.Contains(resp.Questions[1].Stem, `\begin{cases}`) {
		t.Errorf("stem 丢失 \\begin{cases}: %q", resp.Questions[1].Stem)
	}
	if !strings.Contains(resp.Questions[1].Stem, `\\`) {
		t.Errorf("stem 丢失 LaTeX 换行 \\\\: %q", resp.Questions[1].Stem)
	}
}

// 合法 JSON 转义必须原样保留。
func TestFixLatexEscapes_KeepsLegalJSON(t *testing.T) {
	in := `{"a":"line\nbreak\t\"quote\" \\backslash 中\/x"}`
	out := fixLatexEscapes(in)
	if !strings.Contains(out, `\n`) || !strings.Contains(out, `\t`) ||
		!strings.Contains(out, `\"`) || !strings.Contains(out, `\\`) ||
		!strings.Contains(out, `中`) || !strings.Contains(out, `\/`) {
		t.Errorf("合法转义被破坏: %s", out)
	}
	// 修复后的文本必须仍是合法 JSON 且值不变
	var m map[string]string
	if err := jsonUnmarshal(out, &m); err != nil {
		t.Fatalf("修复后不再是合法 JSON: %v (%s)", err, out)
	}
	if m["a"] != "line\nbreak\t\"quote\" \\backslash 中/x" {
		t.Errorf("值被改变: %q", m["a"])
	}
}

// 正常 JSON 走原路径，不受影响。
func TestParseQuizJSON_Normal(t *testing.T) {
	raw := `{"questions":[{"id":1,"type":"choice","stem":"1+1=?","options":["A. 1","B. 2"],"answer":"B","analysis":"1+1=2"}]}`
	resp, err := ParseQuizJSON(raw)
	if err != nil || len(resp.Questions) != 1 {
		t.Fatalf("解析失败: err=%v resp=%+v", err, resp)
	}
}

// 截断输出给出明确提示。
func TestParseQuizJSON_TruncatedHint(t *testing.T) {
	raw := `{"questions":[{"id":1,"type":"choice","stem":"很长..."}`
	_, err := ParseQuizJSON(raw)
	if err == nil {
		t.Fatal("截断的 JSON 不应解析成功")
	}
	if !strings.Contains(err.Error(), "截断") {
		t.Errorf("缺少截断提示: %v", err)
	}
}

func TestParseGradeJSON_SingleBackslashLatex(t *testing.T) {
	raw := `{"result":{"items":[{"id":1,"correct":true,"score":5,"max_score":5,"feedback":"正确，f'(x)=\frac{1}{x}"}],"total_score":5,"max_score":5,"comment":"不错"}}`
	gr, err := ParseGradeJSON(raw)
	if err != nil {
		t.Fatalf("ParseGradeJSON 失败: %v", err)
	}
	if !strings.Contains(gr.Items[0].Feedback, `\frac{1}{x}`) {
		t.Errorf("feedback 丢失 \\frac: %q", gr.Items[0].Feedback)
	}
}
