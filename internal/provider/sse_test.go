package provider

import (
	"context"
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

// 卡死检测：超过 idle 时间没有数据 → 报"模型输出中断"。
type stuckReader struct{}

func (stuckReader) Read(p []byte) (int, error) {
	time.Sleep(500 * time.Millisecond)
	return 0, nil // 返回 0,nil 让 bufio 继续等（模拟连接挂起）
}

func TestReadSSE_IdleTimeout(t *testing.T) {
	start := time.Now()
	err := readSSE(context.Background(), stuckReader{}, 300*time.Millisecond, func(string) error { return nil })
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

// 上下文取消应立即停止。
func TestReadSSE_Cancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := readSSE(ctx, stuckReader{}, time.Second, func(string) error { return nil })
	if err == nil {
		t.Fatal("已取消的 ctx 应报错")
	}
}
