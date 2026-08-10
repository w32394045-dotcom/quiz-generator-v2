package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"quiz-generator/internal/agent"
	"quiz-generator/internal/config"
	"quiz-generator/internal/handler"
	"quiz-generator/internal/search"
	"quiz-generator/internal/store"
)

//go:embed web
var webFS embed.FS

func main() {
	cfgPath := flag.String("config", "", "配置文件路径 (默认 config.json，可用 QUIZ_CONFIG 环境变量)")
	port := flag.Int("port", 0, "监听端口 (覆盖 config.json)")
	addrFlag := flag.String("addr", "", "监听地址，如 0.0.0.0:8080（局域网可访问）")
	flag.Parse()

	cfgPathResolved := *cfgPath
	if cfgPathResolved == "" {
		cfgPathResolved = os.Getenv("QUIZ_CONFIG")
	}
	if cfgPathResolved == "" {
		cfgPathResolved = "config.json"
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	providers := handler.BuildProviders(cfg)
	tavily := search.NewClient(cfg.Tavily)

	papers, err := store.New(os.Getenv("QUIZ_PAPERS_DIR"))
	if err != nil {
		log.Fatalf("初始化卷子存储失败: %v", err)
	}
	chats, err := store.NewChatStore(os.Getenv("QUIZ_SESSIONS_DIR"))
	if err != nil {
		log.Fatalf("初始化会话存储失败: %v", err)
	}
	memories := map[string]*agent.Memory{
		"gen":   agent.NewMemory(os.Getenv("QUIZ_MEMORY_DIR"), "gen", cfg.Agent.GenMemoryTokens),
		"grade": agent.NewMemory(os.Getenv("QUIZ_MEMORY_DIR"), "grade", cfg.Agent.GradeMemoryTokens),
	}
	// 进度记录器按用户分桶（手机/电脑并发互不串扰）
	recorders := agent.NewProgressRegistry()
	srv := handler.NewServer(cfg, cfgPathResolved, providers, tavily, papers, chats, memories, recorders)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", srv.HandleHealth)
	mux.HandleFunc("POST /api/generate", srv.HandleGenerate)
	mux.HandleFunc("POST /api/grade", srv.HandleGrade)
	mux.HandleFunc("GET /api/config/providers", srv.HandleProviders)
	mux.HandleFunc("PUT /api/config/providers", srv.HandleSettings)
	mux.HandleFunc("GET /api/models/{provider}", srv.HandleModels)
	mux.HandleFunc("GET /api/backup", srv.HandleBackupExport)
	mux.HandleFunc("POST /api/backup", srv.HandleBackupImport)
	mux.HandleFunc("GET /api/papers", srv.HandlePapersList)
	mux.HandleFunc("GET /api/papers/{id}", srv.HandlePaperGet)
	mux.HandleFunc("DELETE /api/papers/{id}", srv.HandlePaperDelete)
	mux.HandleFunc("POST /api/chat", srv.HandleChat)
	mux.HandleFunc("GET /api/chat/sessions", srv.HandleChatSessionsList)
	mux.HandleFunc("POST /api/chat/sessions", srv.HandleChatSessionSave)
	mux.HandleFunc("GET /api/chat/sessions/{id}", srv.HandleChatSessionGet)
	mux.HandleFunc("DELETE /api/chat/sessions/{id}", srv.HandleChatSessionDelete)
	mux.HandleFunc("GET /api/memory/status", srv.HandleMemoryStatus)
	mux.HandleFunc("POST /api/memory/compress/{type}", srv.HandleMemoryCompress)
	mux.HandleFunc("GET /api/progress/events", srv.HandleProgressEvents)

	// 聊天独立页面（同一应用，独立全屏视图）
	mux.HandleFunc("GET /chat", func(w http.ResponseWriter, r *http.Request) {
		data, err := fs.ReadFile(webFS, "web/index.html")
		if err != nil {
			http.Error(w, "页面加载失败", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(data)
	})

	// Serve embedded web assets.
	webSub, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("加载前端资源失败: %v", err)
	}
	mux.Handle("GET /", http.FileServer(http.FS(webSub)))

	// 监听地址：-addr 参数 > config.json 的 server.addr > -port/config.port
	listenAddr := *addrFlag
	if listenAddr == "" {
		listenAddr = cfg.Server.Addr
	}
	if listenAddr == "" {
		listenPort := cfg.Server.Port
		if *port != 0 {
			listenPort = *port
		}
		listenAddr = fmt.Sprintf(":%d", listenPort)
	}

	httpServer := &http.Server{
		Addr:              listenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("AI 出题系统已启动: %s", listenAddr)
	if strings.HasPrefix(listenAddr, ":") {
		log.Printf("  本机访问: http://localhost%s", listenAddr)
	} else {
		log.Printf("  本机访问: http://localhost%s", strings.TrimPrefix(listenAddr, "0.0.0.0"))
		for _, ip := range localIPs() {
			log.Printf("  局域网访问: http://%s%s （同 WiFi 下其他设备可访问）", ip, portSuffix(listenAddr))
		}
		log.Printf("  已开放局域网，注意 API Key 安全")
	}
	for name, p := range providers {
		state := "未配置 Key"
		if cfg.Providers[name].APIKey != "" {
			state = "已配置 (" + cfg.Providers[name].Model + ")"
		}
		log.Printf("  厂商 %-10s %s", p.Name(), state)
	}
	if tavily.Available() {
		log.Printf("  Tavily 搜索已配置")
	} else {
		log.Printf("  Tavily 搜索未配置 (TAVILY_API_KEY)")
	}

	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("服务器启动失败: %v", err)
	}
}

// portSuffix 提取 "host:port" 中的 ":port"。
func portSuffix(addr string) string {
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		return addr[i:]
	}
	return ""
}

// localIPs 返回本机所有非回环 IPv4 地址（局域网访问提示用）。
func localIPs() []string {
	var out []string
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return out
	}
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok {
			ip := ipn.IP
			if ip.IsLoopback() || ip.To4() == nil {
				continue
			}
			out = append(out, ip.String())
		}
	}
	return out
}
