# 📚 AI 出题系统

AI 一键生成、批改、保存卷子的 Web 应用。Go 后端 + HTML/JS 前端，单二进制部署。

## ✨ 功能

- **多厂商支持**: DeepSeek / OpenAI / Gemini / Claude 任意切换
- **学段学科**: 小学 / 初中 / 高中 / 大学 + 具体年级（小学一~六年级、初中初一~初三、高中高一~高三、大学大一~大四，随学段联动）+ 9 大学科 + 自定义学科 / 自定义出题要求
- **题型难度**: 选择题 / 填空题 / 问答题 / 混合 × 简单 / 中等 / 困难
- **Tavily 联网搜索**: 出题前搜索最新资料，增强题目质量
- **AI 批改**: 完成答题后一键提交，AI 逐题判分 + 气泡反馈 + 整体评语
- **卷子记录**: 每次出题自动保存（未作答也记录），可打开 / 删除历史卷子
- **一键刷新**: 用当前参数重新生成一张新卷子
- **一键保存**: 批改后的卷子可保存为 JSON / HTML / 打印
- **配置灵活**: `config.json` + 环境变量覆盖（API Key 不会暴露给前端）

## 🚀 快速开始

### 1. 配置 API Key

编辑 `config.json`，填写至少一个厂商的 Key：

```json
{
  "providers": {
    "deepseek": { "api_key": "sk-xxx", "model": "deepseek-v4-pro" },
    "openai":   { "api_key": "sk-xxx", "model": "gpt-4o" },
    "gemini":   { "api_key": "xxx",    "model": "gemini-2.5-pro" },
    "claude":   { "api_key": "sk-ant-xxx", "model": "claude-sonnet-4-5-20250901" }
  },
  "tavily": { "api_key": "tvly-xxx" }
}
```

也可以用环境变量覆盖（不修改配置文件）：

```bash
export DEEPSEEK_API_KEY=sk-xxx
export OPENAI_API_KEY=sk-xxx
export GEMINI_API_KEY=xxx
export CLAUDE_API_KEY=sk-ant-xxx
export TAVILY_API_KEY=tvly-xxx
# DeepSeek 思考模式（可选）: low / high / max
export DEEPSEEK_REASONING=high
# 卷子存储目录（可选，默认 ./papers）
export QUIZ_PAPERS_DIR=/path/to/papers
```

### 2. 运行

```bash
go build -o quiz-generator .
./quiz-generator
# 或指定端口 / 配置文件
./quiz-generator -port 9000 -config /path/to/config.json
```

浏览器打开 <http://localhost:8080>

## 🧩 项目结构

```
quiz-generator/
├── main.go                    # 入口 + 路由
├── config.json                # 配置文件（API Key 填写处）
├── internal/
│   ├── config/                # 配置加载（JSON + 环境变量覆盖）
│   ├── provider/              # AI 厂商抽象（4 家实现 + 出题/批改 Prompt）
│   ├── search/                # Tavily 搜索封装
│   ├── store/                 # 卷子持久化（papers/*.json）
│   └── handler/               # HTTP 处理器
└── web/                       # 前端（Go embed 嵌入，单二进制）
    ├── index.html
    └── static/ (style.css, app.js)
```

## 🔌 API 一览

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/` | 主页面 |
| `GET` | `/api/health` | 健康检查 |
| `GET` | `/api/config/providers` | 可用厂商列表（不含 Key） |
| `POST` | `/api/generate` | 生成题目（自动保存卷子记录） |
| `POST` | `/api/grade` | AI 批改（`{paper_id, answers}`） |
| `GET` | `/api/papers` | 卷子记录列表 |
| `GET` | `/api/papers/{id}` | 卷子详情 |
| `DELETE` | `/api/papers/{id}` | 删除卷子 |

## 📝 说明

- 题目以统一 JSON Schema 生成（`type/stem/options/answer/analysis/source`），前端渲染卡片
- DeepSeek 思考模式开启时自动禁用采样参数（temperature 等），符合官方约束
- 批改分制：选择/填空每题 5 分，问答每题 10 分
- 卷子保存在 `papers/` 目录（每张一个 JSON 文件），删除目录不影响服务运行（会自动重建）
