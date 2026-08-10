package provider

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"
)

// 正常流：逐块输出，全部收到。
func TestReadSSE_Normal(t *testing.T) {
	raw := "data: {\"a\":1}\n\ndata: {\"b\":2}\n\ndata: [DONE]\n\n"
	var got []string
	err := readSSE(context.Background(), strings.NewReader(raw), time.Second, func(s string) error {
		got = append(got, s)
		return nil
	})
	if err != nil {
		t.Fatalf("readSSE 失败: %v", err)
	}
	if len(got) != 2 || got[0] != `{"a":1}` || got[1] != `{"b":2}` {
		t.Fatalf("内容不符: %v", got)
	}
}

// 卡死检测：流开始（收到首个数据行）后超过 idle 时间没有数据 → 报"模型输出中断"。
type stuckReader struct{}

func (stuckReader) Read(p []byte) (int, error) {
	time.Sleep(500 * time.Millisecond)
	return 0, nil // 返回 0,nil 让 bufio 继续等（模拟连接挂起）
}

func TestReadSSE_IdleTimeout(t *testing.T) {
	// 先给一个数据行（流已开始），之后不再写入 → idle 检测应触发
	pr, pw := io.Pipe()
	defer pr.Close()
	go func() {
		pw.Write([]byte("data: {\"a\":1}\n\n"))
		// 保持打开但不写：模拟模型中途卡死
	}()
	start := time.Now()
	err := readSSE(context.Background(), pr, 300*time.Millisecond, func(string) error { return nil })
	if err == nil {
		t.Fatal("卡死的流应报错")
	}
	if !strings.Contains(err.Error(), "模型输出中断") {
		t.Errorf("错误信息不对: %v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Errorf("idle 超时检测过慢: %v", time.Since(start))
	}
}

// 首包前挂起（模型思考/服务端排队期，可长达数分钟）：不触发 idle 超时，
// 只能由 ctx 取消终止。这是修复前误杀正常请求的场景（60s idle 从连接起计时）。
func TestReadSSE_FirstByteNoTimeout(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(1500 * time.Millisecond) // 远超 idle 时长，但首包未到不应报超时
		cancel()
	}()
	start := time.Now()
	err := readSSE(ctx, stuckReader{}, 300*time.Millisecond, func(string) error { return nil })
	if err == nil {
		t.Fatal("ctx 取消应返回错误")
	}
	if !strings.Contains(err.Error(), "context canceled") {
		t.Errorf("应报 context canceled, got: %v", err)
	}
	if time.Since(start) < 1*time.Second {
		t.Errorf("首包前不应触发 idle 超时（%.1fs 就返回了）", time.Since(start).Seconds())
	}
}

// 上下文取消应立即停止。
func TestReadSSE_Cancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := readSSE(ctx, stuckReader{}, time.Second, func(string) error { return nil })
	if err == nil {
		t.Fatal("已取消的 ctx 应报错")
	}
}
