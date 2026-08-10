"use strict";

// ---------- 用户身份（多用户隔离） ----------
// 每个浏览器首次访问生成一个随机 ID 存 localStorage。后端按 X-User-Id
// 分桶任务进度/状态：手机与电脑同时出题互不串扰。数据（卷子记录）仍共享。
const USER_ID = (() => {
  let id = localStorage.getItem("quiz-user-id");
  if (!id) {
    id = "u-" + Date.now().toString(36) + "-" + Math.random().toString(36).slice(2, 10);
    localStorage.setItem("quiz-user-id", id);
  }
  return id;
})();

// 统一 fetch：自动携带用户身份头（所有请求生效）
async function apiFetch(url, opts = {}) {
  const headers = new Headers(opts.headers || {});
  headers.set("X-User-Id", USER_ID);
  return fetch(url, Object.assign({}, opts, { headers }));
}

// ---------- element shortcuts ----------
const $ = (id) => document.getElementById(id);

const el = {
  provider: $("provider"),
  grade: $("grade"),
  subject: $("subject"),
  subjectCustom: $("subject-custom"),
  customDesc: $("custom-desc"),
  count: $("count"),
  countVal: $("count-val"),
  useSearch: $("use-search"),
  searchHint: $("search-hint"),
  practiceBlock: $("practice-block"),
  examBlock: $("exam-block"),
  examTotal: $("exam-total"),
  typeChecks: $("type-checks"),
  subjectTypes: $("subject-types"),
  generateBtn: $("generate-btn"),
  btnText: $("generate-btn").querySelector(".btn-text"),
  spinner: $("generate-btn").querySelector(".spinner"),
  errorMsg: $("error-msg"),
  results: $("results"),
  meta: $("meta"),
  paperHead: $("paper-head"),
  questionList: $("question-list"),
  summaryBubble: $("summary-bubble"),
  refreshBtn: $("refresh-btn"),
  toggleAll: $("toggle-all"),
  gradeBtn: $("grade-btn"),
  gradeHint: $("grade-hint"),
  saveJson: $("save-json"),
  saveHtml: $("save-html"),
  printBtn: $("print-btn"),
  exportPdf: $("export-pdf"),
  figModal: $("fig-modal"),
  figClose: $("fig-close"),
  figSvgWrap: $("fig-svg-wrap"),
  figCanvas: $("fig-canvas"),
  figPen: $("fig-pen"),
  figClear: $("fig-clear"),
  figDownload: $("fig-download"),
  figColor: $("fig-color"),
  history: $("history"),
  historyCount: $("history-count"),
  historyList: $("history-list"),
  backupExport: $("backup-export"),
  backupImport: $("backup-import"),
  backupFile: $("backup-file"),
  backupMsg: $("backup-msg"),
  themeBtn: $("theme-btn"),
  themePanel: $("theme-panel"),
  settingsBtn: $("settings-btn"),
  chatBtn: $("chat-btn"),
  chatModal: $("chat-modal"),
  chatTitle: $("chat-title"),
  chatClose: $("chat-close"),
  chatNew: $("chat-new"),
  chatHistoryBtn: $("chat-history-btn"),
  chatDrawer: $("chat-drawer"),
  chatDrawerClose: $("chat-drawer-close"),
  chatSessionList: $("chat-session-list"),
  chatMessages: $("chat-messages"),
  chatModel: $("chat-model"),
  chatReasoning: $("chat-reasoning"),
  chatSearch: $("chat-search"),
  chatSettingsBtn: $("chat-settings-btn"),
  chatSettingsModal: $("chat-settings-modal"),
  chatSettingsClose: $("chat-settings-close"),
  chatCtx: $("chat-ctx"),
  chatCtxVal: $("chat-ctx-val"),
  chatCtxAll: $("chat-ctx-all"),
  chatTemp: $("chat-temp"),
  chatTempVal: $("chat-temp-val"),
  chatTopP: $("chat-topp"),
  chatTopPVal: $("chat-topp-val"),
  chatSystem: $("chat-system"),
  chatSystemReset: $("chat-system-reset"),
  chatUpload: $("chat-upload"),
  chatPaperFile: $("chat-paper-file"),
  chatPaperPanel: $("chat-paper-panel"),
  chatPaperTitle: $("chat-paper-title"),
  chatPaperToggle: $("chat-paper-toggle"),
  chatPaperList: $("chat-paper-list"),
  chatInput: $("chat-input"),
  chatSend: $("chat-send"),
  chatPaperModal: $("chat-paper-modal"),
  chatPaperModalClose: $("chat-paper-modal-close"),
  chatPaperModalList: $("chat-paper-modal-list"),
  askMenu: $("ask-menu"),
  askMenuItem: $("ask-menu-item"),
  bubbles: $("bubbles"),
  termWindow: $("term-window"),
  termTitlebar: $("term-titlebar"),
  termClose: $("term-close"),
  termLog: $("term-log"),
  termStream: $("term-stream"),
  termCot: $("term-cot"),
  termStatus: $("term-status"),
  settingsModal: $("settings-modal"),
  settingsClose: $("settings-close"),
  settingsSave: $("settings-save"),
  settingsProviders: $("settings-providers"),
  agentGenMode: $("agent-gen-mode"),
  agentGradeMode: $("agent-grade-mode"),
  agentGenRounds: $("agent-gen-rounds"),
  agentGenRoundsVal: $("agent-gen-rounds-val"),
  agentGradeRounds: $("agent-grade-rounds"),
  agentGradeRoundsVal: $("agent-grade-rounds-val"),
  agentGenMem: $("agent-gen-mem"),
  agentGenMemVal: $("agent-gen-mem-val"),
  agentGenMemCur: $("agent-gen-mem-cur"),
  agentGenCompress: $("agent-gen-compress"),
  agentGradeMem: $("agent-grade-mem"),
  agentGradeMemVal: $("agent-grade-mem-val"),
  agentGradeMemCur: $("agent-grade-mem-cur"),
  agentGradeCompress: $("agent-grade-compress"),
  agentAutoExam: $("agent-auto-exam"),
  toast: $("toast"),
};

let agentConfig = null; // {gen_mode, grade_mode, rounds..., auto_exam_mode}

const TYPE_LABELS = { choice: "选择题", fill: "填空题", essay: "解答题", image: "图形题" };

let currentPaper = null;   // 当前卷子（题目/作答/批改/试卷结构）
let paperID = null;        // 当前卷子 ID
let allShown = false;
let grading = false;

// ---------- button-group helper ----------
function initGroup(id) {
  const group = $(id);
  const buttons = [...group.querySelectorAll(".btn-opt")];
  buttons.forEach((btn) => {
    btn.addEventListener("click", () => {
      buttons.forEach((b) => b.classList.remove("active"));
      btn.classList.add("active");
    });
  });
  return () => {
    const active = buttons.find((b) => b.classList.contains("active"));
    return active ? active.dataset.value : buttons[0].dataset.value;
  };
}
const getLevel = initGroup("level-group");
const getDifficulty = initGroup("difficulty-group");
const getMode = initGroup("mode-group");

// ---------- 年级（随学段联动） ----------
const GRADES = {
  "小学": ["一年级", "二年级", "三年级", "四年级", "五年级", "六年级"],
  "初中": ["初一", "初二", "初三"],
  "高中": ["高一", "高二", "高三"],
  "大学": ["大一", "大二", "大三", "大四"],
};
const GRADE_DEFAULTS = { "小学": "三年级", "初中": "初二", "高中": "高二", "大学": "大二" };

function fillGrades(level) {
  const grades = GRADES[level] || [];
  const prev = el.grade.value;
  el.grade.innerHTML = "";
  grades.forEach((g) => {
    const opt = document.createElement("option");
    opt.value = g;
    opt.textContent = g;
    el.grade.appendChild(opt);
  });
  el.grade.value = grades.includes(prev) ? prev : (GRADE_DEFAULTS[level] || grades[0] || "");
}
$("level-group").addEventListener("click", () => fillGrades(getLevel()));
fillGrades(getLevel()); // 初始填充

// ---------- 模式切换 ----------
function applyMode() {
  const exam = getMode() === "exam";
  el.practiceBlock.classList.toggle("hidden", exam);
  el.examBlock.classList.toggle("hidden", !exam);
  updateExamTotal();
}
$("mode-group").addEventListener("click", applyMode);

// 试卷总分 = Σ 启用的题型(题数×分值)
function updateExamTotal() {
  let total = 0;
  el.examBlock.querySelectorAll(".tc-row").forEach((row) => {
    const on = row.querySelector(".tc-on").checked;
    row.classList.toggle("disabled", !on);
    if (on) {
      const c = parseInt(row.querySelector(".tc-count").value, 10) || 0;
      const s = parseFloat(row.querySelector(".tc-score").value) || 0;
      total += c * s;
    }
  });
  el.examTotal.textContent = total;
}
el.examBlock.addEventListener("input", updateExamTotal);

// ---------- provider / subject wiring ----------
async function loadProviders() {
  try {
    const res = await apiFetch("/api/config/providers");
    const data = await res.json();
    if (data && Array.isArray(data.providers)) providerCache = data.providers; // 供聊天模型下拉复用
    // AI 工作流配置：服务器全局值作默认，本设备 localStorage 覆盖（多用户隔离）
    const localAgent = JSON.parse(localStorage.getItem("quiz-agent-config") || "null");
    if (localAgent && data.agent) {
      agentConfig = Object.assign({}, data.agent, localAgent);
    } else {
      agentConfig = (data && data.agent) || localAgent;
    }
    el.provider.innerHTML = "";
    const configured = data.providers.filter((p) => p.configured);
    const list = configured.length ? configured : data.providers;
    for (const p of list) {
      const opt = document.createElement("option");
      opt.value = p.name;
      opt.textContent = configured.length
        ? `${p.label} (${p.model})`
        : `${p.label} — 未配置 API Key`;
      el.provider.appendChild(opt);
    }
    if (data.tavily) {
      el.searchHint.textContent = "已连接 Tavily，搜索最新资料增强题目";
      el.searchHint.style.color = "var(--good)";
      // 联网搜索默认开启（用户偏好记本机 localStorage）
      el.useSearch.checked = localStorage.getItem("quiz-use-search") !== "0";
    } else {
      el.searchHint.textContent = "Tavily 未配置，仅使用 AI 自身知识";
      el.useSearch.checked = false;
      el.useSearch.disabled = true;
    }
    if (!configured.length) {
      showError("⚠️ 尚未配置 API Key — 点击右上角 ⚙️ 设置 按钮配置");
    }
  } catch (err) {
    el.provider.innerHTML = `<option value="">加载失败</option>`;
  }
}

el.subject.addEventListener("change", () => {
  const custom = el.subject.value === "__custom__";
  el.subjectCustom.classList.toggle("hidden", !custom);
  if (custom) el.subjectCustom.focus();
  updateMathOnly();
  fillSubjectTypes();
});
el.subjectCustom.addEventListener("input", fillSubjectTypes);

// 科目为数学时显示"图形题"选项（练习多选 + 试卷题型配置）
function isMathSubject() {
  if (el.subject.value === "数学") return true;
  if (el.subject.value === "__custom__") return el.subjectCustom.value.trim() === "数学";
  return false;
}
function updateMathOnly() {
  const isMath = isMathSubject();
  document.querySelectorAll(".math-only").forEach((n) => n.classList.toggle("hidden", !isMath));
  // 切换科目时如果图形题已勾选但科目不再是数学，取消勾选
  if (!isMath) {
    document.querySelectorAll(".math-only input").forEach((c) => (c.checked = false));
    updateExamTotal();
  }
}

// 学科专有题型：按科目显示（如语文：默写/作文/阅读理解/古诗鉴赏/文学常识）
const SUBJECT_TYPES = {
  "语文": ["默写", "作文", "阅读理解", "古诗鉴赏", "文学常识"],
  "英语": ["完形填空", "阅读理解", "语法填空", "翻译", "写作"],
  "数学": ["应用题", "证明题", "计算题", "图形题"],
  "物理": ["计算题", "实验题", "作图题"],
  "化学": ["方程式书写", "实验题", "推断题"],
  "生物": ["识图题", "实验题", "概念辨析"],
  "历史": ["材料分析", "事件简答", "人物评述"],
  "地理": ["读图题", "气候分析", "区位分析"],
  "政治": ["材料分析", "观点辨析", "时政简答"],
};
const SUBJECT_TYPE_EMOJI = {
  "默写": "🖊️", "作文": "📝", "阅读理解": "📖", "古诗鉴赏": "🏮", "文学常识": "📚",
  "完形填空": "🧩", "语法填空": "✏️", "翻译": "🔄", "写作": "✍️",
  "应用题": "🧮", "证明题": "📐", "计算题": "➗",
  "实验题": "🔬", "作图题": "📏", "方程式书写": "⚗️", "推断题": "🧪",
  "识图题": "🔍", "概念辨析": "💡",
  "材料分析": "📑", "事件简答": "🗓️", "人物评述": "👤",
  "读图题": "🗺️", "气候分析": "🌤️", "区位分析": "📍",
  "观点辨析": "⚖️", "时政简答": "📰",
};

function fillSubjectTypes() {
  const subject = el.subject.value === "__custom__" ? el.subjectCustom.value.trim() : el.subject.value;
  const types = SUBJECT_TYPES[subject] || [];
  const prev = new Set([...el.subjectTypes.querySelectorAll("input:checked")].map((c) => c.value));
  el.subjectTypes.innerHTML = "";
  types.forEach((t) => {
    const label = document.createElement("label");
    const box = document.createElement("input");
    box.type = "checkbox";
    box.value = t;
    box.checked = prev.size ? prev.has(t) : true; // 默认全选
    label.appendChild(box);
    label.appendChild(document.createTextNode(` ${SUBJECT_TYPE_EMOJI[t] || "📄"} ${t}`));
    el.subjectTypes.appendChild(label);
  });
  el.subjectTypes.classList.toggle("hidden", !types.length);
}

el.count.addEventListener("input", () => {
  el.countVal.textContent = el.count.value;
});

// ---------- 生成 / 刷新 ----------
el.generateBtn.addEventListener("click", () => generate());
el.refreshBtn.addEventListener("click", () => {
  el.results.scrollIntoView({ behavior: "smooth" });
  generate(true);
});

function collectParams() {
  let subject = el.subject.value;
  if (subject === "__custom__") {
    subject = el.subjectCustom.value.trim();
    if (!subject) throw new Error("请输入自定义学科名称");
  }
  const mode = getMode();
  const body = {
    provider: el.provider.value,
    mode,
    level: getLevel(),
    grade: el.grade.value,
    subject,
    custom_desc: el.customDesc.value.trim(),
    difficulty: getDifficulty(),
    use_search: el.useSearch.checked,
    // 联网偏好随请求携带：后端若发现 Tavily 已配置而前端没勾选，
    // 也会按本字段处理；未配置时前端禁用该选项
  };
  const autoExam = !!(agentConfig && agentConfig.auto_exam_mode);
  if (mode === "exam") {
    // 全 AI 出卷：题量为 0（AI 决定）时跳过题型配置
    if (autoExam && parseInt(el.count.value, 10) === 0) {
      body.count = 0;
      body.type_config = [];
    } else {
      const typeConfig = [];
      let total = 0;
      el.examBlock.querySelectorAll(".tc-row").forEach((row) => {
        if (!row.querySelector(".tc-on").checked) return;
        const qtype = row.querySelector(".tc-on").dataset.type;
        const count = parseInt(row.querySelector(".tc-count").value, 10) || 0;
        const score = parseFloat(row.querySelector(".tc-score").value) || 0;
        if (count > 0 && score > 0) {
          typeConfig.push({ qtype, count, score });
          total += count;
        }
      });
      if (!typeConfig.length) throw new Error("请至少启用一种题型并填写题数/分值");
      body.count = total;
      body.type_config = typeConfig;
    }
  } else {
    const types = [...el.typeChecks.querySelectorAll("input:checked")].map((c) => c.value);
    if (!types.length) throw new Error("请至少勾选一种题型");
    body.count = parseInt(el.count.value, 10);
    body.types = types;
    // 学科专有题型（选中项；未选择任何专有题型时按通用题型出题）
    const st = [...el.subjectTypes.querySelectorAll("input:checked")].map((c) => c.value);
    if (st.length) body.subject_types = st;
  }
  // 每用户工作流配置随请求携带（精致/快速、轮数、memory 上限、全 AI 出卷），
  // 后端按请求级覆盖全局：本设备设精致、另一台设快速，互不打架
  const ag = agentConfig || {};
  body.agent = {
    gen_mode: ag.gen_mode || "quick",
    gen_review_rounds: ag.gen_review_rounds || 3,
    gen_memory_tokens: ag.gen_memory_tokens || 3000,
    auto_exam_mode: !!ag.auto_exam_mode,
  };
  return body;
}

async function generate(isRefresh) {
  hideError();
  let body;
  try {
    body = collectParams();
  } catch (e) {
    showError(e.message);
    return;
  }
  // 自动弹出进度终端：出题全程实时显示 主模型/子Agent/修正/经验 输出，
  // 不再需要长按/右键（精致模式动辄数分钟，看不到进度会以为卡死）
  openTerminal();

  setLoading(true, isRefresh ? "🔄 正在刷新一张新卷子..." : null);
  try {
    const res = await apiFetch("/api/generate", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    const data = await res.json();
    if (!res.ok) {
      showError(data.error || `请求失败 (HTTP ${res.status})`);
      return;
    }
    paperID = data.paper_id;
    currentPaper = {
      questions: data.questions || [],
      answers: [],
      graded: false,
      examMode: data.mode === "exam",
      paperTitle: data.paper_title || "",
      totalScore: data.total_score || 0,
      sections: data.sections || [],
      provider: data.provider,
      subject: body.subject,
      level: body.level,
      eduGrade: body.grade,
      gradeResult: null,
    };
    renderResults(data);
    loadHistory();
    showToast(isRefresh ? "已刷新新卷子并自动保存记录 ✅" : "出题完成，已自动保存到卷子记录 ✅");
  } catch (err) {
    showError("网络错误: " + err.message);
  } finally {
    setLoading(false);
  }
}

function setLoading(loading, text) {
  el.generateBtn.disabled = loading;
  el.btnText.textContent = loading ? (text || "AI 正在出题，请稍候...") : "✨ 开始出题";
  el.spinner.classList.toggle("hidden", !loading);
}

// ---------- render ----------
function renderResults(data) {
  allShown = false;
  updateToggleAll();
  el.meta.textContent = `${data.provider} · ${currentPaper.questions.length} 题` +
    (data.search_used ? " · 已联网搜索" : "");

  // 试卷头（整套试卷模式）
  if (currentPaper.examMode) {
    el.paperHead.classList.remove("hidden");
    el.paperHead.innerHTML = `<h3>📄 ${escapeHtml(currentPaper.paperTitle || `${getLevel()}${el.grade.value}${currentPaper.subject}试卷`)}</h3>
      <div class="paper-sub">${escapeHtml(currentPaper.subject)} · ${escapeHtml(getLevel())}${escapeHtml(el.grade.value)} · ${currentPaper.questions.length} 题 · 总分 ${currentPaper.totalScore || "-"} 分</div>`;
  } else {
    el.paperHead.classList.add("hidden");
  }

  el.summaryBubble.classList.add("hidden");
  refreshCards();
  el.gradeBtn.disabled = true;
  el.gradeHint.textContent = "先完成答题，再让 AI 批改";
  el.results.classList.remove("hidden");
  el.results.scrollIntoView({ behavior: "smooth", block: "start" });
}

// updateToggleAll 按批改状态更新"显示答案"按钮。
function updateToggleAll() {
  const graded = !!(currentPaper && currentPaper.graded);
  el.toggleAll.disabled = !graded;
  el.toggleAll.textContent = graded
    ? (allShown ? "🙈 隐藏全部答案" : "📖 显示全部答案")
    : "🔒 答案批改后可见";
}

function sectionHeader(sec, startIdx) {
  const score = currentPaper.questions
    .slice(startIdx - 1, sec.end_idx)
    .reduce((s, q) => s + (q.score || 0), 0);
  const div = document.createElement("div");
  div.className = "section-head";
  div.innerHTML = `<span>${escapeHtml(sec.name || "大题")}</span>` +
    `<span class="sec-score">第${sec.start_idx}-${sec.end_idx}题${score ? ` · 共${score}分` : ""}</span>`;
  return div;
}

function questionCard(q, idx) {
  const card = document.createElement("div");
  card.className = "q-card";
  card.dataset.idx = idx;

  const type = TYPE_LABELS[q.type] || q.type || "题目";
  const head = document.createElement("div");
  head.className = "q-head";
  head.innerHTML = `<div class="q-num">${idx + 1}</div>` +
    `<span class="q-type ${q.type || ""}">${type}</span>` +
    (q.score ? `<span class="score-chip">${q.score} 分</span>` : "") +
    (q.source ? `<span class="q-source" title="${escapeHtml(q.source)}">📎 ${escapeHtml(q.source)}</span>` : "");
  card.appendChild(head);

  const stem = document.createElement("div");
  stem.className = "q-stem";
  stem.appendChild(richText(q.stem || "(无题干)"));
  card.appendChild(stem);

  // 选择题选项 — 点击选中即作答
  if (q.type === "choice" && Array.isArray(q.options) && q.options.length) {
    const opts = document.createElement("div");
    opts.className = "q-options";
    q.options.forEach((opt, oi) => {
      const optEl = document.createElement("div");
      optEl.className = "q-option";
      const key = String.fromCharCode(65 + oi);
      const optionText = String(opt).replace(/^[A-D][\.、)．]\s*/, "");
      optEl.innerHTML = `<span class="opt-key">${key}</span><span></span>`;
      optEl.querySelector("span:last-child").appendChild(richText(optionText));
      optEl.addEventListener("click", () => {
        opts.querySelectorAll(".q-option").forEach((o) => o.classList.remove("selected"));
        optEl.classList.add("selected");
        currentPaper.answers[idx] = key + ". " + optionText;
        updateGradeState();
      });
      opts.appendChild(optEl);
    });
    card.appendChild(opts);
  }

  // 图形题：渲染 SVG 几何图（长按放大 + 画笔 + 下载）
  if (q.type === "image" && q.svg) {
    const fig = document.createElement("div");
    fig.className = "q-fig";
    fig.innerHTML = sanitizeSVG(q.svg);
    attachFigZoom(fig);
    card.appendChild(fig);
  }

  // 填空题 / 问答题 / 图形题输入
  if (q.type === "fill" || q.type === "essay" || q.type === "image") {
    const input = document.createElement(q.type === "fill" || q.type === "image" ? "input" : "textarea");
    input.className = "q-input";
    input.placeholder = q.type === "fill" ? "在此填写答案..." : (q.type === "image" ? "在此填写作答或解题思路（可选）..." : "在此作答...");
    if (q.type === "essay") input.rows = 3;
    input.addEventListener("input", () => {
      currentPaper.answers[idx] = input.value.trim();
      updateGradeState();
    });
    card.appendChild(input);
  }

  // 还原已保存的作答（批改后重绘时）
  const userAns = currentPaper.answers && currentPaper.answers[idx];
  if (q.type === "choice" && userAns) {
    const opt = [...card.querySelectorAll(".q-option")].find((o) =>
      String(userAns).startsWith(o.querySelector(".opt-key").textContent));
    if (opt) opt.classList.add("selected");
  } else if ((q.type === "fill" || q.type === "essay") && userAns) {
    const input = card.querySelector(".q-input");
    if (input) input.value = userAns;
  }

  // 答案 + 解析：批改完成后才可见
  if (currentPaper.graded) {
    const answer = document.createElement("div");
    answer.className = "q-answer";
    answer.innerHTML = `<b>✅ 答案：</b><span></span>`;
    answer.querySelector("span").appendChild(richText(q.answer || ""));
    card.appendChild(answer);

    if (q.analysis) {
      const analysis = document.createElement("div");
      analysis.className = "q-analysis";
      analysis.innerHTML = `<b>📝 解析：</b><span></span>`;
      analysis.querySelector("span").appendChild(richText(q.analysis));
      card.appendChild(analysis);
    }
  } else {
    const lock = document.createElement("div");
    lock.className = "answer-lock";
    lock.textContent = "🔒 提交批改后可查看答案与解析";
    card.appendChild(lock);
  }

  // 批改结果气泡（批改后填充）
  const bubble = document.createElement("div");
  bubble.className = "answer-bubble";
  card.appendChild(bubble);

  card.addEventListener("click", (e) => {
    if (e.target.closest(".q-input") || e.target.closest(".q-option")) return;
    if (!currentPaper.graded) {
      showToast("🔒 提交批改后才能查看答案");
      return;
    }
    card.classList.toggle("show-answer");
    typeset(card);
  });
  card.style.cursor = currentPaper.graded ? "pointer" : "default";
  card.title = currentPaper.graded ? "点击显示/隐藏答案与解析" : "完成作答并提交批改后可查看答案";
  attachAskEvents(card, idx);
  return card;
}

// refreshCards 按当前状态重绘全部题目卡片（批改后补上答案区）。
function refreshCards() {
  el.questionList.innerHTML = "";
  const sections = new Map(currentPaper.sections.map((s) => [s.start_idx, s]));
  currentPaper.questions.forEach((q, i) => {
    const sec = sections.get(i + 1);
    if (sec) el.questionList.appendChild(sectionHeader(sec, i + 1));
    el.questionList.appendChild(questionCard(q, i));
  });
  typeset(el.questionList);
}

// 是否所有题目都已作答
function allAnswered() {
  return currentPaper && currentPaper.questions.every((q, i) =>
    currentPaper.answers[i] && currentPaper.answers[i].trim() !== ""
  );
}

function updateGradeState() {
  if (grading) return;
  const done = allAnswered();
  el.gradeBtn.disabled = !done;
  el.gradeHint.textContent = done ? "可以提交 AI 批改了 ✍️" : "还有题目未作答 (" +
    currentPaper.questions.filter((q, i) => !currentPaper.answers[i]).length + " 题)";
}

// ---------- 提交批改 ----------
el.gradeBtn.addEventListener("click", submitGrade);

async function submitGrade() {
  if (!allAnswered()) return;
  grading = true;
  el.gradeBtn.disabled = true;
  el.gradeBtn.querySelector(".btn-text").textContent = "AI 正在批改...";
  openTerminal(); // 批改也实时显示进度（精批模式有子Agent审查循环）

  const answers = currentPaper.questions.map((q, i) => currentPaper.answers[i] || "");
  // 每用户批改工作流配置（精批/快速、轮数、memory 上限）随请求携带
  const ag = agentConfig || {};
  try {
    const res = await apiFetch("/api/grade", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        paper_id: paperID,
        answers,
        agent: {
          grade_mode: ag.grade_mode || "quick",
          grade_review_rounds: ag.grade_review_rounds || 2,
          grade_memory_tokens: ag.grade_memory_tokens || 3000,
        },
      }),
    });
    const data = await res.json();
    if (!res.ok) {
      showError(data.error || `批改失败 (HTTP ${res.status})`);
      return;
    }
    currentPaper.graded = true;
    currentPaper.gradeResult = data.grade;
    // 批改完成 → 重绘卡片解锁答案区，再渲染批改气泡
    refreshCards();
    renderBubbles(data.grade);
    updateToggleAll();
    loadHistory();
    showToast("批改完成，答案与反馈已解锁 ✅");
  } catch (err) {
    showError("网络错误: " + err.message);
  } finally {
    grading = false;
    el.gradeBtn.querySelector(".btn-text").textContent = "✍️ 提交批改";
    updateGradeState();
  }
}

function renderBubbles(grade) {
  const items = new Map((grade.items || []).map((it) => [it.id, it]));

  // 每题气泡
  [...el.questionList.children].forEach((card) => {
    if (!card.classList.contains("q-card")) return;
    const idx = parseInt(card.dataset.idx, 10);
    const q = currentPaper.questions[idx];
    const item = items.get(q.id) || items.get(idx + 1);
    const bubble = card.querySelector(".answer-bubble");
    if (!item) return;

    const correct = item.correct;
    bubble.className = "answer-bubble show " + (correct ? "right" : "wrong");
    bubble.innerHTML = `<div class="bubble-head">${correct ? "✅ 回答正确" : "❌ 回答错误"} · ${item.score}/${item.max_score} 分</div>` +
      (item.feedback ? `<div class="bubble-fb">💬 </div>` : "");
    if (item.feedback) bubble.querySelector(".bubble-fb").appendChild(richText(item.feedback));
    typeset(bubble);
  });

  // 顶部汇总气泡
  el.summaryBubble.classList.remove("hidden");
  el.summaryBubble.innerHTML =
    `<div class="score-line">总得分 <b>${grade.total_score}</b> / ${grade.max_score} 分</div>` +
    (grade.comment ? `<div class="comment">💡 </div>` : "");
  if (grade.comment) el.summaryBubble.querySelector(".comment").appendChild(richText(grade.comment));
  el.summaryBubble.scrollIntoView({ behavior: "smooth", block: "start" });
  typeset(el.summaryBubble);
}

// ---------- SVG 消毒与几何图交互 ----------
// sanitizeSVG 移除脚本与事件属性，防止 AI 输出的 SVG 注入。
function sanitizeSVG(text) {
  try {
    const doc = new DOMParser().parseFromString(text, "image/svg+xml");
    const root = doc.documentElement;
    if (!root || root.tagName.toLowerCase() !== "svg") return "";
    root.querySelectorAll("script, foreignObject, iframe, embed, object, use, *[onclick], *[onerror], *[onload], *[onmouseover]")
      .forEach((n) => n.remove());
    return root.outerHTML;
  } catch {
    return "";
  }
}

// 长按几何图 450ms → 打开放大预览
function attachFigZoom(fig) {
  const svg = fig.querySelector("svg");
  if (!svg) return;
  let timer = null;
  let zoomed = false;
  const start = () => {
    timer = setTimeout(() => {
      zoomed = true;
      openFigModal(fig);
    }, 450);
  };
  const cancel = () => {
    clearTimeout(timer);
    setTimeout(() => (zoomed = false), 150);
  };
  fig.addEventListener("touchstart", start, { passive: true });
  fig.addEventListener("touchend", cancel);
  fig.addEventListener("touchmove", cancel);
  fig.addEventListener("mousedown", start);
  fig.addEventListener("mouseup", cancel);
  fig.addEventListener("mouseleave", cancel);
  // 长按放大后抑制卡片点击展开答案
  fig.addEventListener("click", (e) => {
    if (zoomed) {
      e.stopPropagation();
      e.preventDefault();
    }
  });
}

let figZoomedSvg = null;
let penActive = false;
let penDrawing = false;

function openFigModal(fig) {
  const svg = fig.querySelector("svg");
  if (!svg) return;
  figZoomedSvg = svg;
  el.figSvgWrap.innerHTML = "";
  el.figSvgWrap.appendChild(svg.cloneNode(true));
  el.figModal.classList.remove("hidden");
  resetPen();
  resizePenCanvas();
  setTimeout(resizePenCanvas, 100);
}

function resizePenCanvas() {
  const wrap = el.figSvgWrap;
  const svg = wrap.querySelector("svg");
  if (!svg) return;
  const rect = svg.getBoundingClientRect();
  const dpr = window.devicePixelRatio || 1;
  el.figCanvas.width = Math.max(1, Math.round(rect.width * dpr));
  el.figCanvas.height = Math.max(1, Math.round(rect.height * dpr));
  el.figCanvas.style.width = rect.width + "px";
  el.figCanvas.style.height = rect.height + "px";
  // 让画布精确覆盖 SVG
  el.figCanvas.style.left = rect.left - wrap.getBoundingClientRect().left + "px";
  el.figCanvas.style.top = rect.top - wrap.getBoundingClientRect().top + "px";
}

function resetPen() {
  penActive = false;
  el.figPen.classList.remove("active");
  el.figPen.textContent = "✏️ 画笔：关";
  el.figCanvas.style.display = "none";
  el.figCanvas.getContext("2d").clearRect(0, 0, el.figCanvas.width, el.figCanvas.height);
}

el.figClose.addEventListener("click", () => el.figModal.classList.add("hidden"));
el.figModal.addEventListener("click", (e) => {
  if (e.target === el.figModal) el.figModal.classList.add("hidden");
});

el.figPen.addEventListener("click", () => {
  penActive = !penActive;
  el.figPen.classList.toggle("active", penActive);
  el.figPen.textContent = penActive ? "✏️ 画笔：开" : "✏️ 画笔：关";
  el.figCanvas.style.display = penActive ? "block" : "none";
});

el.figClear.addEventListener("click", resetPen);

// 画笔涂鸦（仅本地，不上传）
const penCtx = () => el.figCanvas.getContext("2d");
el.figCanvas.addEventListener("pointerdown", (e) => {
  if (!penActive) return;
  penDrawing = true;
  el.figCanvas.setPointerCapture(e.pointerId);
  const p = penPos(e);
  penCtx().beginPath();
  penCtx().moveTo(p.x, p.y);
});
el.figCanvas.addEventListener("pointermove", (e) => {
  if (!penDrawing) return;
  const p = penPos(e);
  const ctx = penCtx();
  ctx.strokeStyle = el.figColor.value;
  ctx.lineWidth = 2.5 * (window.devicePixelRatio || 1);
  ctx.lineCap = "round";
  ctx.lineTo(p.x, p.y);
  ctx.stroke();
});
el.figCanvas.addEventListener("pointerup", () => (penDrawing = false));
el.figCanvas.addEventListener("pointercancel", () => (penDrawing = false));

function penPos(e) {
  const rect = el.figCanvas.getBoundingClientRect();
  const dpr = window.devicePixelRatio || 1;
  return { x: (e.clientX - rect.left) * dpr, y: (e.clientY - rect.top) * dpr };
}

// 下载几何图（SVG → 2x PNG）
el.figDownload.addEventListener("click", () => {
  if (!figZoomedSvg) return;
  const xml = new XMLSerializer().serializeToString(figZoomedSvg);
  const url = URL.createObjectURL(new Blob([xml], { type: "image/svg+xml;charset=utf-8" }));
  const img = new Image();
  img.onload = () => {
    const scale = 2;
    const canvas = document.createElement("canvas");
    canvas.width = img.width * scale;
    canvas.height = img.height * scale;
    const ctx = canvas.getContext("2d");
    ctx.fillStyle = "#fff";
    ctx.fillRect(0, 0, canvas.width, canvas.height);
    ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
    canvas.toBlob((b) => {
      const pngUrl = URL.createObjectURL(b);
      const a = document.createElement("a");
      a.href = pngUrl;
      a.download = `几何图-${Date.now()}.png`;
      a.click();
      URL.revokeObjectURL(pngUrl);
      showToast("图片已下载 ⬇️");
    }, "image/png");
    URL.revokeObjectURL(url);
  };
  img.onerror = () => showError("图片导出失败");
  img.src = url;
});

// ---------- 显示答案 ----------
el.toggleAll.addEventListener("click", () => {
  if (!currentPaper || !currentPaper.graded) {
    showToast("🔒 提交批改后才能查看答案");
    return;
  }
  allShown = !allShown;
  document.querySelectorAll(".q-card").forEach((c) => {
    c.classList.toggle("show-answer", allShown);
  });
  updateToggleAll();
  typeset(el.questionList);
});

// ---------- 一键保存 ----------
function paperForExport() {
  return {
    id: paperID,
    generated_at: new Date().toISOString(),
    mode: currentPaper.examMode ? "exam" : "practice",
    provider: currentPaper.provider || (el.provider.selectedOptions[0] || {}).textContent || "",
    level: getLevel(),
    grade: el.grade.value,
    subject: currentPaper.subject || el.subject.value,
    paper_title: currentPaper.paperTitle || "",
    total_score: currentPaper.totalScore || 0,
    sections: currentPaper.sections || [],
    questions: currentPaper.questions,
    answers: currentPaper.answers || [],
    graded: currentPaper.graded || false,
    grade_result: currentPaper.gradeResult || null,
  };
}

function download(filename, content, mime) {
  const blob = new Blob([content], { type: mime });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}

el.saveJson.addEventListener("click", () => {
  if (!currentPaper) return;
  const data = paperForExport();
  if (data.graded) {
    const items = data.grade_result?.items || [];
    data.questions = data.questions.map((q, i) => ({
      ...q,
      user_answer: data.answers[i] || "",
      grade: items.find((it) => it.id === q.id) || null,
    }));
  }
  download(`卷子-${paperID || Date.now()}.json`, JSON.stringify(data, null, 2), "application/json");
  showToast("已保存为 JSON 文件 💾");
});

el.saveHtml.addEventListener("click", () => {
  if (!currentPaper) return;
  download(`卷子-${paperID || Date.now()}.html`, buildHTML(), "text/html;charset=utf-8");
  showToast("已保存为 HTML 文件 💾");
});

function buildHTML() {
  const p = currentPaper;
  const items = new Map((p.gradeResult?.items || []).map((it) => [it.id, it]));
  const showAns = p.graded; // 未批改的卷子导出时隐藏参考答案
  let body = "";
  const sections = new Map(p.sections.map((s) => [s.start_idx, s]));
  p.questions.forEach((q, i) => {
    const sec = sections.get(i + 1);
    if (sec) {
      const secScore = p.questions.slice(i, sec.end_idx).reduce((s, x) => s + (x.score || 0), 0);
      body += `<div class="sec-head">${escapeHtml(sec.name || "大题")}<span class="sec-s">第${sec.start_idx}-${sec.end_idx}题${secScore ? ` · ${secScore}分` : ""}</span></div>`;
    }
    const item = items.get(q.id) || items.get(i + 1);
    body += `<div class="q">
      <div class="stem">${i + 1}. [${TYPE_LABELS[q.type] || q.type}]${q.score ? `（${q.score}分）` : ""} ${autoLatex(escapeHtml(q.stem))}</div>`;
    if (q.options && q.options.length) {
      body += `<div class="opts">` + q.options.map((o) => `<div class="opt">${autoLatex(escapeHtml(o))}</div>`).join("") + `</div>`;
    }
    const userAns = (p.answers && p.answers[i]) || "";
    body += `<div class="my-ans">我的答案：${escapeHtml(userAns) || "<i>（未作答）</i>"}</div>`;
    if (showAns) {
      body += `<div class="ans">参考答案：${autoLatex(escapeHtml(q.answer || ""))}</div>`;
      if (q.analysis) body += `<div class="ana">解析：${autoLatex(escapeHtml(q.analysis))}</div>`;
    } else {
      body += `<div class="ans">参考答案：<i>（批改后可见）</i></div>`;
    }
    if (item) {
      body += `<div class="grade ${item.correct ? "ok" : "no"}">批改：${item.correct ? "✅ 正确" : "❌ 错误"} · ${item.score}/${item.max_score} 分${item.feedback ? " · " + escapeHtml(item.feedback) : ""}</div>`;
    }
    body += `</div>`;
  });
  const scoreLine = p.gradeResult
    ? `<div class="total">总得分：<b>${p.gradeResult.total_score} / ${p.gradeResult.max_score}</b>${p.gradeResult.comment ? `<div class="comment">${escapeHtml(p.gradeResult.comment)}</div>` : ""}</div>`
    : "";
  const title = p.examMode && p.paperTitle ? escapeHtml(p.paperTitle) : "AI 出题卷子";
  return `<!DOCTYPE html><html lang="zh-CN"><head><meta charset="UTF-8"><title>卷子 ${paperID}</title>
<script>
  window.MathJax = {
    tex: { inlineMath: [["$", "$"]], displayMath: [["$$", "$$"]], processEscapes: true,
           displayOverflow: "linebreak",
           formatError: (jax, err) => jax.math.toString() },
    svg: { fontCache: "local" }
  };
</script>
<script defer src="https://cdn.bootcdn.net/ajax/libs/mathjax/3.2.2/es5/tex-svg.js"></script>
<script>
  // bootcdn 加载失败时回退 jsdelivr
  window.addEventListener("error", function (e) {
    if (e.target && e.target.tagName === "SCRIPT" && !window.MathJax) {
      var s = document.createElement("script");
      s.src = "https://cdn.jsdelivr.net/npm/mathjax@3.2.2/es5/tex-svg.js";
      s.defer = true;
      document.head.appendChild(s);
    }
  }, true);
</script>
<script defer src="https://cdn.jsdelivr.net/npm/mathjax@3/es5/tex-mml-chtml.js"></script>
<style>
  body{font-family:"Noto Sans SC","PingFang SC",sans-serif;padding:36px;color:#222;max-width:800px;margin:0 auto;line-height:1.7}
  h1{font-size:24px;margin-bottom:4px} .sub{color:#777;font-size:13px;margin-bottom:24px}
  .sec-head{background:#1a2332;color:#fff;border-radius:8px;padding:8px 14px;margin:20px 0 12px;font-weight:700;display:flex;justify-content:space-between}
  .sec-s{font-weight:400;font-size:12px;opacity:.85}
  .q{margin-bottom:24px;padding-bottom:18px;border-bottom:1px solid #e3e3e3}
  .stem{font-weight:700;margin-bottom:8px;white-space:pre-wrap}
  .opt{margin:3px 0;padding-left:14px}
  .my-ans{background:#f2f6ff;border-radius:8px;padding:8px 12px;margin:8px 0;font-size:14px}
  .ans{color:#16a34a;font-weight:600;font-size:14px;margin-top:6px}
  .ana{color:#4f6df5;font-size:13.5px;margin-top:4px;white-space:pre-wrap}
  .grade{margin-top:8px;font-size:14px;border-radius:8px;padding:8px 12px}
  .grade.ok{background:#e8f7ee;color:#166534}
  .grade.no{background:#fdecec;color:#991b1b}
  .total{background:#eef1fe;border-radius:10px;padding:14px 18px;margin-top:28px;font-size:16px}
  .total b{color:#3b54d6;font-size:22px}
  .comment{margin-top:6px;font-size:14px;color:#555}
  i{color:#aaa}
  mjx-container[jax="SVG"]{max-width:100%;overflow-x:auto;display:inline-block;vertical-align:middle}
  mjx-container[display="true"]{display:block;text-align:center;margin:4px 0}
</style></head><body>
<h1>📚 ${title}</h1>
<div class="sub">${escapeHtml(getLevel())}${escapeHtml(el.grade.value)} · ${escapeHtml(p.subject || "")} · ${p.questions.length} 题${p.examMode && p.totalScore ? ` · 总分 ${p.totalScore}` : ""} · ${paperID}</div>
${scoreLine}
${body}
</body></html>`;
}

// ---------- 导出 PDF ----------
el.exportPdf.addEventListener("click", async () => {
  if (!currentPaper) return;
  if (!window.html2pdf) {
    showError("PDF 组件尚未加载，请刷新页面重试");
    return;
  }
  showToast("正在生成 PDF，请稍候...");
  const holder = document.createElement("div");
  holder.style.cssText = "position:absolute;left:-9999px;top:0;width:794px;background:#fff;padding:28px;color:#222;font-family:'Noto Sans SC','PingFang SC',sans-serif;";
  holder.innerHTML = buildHTML();
  document.body.appendChild(holder);
  try {
    if (window.MathJax) {
      await MathJax.typesetPromise([holder]);
    }
    await html2pdf()
      .set({
        margin: 8,
        filename: `卷子-${paperID || Date.now()}.pdf`,
        image: { type: "jpeg", quality: 0.95 },
        html2canvas: { scale: 2, useCORS: true, backgroundColor: "#ffffff" },
        jsPDF: { unit: "mm", format: "a4", orientation: "portrait" },
        pagebreak: { mode: ["css", "legacy"] },
      })
      .from(holder)
      .save();
    showToast("PDF 已导出 📄");
  } catch (err) {
    showError("PDF 导出失败: " + err.message);
  } finally {
    holder.remove();
  }
});

// ---------- 打印 ----------
el.printBtn.addEventListener("click", () => {
  const win = window.open("", "_blank");
  win.document.write(buildHTML().replace("</head><body>", "</head><body onload='print()'>"));
  win.document.close();
});

// ---------- 设置弹窗 ----------
const SETTING_PROVIDERS = [
  { key: "deepseek", label: "DeepSeek", hasReasoning: true },
  { key: "openai", label: "OpenAI" },
  { key: "gemini", label: "Gemini" },
  { key: "claude", label: "Claude" },
];

// DeepSeek 思考强度：关闭 / high / max（Pro 与 Flash 均支持）
const REASONING_OPTIONS = [
  { value: "", label: "不思考（默认，出题更快）" },
  { value: "high", label: "high（深度思考）" },
  { value: "max", label: "max（最强思考）" },
];

el.settingsBtn.addEventListener("click", openSettings);
el.settingsClose.addEventListener("click", () => el.settingsModal.classList.add("hidden"));
el.settingsModal.addEventListener("click", (e) => {
  if (e.target === el.settingsModal) el.settingsModal.classList.add("hidden");
});

async function openSettings() {
  let data;
  try {
    const res = await apiFetch("/api/config/providers");
    data = await res.json();
  } catch {
    showError("加载设置失败");
    return;
  }
  const info = new Map(data.providers.map((p) => [p.name, p]));

  el.settingsProviders.innerHTML = "";
  SETTING_PROVIDERS.forEach((sp) => {
    const i = info.get(sp.key) || {};
    const block = document.createElement("div");
    block.className = "set-provider";
    block.dataset.provider = sp.key;
    block.innerHTML = `
      <h3>${sp.label}
        <span class="set-status ${i.configured ? "on" : "off"}">${i.configured ? `已配置 (••••${escapeHtml(i.key_tail || "")})` : "未配置"}</span>
      </h3>
      <div class="set-grid">
        <div class="full">
          <label>API Key ${i.configured ? '<button class="set-clear">清空</button>' : ""}</label>
          <input type="password" class="set-key" placeholder="${i.configured ? "已配置（输入新 Key 覆盖）" : "粘贴 API Key"}" autocomplete="new-password">
        </div>
        <div class="set-model-wrap">
          <label>模型 <button class="set-models-btn" data-provider="${sp.key}" title="从厂商获取可用模型列表">🔄 获取列表</button></label>
          <input class="set-model" value="${escapeHtml(i.model || "")}" placeholder="输入或选择模型 ID">
          <div class="set-model-list hidden" data-ml="${sp.key}"></div>
        </div>
        <div>
          <label>Base URL</label>
          <input class="set-url" value="${escapeHtml(i.base_url || "")}">
        </div>
        ${sp.hasReasoning ? `
        <div class="full">
          <label>思考强度 (Thinking Mode)</label>
          <select class="set-reasoning">
            ${REASONING_OPTIONS.map((o) => `<option value="${o.value}" ${(i.reasoning_effort || "") === o.value ? "selected" : ""}>${o.label}</option>`).join("")}
          </select>
          <span class="hint" id="reasoning-hint">开启后 AI 会先深度思考再出题，速度变慢、效果更好</span>
        </div>` : ""}
      </div>`;
    // 清空标记：点击清空后如再输入内容，自动取消清空
    block.querySelector(".set-key").addEventListener("input", () => delete block.dataset.clear);
    block.querySelector(".set-clear")?.addEventListener("click", () => {
      block.querySelector(".set-key").value = "";
      block.dataset.clear = "1";
      block.querySelector(".set-key").focus();
    });
    // 获取模型列表 → 弹出可点击选择的面板（手机浏览器 datalist 不可靠）
    block.querySelector(".set-models-btn").addEventListener("click", async () => {
      const panel = block.querySelector(".set-model-list");
      const btn = block.querySelector(".set-models-btn");
      if (!panel.classList.contains("hidden")) {
        panel.classList.add("hidden");
        return;
      }
      btn.disabled = true;
      btn.textContent = "获取中...";
      try {
        const res = await apiFetch("/api/models/" + sp.key);
        const data = await res.json();
        if (!res.ok) {
          showError(data.error || "获取模型列表失败");
          return;
        }
        panel.innerHTML = "";
        data.models.forEach((m) => {
          const item = document.createElement("div");
          item.className = "set-model-item";
          item.textContent = m;
          item.addEventListener("click", () => {
            block.querySelector(".set-model").value = m;
            panel.classList.add("hidden");
          });
          panel.appendChild(item);
        });
        panel.classList.remove("hidden");
        showToast(`已获取 ${data.models.length} 个模型，点击选择`);
      } catch (err) {
        showError("网络错误: " + err.message);
      } finally {
        btn.disabled = false;
        btn.textContent = "🔄 获取列表";
      }
    });
    el.settingsProviders.appendChild(block);
  });

  // Tavily
  const tavily = document.createElement("div");
  tavily.className = "set-provider";
  tavily.dataset.provider = "tavily";
  tavily.innerHTML = `
    <h3>Tavily 搜索
      <span class="set-status ${data.tavily ? "on" : "off"}">${data.tavily ? "已配置" : "未配置"}</span>
    </h3>
    <div class="set-grid">
      <div class="full">
        <label>API Key ${data.tavily ? '<button class="set-clear">清空</button>' : ""}</label>
        <input type="password" class="set-key" placeholder="${data.tavily ? "已配置（输入新 Key 覆盖）" : "粘贴 Tavily API Key (tvly-...)"}" autocomplete="new-password">
      </div>
    </div>`;
  tavily.querySelector(".set-key").addEventListener("input", () => delete tavily.dataset.clear);
  tavily.querySelector(".set-clear")?.addEventListener("click", () => {
    tavily.querySelector(".set-key").value = "";
    tavily.dataset.clear = "1";
    tavily.querySelector(".set-key").focus();
  });
  el.settingsProviders.appendChild(tavily);

  el.settingsModal.classList.remove("hidden");
  fillAgentSettingsUI();
}

el.settingsSave.addEventListener("click", async () => {
  const body = { providers: {}, tavily: {} };

  // 前端先校验：Key 里不能是 URL 或含空格（防误填）
  let keyErr = "";
  el.settingsProviders.querySelectorAll(".set-provider").forEach((block) => {
    const keyVal = block.querySelector(".set-key").value.trim();
    if (keyVal && (keyVal.includes("://") || /\s/.test(keyVal))) {
      keyErr = `${block.querySelector("h3").textContent.trim()} 的 API Key 看起来像地址而不是 Key，请检查是否填错输入框`;
    }
  });
  if (keyErr) {
    showError("⚠️ " + keyErr);
    return;
  }

  el.settingsProviders.querySelectorAll(".set-provider").forEach((block) => {
    const name = block.dataset.provider;
    const keyInput = block.querySelector(".set-key");
    const keyVal = keyInput.value.trim();
    if (name === "tavily") {
      // nil = 不改动；"" = 清空；其他 = 设置
      body.tavily.api_key = block.dataset.clear === "1" ? "" : (keyVal || undefined);
      return;
    }
    body.providers[name] = {
      api_key: block.dataset.clear === "1" ? "" : (keyVal || undefined),
      model: block.querySelector(".set-model").value.trim() || undefined,
      base_url: block.querySelector(".set-url").value.trim() || undefined,
    };
    const reasoningSel = block.querySelector(".set-reasoning");
    if (reasoningSel) {
      // "" = 关闭思考；非空 = 设置强度
      body.providers[name].reasoning_effort = reasoningSel.value;
    }
  });
  // 过滤掉全空对象，避免误清空（reasoning_effort 也是有效修改）
  Object.keys(body.providers).forEach((k) => {
    const v = body.providers[k];
    if (!v.api_key && !v.model && !v.base_url && !v.reasoning_effort) {
      delete body.providers[k];
    }
  });

  try {
    const res = await apiFetch("/api/config/providers", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    const data = await res.json();
    if (!res.ok) {
      showError(data.error || "保存失败");
      return;
    }
    // AI 工作流配置（精致/快速模式、轮数、memory 上限）存本设备 localStorage：
    // 每用户独立，A 用精致、B 用快速互不影响（不写服务器全局 config）。
    // 注意：先于 loadProviders() 保存，loadProviders 里会合并全局默认 + 本地覆盖。
    localStorage.setItem("quiz-agent-config", JSON.stringify({
      gen_mode: el.agentGenMode.value,
      grade_mode: el.agentGradeMode.value,
      gen_review_rounds: parseInt(el.agentGenRounds.value, 10) || 3,
      grade_review_rounds: parseInt(el.agentGradeRounds.value, 10) || 2,
      gen_memory_tokens: parseInt(el.agentGenMem.value, 10) || 3000,
      grade_memory_tokens: parseInt(el.agentGradeMem.value, 10) || 3000,
      auto_exam_mode: el.agentAutoExam.checked,
    }));
    agentConfig = JSON.parse(localStorage.getItem("quiz-agent-config"));
    el.settingsModal.classList.add("hidden");
    await loadProviders();
    updateAutoExamUI();
    showToast("设置已保存 ✅（AI 工作流仅本设备生效，API Key/模型全局生效）");
  } catch (err) {
    showError("网络错误: " + err.message);
  }
});

// ---------- AI 工作流设置（精致审查模式 + 经验 Memory） ----------
function fillAgentSettingsUI() {
  if (!agentConfig) return;
  el.agentGenMode.value = agentConfig.gen_mode || "quick";
  el.agentGradeMode.value = agentConfig.grade_mode || "quick";
  el.agentGenRounds.value = agentConfig.gen_review_rounds || 3;
  el.agentGenRoundsVal.textContent = agentConfig.gen_review_rounds || 3;
  el.agentGradeRounds.value = agentConfig.grade_review_rounds || 2;
  el.agentGradeRoundsVal.textContent = agentConfig.grade_review_rounds || 2;
  el.agentGenMem.value = agentConfig.gen_memory_tokens || 3000;
  el.agentGenMemVal.textContent = agentConfig.gen_memory_tokens || 3000;
  el.agentGradeMem.value = agentConfig.grade_memory_tokens || 3000;
  el.agentGradeMemVal.textContent = agentConfig.grade_memory_tokens || 3000;
  el.agentAutoExam.checked = !!agentConfig.auto_exam_mode;
  refreshMemoryStatus();
}

async function refreshMemoryStatus() {
  try {
    const res = await apiFetch("/api/memory/status");
    const data = await res.json();
    if (data.gen) {
      el.agentGenMemCur.textContent = data.gen.tokens;
      el.agentGenCompress.classList.toggle("hidden", !data.gen.over);
      if (data.gen.over) el.agentGenMemCur.style.color = "var(--warn)";
      else el.agentGenMemCur.style.color = "";
    }
    if (data.grade) {
      el.agentGradeMemCur.textContent = data.grade.tokens;
      el.agentGradeCompress.classList.toggle("hidden", !data.grade.over);
      if (data.grade.over) el.agentGradeMemCur.style.color = "var(--warn)";
      else el.agentGradeMemCur.style.color = "";
    }
  } catch { /* 忽略 */ }
}

async function compressMemory(kind) {
  try {
    showToast("正在压缩经验，请稍候...");
    const res = await apiFetch("/api/memory/compress/" + kind, { method: "POST" });
    const data = await res.json();
    if (!res.ok) {
      showError(data.error || "压缩失败");
      return;
    }
    showToast(`经验已压缩：${data.tokens} tokens ✅`);
    refreshMemoryStatus();
  } catch (err) {
    showError("网络错误: " + err.message);
  }
}

[el.agentGenRounds, el.agentGradeRounds, el.agentGenMem, el.agentGradeMem].forEach((s) => {
  s.addEventListener("input", () => {
    const val = s.value;
    if (s === el.agentGenRounds) el.agentGenRoundsVal.textContent = val;
    if (s === el.agentGradeRounds) el.agentGradeRoundsVal.textContent = val;
    if (s === el.agentGenMem) el.agentGenMemVal.textContent = val;
    if (s === el.agentGradeMem) el.agentGradeMemVal.textContent = val;
  });
});
el.agentGenCompress.addEventListener("click", () => compressMemory("gen"));
el.agentGradeCompress.addEventListener("click", () => compressMemory("grade"));

// 全 AI 出卷：题目数量 slider 支持 0（AI 决定）；试卷模式分值由 AI 决定
function updateAutoExamUI() {
  const auto = !!(agentConfig && agentConfig.auto_exam_mode);
  el.count.min = auto ? "0" : "1";
  if (auto) {
    // 开启全 AI 时自动清空题量 = AI 决定
    el.count.value = 0;
    el.countVal.textContent = "0（AI 决定）";
  } else {
    // 关闭后恢复默认 10
    if (parseInt(el.count.value, 10) === 0) el.count.value = 10;
    el.countVal.textContent = el.count.value;
  }
  // 试卷模式：全 AI 时禁用分值输入，总分显示"AI 决定"
  el.examBlock.querySelectorAll(".tc-score").forEach((s) => {
    s.disabled = auto;
  });
  if (auto) {
    el.examTotal.textContent = "AI 决定";
  } else {
    updateExamTotal();
  }
}
el.count.addEventListener("input", () => {
  const v = parseInt(el.count.value, 10);
  el.countVal.textContent = v === 0 ? "0 (AI 决定)" : v;
});

// ---------- 备份 / 恢复 ----------
function backupMsg(msg) {
  el.backupMsg.textContent = msg;
  el.backupMsg.classList.remove("hidden");
  clearTimeout(backupMsg._t);
  backupMsg._t = setTimeout(() => el.backupMsg.classList.add("hidden"), 4000);
}

el.backupExport.addEventListener("click", async () => {
  el.backupExport.disabled = true;
  try {
    const res = await apiFetch("/api/backup");
    if (!res.ok) {
      showError((await res.json()).error || "导出失败");
      return;
    }
    const blob = await res.blob();
    const now = new Date();
    const pad = (n) => String(n).padStart(2, "0");
    const filename = `卷子备份-${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}-${pad(now.getHours())}${pad(now.getMinutes())}${pad(now.getSeconds())}.json`;
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = filename;
    a.click();
    URL.revokeObjectURL(url);
    backupMsg(`✅ 已导出 ${filename}`);
  } catch (err) {
    showError("网络错误: " + err.message);
  } finally {
    el.backupExport.disabled = false;
  }
});

el.backupImport.addEventListener("click", () => el.backupFile.click());

el.backupFile.addEventListener("change", async () => {
  const file = el.backupFile.files[0];
  el.backupFile.value = "";
  if (!file) return;
  try {
    const text = await file.text();
    const res = await apiFetch("/api/backup", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: text,
    });
    const data = await res.json();
    if (!res.ok) {
      showError(data.error || "导入失败");
      return;
    }
    backupMsg(`✅ 导入完成：新增 ${data.imported} 张，跳过 ${data.skipped} 张（已存在）`);
    loadHistory();
  } catch (err) {
    showError("网络错误: " + err.message);
  }
});

// ---------- 卷子记录 ----------
async function loadHistory() {
  try {
    const res = await apiFetch("/api/papers");
    const data = await res.json();
    renderHistory(data.papers || []);
  } catch {
    // 忽略 — 历史加载失败不影响主流程
  }
}

function renderHistory(papers) {
  if (!papers.length) {
    el.history.classList.add("hidden");
    return;
  }
  el.history.classList.remove("hidden");
  el.historyCount.textContent = `共 ${papers.length} 张`;
  el.historyList.innerHTML = "";
  papers.forEach((p) => {
    const row = document.createElement("div");
    row.className = "history-item";
    const subject = p.subject || "自定义";
    row.innerHTML = `
      <div class="history-info">
        <div class="history-title">${p.exam_mode ? "📄 " : "📝 "}${escapeHtml(subject)} · ${escapeHtml(p.level)}${p.grade ? escapeHtml(p.grade) : ""} · ${p.count} 题</div>
        <div class="history-sub">${p.created_at} · ${escapeHtml(p.provider)}${p.exam_mode ? " · 试卷" : ""}${p.graded && p.max_score ? ` · ${p.score}/${p.max_score} 分` : ""}</div>
      </div>
      <span class="history-status ${p.graded ? "graded" : "pending"}">${p.graded ? "✅ 已批改" : "⏳ 未作答"}</span>
      <div class="history-actions">
        <button class="btn-ghost" data-open="${p.id}">打开</button>
        <button class="btn-ghost" data-del="${p.id}">删除</button>
      </div>`;
    row.querySelector(`[data-open="${p.id}"]`).addEventListener("click", () => openPaper(p.id));
    row.querySelector(`[data-del="${p.id}"]`).addEventListener("click", () => deletePaper(p.id, row));
    el.historyList.appendChild(row);
  });
}

async function openPaper(id) {
  try {
    const res = await apiFetch("/api/papers/" + id);
    if (!res.ok) {
      showError((await res.json()).error || "打开卷子失败");
      return;
    }
    const paper = await res.json();
    paperID = paper.id;
    currentPaper = {
      questions: paper.questions || [],
      answers: paper.answers || [],
      graded: paper.graded,
      examMode: paper.exam_mode,
      paperTitle: paper.paper_title || "",
      totalScore: paper.total_score || 0,
      sections: paper.sections || [],
      gradeResult: paper.grade_result,
      provider: paper.provider,
      subject: paper.subject,
      level: paper.level,
      eduGrade: paper.grade,
    };
    // 还原表单参数
    setGroupValue("level-group", paper.level);
    fillGrades(paper.level);
    if (paper.grade) el.grade.value = paper.grade;
    setGroupValue("mode-group", paper.exam_mode ? "exam" : "practice");
    applyMode();
    setGroupValue("difficulty-group", paper.difficulty);
    if (paper.subject && [...el.subject.options].some((o) => o.value === paper.subject)) {
      el.subject.value = paper.subject;
      el.subjectCustom.classList.add("hidden");
    } else {
      el.subject.value = "__custom__";
      el.subjectCustom.classList.remove("hidden");
      el.subjectCustom.value = paper.subject || "";
    }
    el.customDesc.value = paper.custom_desc || "";

    // 还原题型配置
    if (paper.exam_mode) {
      const tc = new Map((paper.type_config || []).map((t) => [t.qtype, t]));
      el.examBlock.querySelectorAll(".tc-row").forEach((row) => {
        const type = row.querySelector(".tc-on").dataset.type;
        const cfg = tc.get(type);
        const on = row.querySelector(".tc-on");
        on.checked = !!cfg;
        if (cfg) {
          row.querySelector(".tc-count").value = cfg.count;
          row.querySelector(".tc-score").value = cfg.score;
        }
      });
      updateExamTotal();
    } else {
      const types = new Set(String(paper.question_type || "").split(",").filter(Boolean));
      el.typeChecks.querySelectorAll("input").forEach((c) => {
        c.checked = types.size ? types.has(c.value) : true;
      });
      el.count.value = paper.questions.length;
      el.countVal.textContent = paper.questions.length;
    }

    el.meta.textContent = `${paper.provider} · ${paper.questions.length} 题${paper.exam_mode ? " · 试卷" : ""}${paper.graded ? " · 已批改" : ""}`;
    allShown = false;
    updateToggleAll();
    el.summaryBubble.classList.add("hidden");
    refreshCards();
    if (paper.graded && paper.grade_result) renderBubbles(paper.grade_result);
    el.results.classList.remove("hidden");
    el.results.scrollIntoView({ behavior: "smooth", block: "start" });
    updateGradeState();
    showToast("已打开历史卷子 📖");
  } catch (err) {
    showError("网络错误: " + err.message);
  }
}

function setGroupValue(id, value) {
  const btn = [...$(id).querySelectorAll(".btn-opt")].find((b) => b.dataset.value === value);
  if (!btn) return;
  $(id).querySelectorAll(".btn-opt").forEach((b) => b.classList.remove("active"));
  btn.classList.add("active");
}

async function deletePaper(id, rowEl) {
  if (!confirm("确定删除这张卷子记录吗？")) return;
  try {
    const res = await apiFetch("/api/papers/" + id, { method: "DELETE" });
    if (res.ok) {
      rowEl.remove();
      showToast("已删除卷子记录 🗑️");
      if (paperID === id) paperID = null;
      loadHistory();
    } else {
      showError((await res.json()).error || "删除失败");
    }
  } catch (err) {
    showError("网络错误: " + err.message);
  }
}

// ---------- LaTeX 渲染 ----------
// autoLatex 把含明显数学特征但没有 $ 包裹的文本自动包成 $...$。
// 注意：不能用 "_" 或裸 "^{" 触发（普通文本中的下划线会被误包成公式，
// 导致 MathJax 报 Missing open brace for subscript）。只认明确的
// LaTeX 命令（\frac、\sqrt...）或 "x^2" 这类幂次形式。
const MATH_RE = /\\(frac|dfrac|sqrt|int|sum|lim|log|ln|sin|cos|tan|pi|alpha|beta|gamma|delta|infty|cdot|times|leq|geq|neq|to|rightarrow|begin|left|right|[a-zA-Z]+)|\w\^\d|\w\^\{/;
function autoLatex(text) {
  if (!text || text.includes("$") || text.includes("\\(")) return text;
  if (MATH_RE.test(text)) return "$" + text.trim() + "$";
  return text;
}

// richText 渲染一段可能含 LaTeX 的文本（HTML 转义，保留 $ 供 MathJax 解析）。
function richText(text) {
  const span = document.createElement("span");
  span.innerHTML = escapeHtml(autoLatex(text || ""));
  return span;
}

// 流式渲染防抖（500ms 内最多渲染一次，避免高频重建气泡导致 MathJax 失败）
let chatLastTypeset = 0;
function throttledTypeset(node) {
  const now = Date.now();
  if (now - chatLastTypeset > 500) {
    chatLastTypeset = now;
    typeset(node);
  }
}

// typeset 让 MathJax 渲染容器内新加入的公式（加载失败/解析失败时保持原文）。
function typeset(container) {
  if (!container) return;
  const doTypeset = () => {
    if (window.MathJax && MathJax.typesetPromise) {
      MathJax.typesetPromise([container]).catch(() => {});
    }
  };
  if (document.readyState === "complete" || window.MathJax?.startup?.promise) {
    Promise.resolve(window.MathJax?.startup?.promise).then(doTypeset);
  } else {
    document.addEventListener("mathjax-ready", doTypeset, { once: true });
  }
}

// ---------- helpers ----------
function showError(msg) {
  el.errorMsg.textContent = msg;
  el.errorMsg.classList.remove("hidden");
}
function hideError() {
  el.errorMsg.classList.add("hidden");
}
function showToast(msg) {
  el.toast.textContent = msg;
  el.toast.classList.remove("hidden");
  clearTimeout(showToast._t);
  showToast._t = setTimeout(() => el.toast.classList.add("hidden"), 2600);
}
function escapeHtml(s) {
  return String(s).replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[c]));
}

// CSS 选择器转义（用于 option[value=...] 匹配；纯实现，无原生 API 依赖）
function cssEsc(s) {
  return String(s).replace(/[^a-zA-Z0-9_-]/g, "\\$&");
}

// ================= AI 聊天 =================
// 聊天设置独立于出题设置（仅共享 API Key），存 localStorage。
const CHAT_SETTINGS_KEY = "quiz-chat-settings";
const CHAT_DEFAULT_SYSTEM = `你是 AI 学习助手，集成在 AI 出题系统中，帮助学生理解题目、巩固知识。
你可以用 LaTeX（$...$ 或 $$...$$）表达数学公式。
如果你看到用户贴了一道 JSON 格式的题目，请耐心讲解该题：分析题目考点、给出解题思路、必要时分步骤讲解，除非学生明确要求，不要直接给出最终答案。
回答风格温和、鼓励、有启发，语言简洁。`;

function loadChatSettings() {
  const d = JSON.parse(localStorage.getItem(CHAT_SETTINGS_KEY) || "{}");
  return {
    model: d.model || "deepseek|deepseek-v4-pro",
    reasoning: d.reasoning || "",
    use_search: !!d.use_search,
    context_msgs: d.context_msgs || 10,
    context_all: !!d.context_all, // ∞ 发送全部历史消息
    temperature: d.temperature != null ? d.temperature : 0.7,
    top_p: d.top_p != null ? d.top_p : 1,
    system: d.system || CHAT_DEFAULT_SYSTEM,
  };
}
function saveChatSettings(s) {
  localStorage.setItem(CHAT_SETTINGS_KEY, JSON.stringify(s));
}
function applyChatSettingsUI(s) {
  el.chatReasoning.value = s.reasoning;
  el.chatSearch.checked = s.use_search;
  el.chatCtx.value = s.context_msgs;
  el.chatCtxVal.textContent = s.context_all ? "∞" : s.context_msgs;
  el.chatCtxAll.checked = !!s.context_all;
  el.chatCtx.disabled = !!s.context_all;
  el.chatTemp.value = s.temperature;
  el.chatTempVal.textContent = s.temperature;
  el.chatTopP.value = s.top_p;
  el.chatTopPVal.textContent = s.top_p;
  el.chatSystem.value = s.system;
  // 模型回退：保存的模型不在下拉里时选择第一个可用项并同步
  if (el.chatModel.querySelector(`option[value="${cssEsc(s.model)}"]`)) {
    el.chatModel.value = s.model;
  } else if (el.chatModel.options.length) {
    el.chatModel.selectedIndex = 0;
    chatSettings.model = el.chatModel.value;
    saveChatSettings(chatSettings);
  }
}

let chatSettings = loadChatSettings();
let chatSession = null;   // {id, messages: [{role, content}]}
let chatStreaming = false;
let chatPaper = null;     // 上传的卷子 {questions, ...}
let providerCache = null; // 页面加载时缓存的厂商数据（模型下拉优先用，防 fetch 被网络层拦截）
let providerModelsCache = null; // 各厂商完整模型列表 {deepseek: {label, models: [...]}}

// 拉取已配置厂商的完整模型列表（pro/flash/全部），失败时静默跳过。
async function loadProviderModels() {
  if (!providerCache) return;
  const configured = providerCache.filter((p) => p.configured);
  const jobs = configured.map(async (p) => {
    try {
      const ctrl = new AbortController();
      const timer = setTimeout(() => ctrl.abort(), 8000);
      const res = await apiFetch(`/api/models/${p.name}`, { signal: ctrl.signal });
      clearTimeout(timer);
      if (!res.ok) return null;
      const data = await res.json();
      if (data && Array.isArray(data.models) && data.models.length) {
        return { name: p.name, label: p.label, models: data.models };
      }
      return null;
    } catch {
      return null;
    }
  });
  const results = await Promise.all(jobs);
  providerModelsCache = {};
  results.filter(Boolean).forEach((r) => (providerModelsCache[r.name] = r));
  // 聊天界面已打开则刷新下拉
  if (!el.chatModal.classList.contains("hidden")) buildChatModelSelect();
}

// 构建模型下拉：每个已配置厂商列出其全部模型 → "厂商|模型"。
function renderChatModelSelect() {
  const list = providerCache || [];
  const configured = list.filter((p) => p.configured);
  (configured.length ? configured : list).forEach((p) => {
    const full = providerModelsCache && providerModelsCache[p.name];
    const models = (full && full.models) || [p.model];
    models.forEach((m) => {
      const opt = document.createElement("option");
      opt.value = `${p.name}|${m}`;
      opt.textContent = `${full ? full.label : p.label}: ${m}`;
      el.chatModel.appendChild(opt);
    });
  });
  if (!el.chatModel.options.length) {
    const opt = document.createElement("option");
    opt.value = "";
    opt.textContent = "未配置 API Key，请先到设置配置";
    el.chatModel.appendChild(opt);
  }
}

// 只同步模型下拉的选中值（不碰滑块等控件，避免拖动中被重置）
function syncChatModelSelect() {
  if (!el.chatModel.options.length) return;
  if (el.chatModel.querySelector(`option[value="${cssEsc(chatSettings.model)}"]`)) {
    el.chatModel.value = chatSettings.model;
  } else {
    el.chatModel.selectedIndex = 0;
    chatSettings.model = el.chatModel.value;
    saveChatSettings(chatSettings);
  }
}

async function buildChatModelSelect() {
  // 立即用缓存渲染（不等网络）
  if (providerCache && providerCache.length) {
    el.chatModel.innerHTML = "";
    renderChatModelSelect();
    syncChatModelSelect();
  }
  // 后台 fetch 刷新厂商数据 + 失败重试
  for (let attempt = 0; attempt < 3; attempt++) {
    try {
      const ctrl = new AbortController();
      const timer = setTimeout(() => ctrl.abort(), 8000);
      const res = await apiFetch("/api/config/providers", { signal: ctrl.signal });
      clearTimeout(timer);
      if (!res.ok) throw new Error("HTTP " + res.status);
      const data = await res.json();
      if (data && Array.isArray(data.providers)) {
        providerCache = data.providers;
        el.chatModel.innerHTML = "";
        renderChatModelSelect();
        syncChatModelSelect(); // 只更新模型下拉，不重置滑块（防拖动抖动）
        loadProviderModels(); // 后台拉全模型列表，完成后刷新
      }
      return;
    } catch (err) {
      if (attempt < 2) {
        await new Promise((r) => setTimeout(r, 800));
        continue;
      }
      if (!providerCache || !providerCache.length) {
        el.chatModel.innerHTML = `<option value="">网络异常，点击重试</option>`;
        el.chatModel.onclick = () => buildChatModelSelect();
      }
      return; // 有缓存则静默失败，用缓存
    }
  }
}

function openChat() {
  el.chatModal.classList.remove("hidden");
  buildChatModelSelect();
  loadChatSessionList();
  if (!chatSession) newChatSession();
  el.chatInput.focus();
}
function closeChat() {
  el.chatModal.classList.add("hidden");
}

// 聊天按钮：全屏打开/关闭（电脑端与移动端一致）
el.chatBtn.addEventListener("click", () => {
  if (el.chatModal.classList.contains("hidden")) {
    openChat();
  } else {
    closeChat();
  }
});

el.chatClose.addEventListener("click", closeChat);
el.chatNew.addEventListener("click", () => { newChatSession(); loadChatSessionList(); });

function newChatSession() {
  chatSession = { id: null, messages: [] };
  el.chatMessages.innerHTML = "";
  el.chatTitle.textContent = "💬 AI 聊天（新会话）";
  chatPaper = null;
  el.chatPaperPanel.classList.add("hidden");
}

// 渲染一条消息气泡
function appendChatMsg(role, content, streaming) {
  const wrap = document.createElement("div");
  wrap.className = "chat-msg " + (role === "user" ? "user" : "ai") + (streaming ? " streaming" : "");
  const bubble = document.createElement("div");
  bubble.className = "chat-bubble";
  wrap.appendChild(bubble);
  if (role === "user") {
    bubble.textContent = content;
  } else {
    bubble.appendChild(richText(content));
  }
  el.chatMessages.appendChild(wrap);
  el.chatMessages.scrollTop = el.chatMessages.scrollHeight;
  if (role !== "user") typeset(bubble);
  return { wrap, bubble };
}

// 发送消息（SSE 流式接收）
async function sendChatMessage(content) {
  if (!content || chatStreaming) return;
  if (!chatSession) newChatSession();
  chatSession.messages.push({ role: "user", content });
  appendChatMsg("user", content);

  const ai = appendChatMsg("assistant", "", true);
  const [provider, model] = (chatSettings.model || "deepseek|").split("|");

  // 上下文：∞ 全部历史 / 否则保留最后 N 条
  const N = chatSettings.context_msgs;
  const src = chatSettings.context_all ? chatSession.messages : chatSession.messages.slice(-N);
  const msgs = src.map((m) => ({ role: m.role, content: m.content }));

  chatStreaming = true;
  el.chatSend.disabled = true;
  let acc = "";
  // 180s 超时兜底：AI 流卡住时自动中断并重置状态（否则回车/发送永久失效）
  const ctrl = new AbortController();
  const chatTimer = setTimeout(() => ctrl.abort(), 180000);
  try {
    const res = await apiFetch("/api/chat", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      signal: ctrl.signal,
      body: JSON.stringify({
        provider,
        model: model || undefined,
        reasoning_effort: chatSettings.reasoning || undefined,
        temperature: chatSettings.temperature,
        top_p: chatSettings.top_p,
        use_search: chatSettings.use_search,
        system: chatSettings.system || undefined,
        messages: msgs,
      }),
    });
    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      throw new Error(err.error || `HTTP ${res.status}`);
    }
    // 流式读取 SSE
    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let buf = "";
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      buf += decoder.decode(value, { stream: true });
      let idx;
      while ((idx = buf.indexOf("\n\n")) >= 0) {
        const chunk = buf.slice(0, idx);
        buf = buf.slice(idx + 2);
        const line = chunk.split("\n").find((l) => l.startsWith("data:"));
        if (!line) continue;
        const data = line.slice(5).trim();
        if (data === "[DONE]") { buf = ""; break; }
        try {
          const j = JSON.parse(data);
          if (j.delta) {
            acc += j.delta;
            ai.bubble.textContent = "";
            ai.bubble.appendChild(richText(acc));
            // 流式期间防抖渲染（500ms），避免高频重建气泡导致 MathJax 渲染失败
            throttledTypeset(ai.bubble);
            el.chatMessages.scrollTop = el.chatMessages.scrollHeight;
          } else if (j.error) {
            throw new Error(j.error);
          }
        } catch (e) {
          if (e.message && e.message !== "Unexpected end of JSON input") throw e;
        }
      }
    }
    if (!acc) throw new Error("AI 没有返回内容，请重试");
    chatSession.messages.push({ role: "assistant", content: acc });
    saveChatSession();
    // 流结束：最终渲染一次完整公式
    ai.bubble.textContent = "";
    ai.bubble.appendChild(richText(acc));
    typeset(ai.bubble);
  } catch (err) {
    ai.wrap.classList.remove("streaming");
    const errEl = document.createElement("div");
    errEl.className = "chat-msg-err";
    errEl.textContent = "⚠️ " + (err.name === "AbortError" ? "AI 响应超时（180秒），已重置，可重新发送" : (err.message || "网络错误"));
    ai.bubble.appendChild(errEl);
  } finally {
    clearTimeout(chatTimer);
    ai.wrap.classList.remove("streaming");
    chatStreaming = false;
    el.chatSend.disabled = false;
    el.chatInput.focus();
    loadChatSessionList();
  }
}

// 保存会话到后端
async function saveChatSession() {
  if (!chatSession || !chatSession.messages.length) return;
  try {
    const body = {
      id: chatSession.id || undefined,
      title: chatSession.title,
      provider: (chatSettings.model || "deepseek|").split("|")[0],
      model: (chatSettings.model || "|").split("|")[1] || "",
      reasoning_effort: chatSettings.reasoning,
      temperature: chatSettings.temperature,
      top_p: chatSettings.top_p,
      messages: chatSession.messages,
      paper_id: chatPaper && chatPaper.id,
    };
    const res = await apiFetch("/api/chat/sessions", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    const data = await res.json();
    if (res.ok && data.id) {
      chatSession.id = data.id;
      chatSession.title = data.title;
      el.chatTitle.textContent = `💬 ${data.title}`;
    }
  } catch { /* 保存失败不阻塞聊天 */ }
}

// 会话历史列表
async function loadChatSessionList() {
  try {
    const res = await apiFetch("/api/chat/sessions");
    const data = await res.json();
    el.chatSessionList.innerHTML = "";
    (data.sessions || []).forEach((s) => {
      const item = document.createElement("div");
      item.className = "chat-session-item" + (chatSession && chatSession.id === s.id ? " active" : "");
      item.innerHTML = `
        <div class="sess-info" style="flex:1;min-width:0">
          <div class="sess-title">${escapeHtml(s.title || "未命名")}</div>
          <div class="sess-sub">${s.updated_at} · ${s.msg_count} 条</div>
        </div>
        <button class="sess-del" data-del="${s.id}">🗑️</button>`;
      item.querySelector(".sess-info").addEventListener("click", () => openChatSession(s.id));
      item.querySelector(".sess-del").addEventListener("click", async (e) => {
        e.stopPropagation();
        if (!confirm("删除这个会话？")) return;
        await apiFetch("/api/chat/sessions/" + s.id, { method: "DELETE" });
        if (chatSession && chatSession.id === s.id) newChatSession();
        loadChatSessionList();
      });
      el.chatSessionList.appendChild(item);
    });
  } catch { /* 忽略 */ }
}

async function openChatSession(id) {
  try {
    const res = await apiFetch("/api/chat/sessions/" + id);
    if (!res.ok) return;
    const s = await res.json();
    chatSession = {
      id: s.id,
      title: s.title,
      messages: (s.messages || []).map((m) => ({ role: m.role, content: m.content })),
    };
    el.chatMessages.innerHTML = "";
    chatSession.messages.forEach((m) => appendChatMsg(m.role, m.content, false));
    el.chatTitle.textContent = `💬 ${s.title || "会话"}`;
    el.chatDrawer.classList.add("hidden");
    loadChatSessionList();
    // 恢复该会话的模型设置（会话内独立参数）
    if (s.provider && s.model) {
      const v = `${s.provider}|${s.model}`;
      if (el.chatModel.querySelector(`option[value="${cssEsc(v)}"]`)) {
        el.chatModel.value = v;
        chatSettings.model = v;
        saveChatSettings(chatSettings);
      }
    }
  } catch { /* 忽略 */ }
}

el.chatHistoryBtn.addEventListener("click", () => {
  el.chatDrawer.classList.toggle("hidden");
  loadChatSessionList();
});
el.chatDrawerClose.addEventListener("click", () => el.chatDrawer.classList.add("hidden"));

// 发送：按钮 + 回车
el.chatSend.addEventListener("click", () => {
  const v = el.chatInput.value.trim();
  if (!v) return;
  el.chatInput.value = "";
  el.chatInput.style.height = "auto";
  sendChatMessage(v);
});
// 键盘友好：电脑端回车发送、Shift+回车换行；输入法组合中回车不误发
el.chatInput.addEventListener("keydown", (e) => {
  if (e.isComposing || e.keyCode === 229) return; // 中文输入法候选确认
  if (e.key === "Enter" && !e.shiftKey) {
    e.preventDefault();
    el.chatSend.click();
  }
});
el.chatInput.addEventListener("input", () => {
  el.chatInput.style.height = "auto";
  el.chatInput.style.height = Math.min(el.chatInput.scrollHeight, 120) + "px";
});

// 工具行事件
el.chatModel.addEventListener("change", () => {
  chatSettings.model = el.chatModel.value;
  saveChatSettings(chatSettings);
});
el.chatReasoning.addEventListener("change", () => {
  chatSettings.reasoning = el.chatReasoning.value;
  saveChatSettings(chatSettings);
});
el.chatSearch.addEventListener("change", () => {
  chatSettings.use_search = el.chatSearch.checked;
  saveChatSettings(chatSettings);
});

// 对话设置面板（内联 z-index 强制置顶，防任何层叠问题）
el.chatSettingsBtn.addEventListener("click", () => {
  applyChatSettingsUI(chatSettings);
  el.chatSettingsModal.style.zIndex = "200";
  el.chatSettingsModal.classList.remove("hidden");
});
el.chatSettingsClose.addEventListener("click", () => el.chatSettingsModal.classList.add("hidden"));
el.chatSettingsModal.addEventListener("click", (e) => {
  if (e.target === el.chatSettingsModal) el.chatSettingsModal.classList.add("hidden");
});
function bindChatSlider(input, valEl, fmt) {
  input.addEventListener("input", () => {
    valEl.textContent = fmt(input.value);
  });
  input.addEventListener("change", () => {
    const v = parseFloat(input.value);
    if (input === el.chatCtx) chatSettings.context_msgs = v;
    if (input === el.chatTemp) chatSettings.temperature = v;
    if (input === el.chatTopP) chatSettings.top_p = v;
    saveChatSettings(chatSettings);
  });
}
el.chatCtxAll.addEventListener("change", () => {
  chatSettings.context_all = el.chatCtxAll.checked;
  el.chatCtx.disabled = chatSettings.context_all;
  el.chatCtxVal.textContent = chatSettings.context_all ? "∞" : el.chatCtx.value;
  saveChatSettings(chatSettings);
});
bindChatSlider(el.chatCtx, el.chatCtxVal, (v) => v);
bindChatSlider(el.chatTemp, el.chatTempVal, (v) => parseFloat(v).toFixed(1));
bindChatSlider(el.chatTopP, el.chatTopPVal, (v) => parseFloat(v).toFixed(2));
el.chatSystem.addEventListener("change", () => {
  chatSettings.system = el.chatSystem.value;
  saveChatSettings(chatSettings);
});
// 恢复默认 System Prompt（直接绑定 + 事件委托双保险，任何情况都能点）
function resetChatSystem() {
  chatSettings.system = CHAT_DEFAULT_SYSTEM;
  if (el.chatSystem) el.chatSystem.value = CHAT_DEFAULT_SYSTEM;
  saveChatSettings(chatSettings);
  showToast("已恢复默认 System Prompt ✅");
}
el.chatSystemReset.addEventListener("click", resetChatSystem);
el.chatSettingsModal.addEventListener("click", (e) => {
  if (e.target.closest("#chat-system-reset")) resetChatSystem();
});

// 选择卷子 → 挑题提问（弹窗从历史卷子中选择 / 上传文件）
el.chatUseCurrent = $("chat-use-current");
el.chatUseCurrent.addEventListener("click", openChatPaperModal);

async function openChatPaperModal() {
  try {
    const res = await apiFetch("/api/papers");
    const data = await res.json();
    const list = data.papers || [];
    const listEl = el.chatPaperModalList;
    listEl.innerHTML = "";
    if (!list.length) {
      listEl.innerHTML = `<div class="history-empty">还没有任何卷子，请先出题</div>`;
    }
    list.forEach((p) => {
      const item = document.createElement("div");
      item.className = "chat-paper-item";
      const title = `${p.exam_mode ? "📄" : "📝"} ${p.subject || "自定义"} · ${p.level || ""}${p.grade || ""} · ${p.count} 题`;
      item.innerHTML = `<span class="pstem">${escapeHtml(title)}</span><span class="hint" style="margin-left:auto">${p.created_at}</span>`;
      item.addEventListener("click", () => loadChatPaper(p.id));
      listEl.appendChild(item);
    });
    el.chatPaperModal.style.zIndex = "200";
    el.chatPaperModal.classList.remove("hidden");
  } catch {
    showToast("⚠️ 卷子列表加载失败");
  }
}
el.chatPaperModalClose.addEventListener("click", () => el.chatPaperModal.classList.add("hidden"));
el.chatPaperModal.addEventListener("click", (e) => {
  if (e.target === el.chatPaperModal) el.chatPaperModal.classList.add("hidden");
});

async function loadChatPaper(id) {
  try {
    const res = await apiFetch("/api/papers/" + id);
    if (!res.ok) throw new Error("HTTP " + res.status);
    const p = await res.json();
    if (!p.questions || !p.questions.length) throw new Error("该卷子没有题目");
    chatPaper = {
      id: p.id,
      title: p.paper_title || `${p.level || ""}${p.grade || ""}${p.subject || ""}卷子` || "卷子",
      questions: p.questions,
    };
    el.chatPaperModal.classList.add("hidden");
    renderChatPaperList();
    appendChatMsg("assistant", `已加载卷子《${chatPaper.title}》，共 ${chatPaper.questions.length} 道题，点击下方题目即可提问。`, false);
    saveChatSession();
    showToast("已加载卷子 📄");
  } catch (err) {
    showToast("⚠️ 加载卷子失败: " + err.message);
  }
}
el.chatUpload.addEventListener("click", () => el.chatPaperFile.click());
el.chatPaperFile.addEventListener("change", async () => {
  const file = el.chatPaperFile.files[0];
  el.chatPaperFile.value = "";
  if (!file) return;
  try {
    const text = await file.text();
    const data = JSON.parse(text);
    let questions = [];
    let paperTitle = "";
    if (Array.isArray(data)) {
      questions = data;
    } else if (data.questions) {
      questions = data.questions;
      paperTitle = data.paper_title || file.name;
    } else if (data.papers && data.papers[0] && data.papers[0].questions) {
      // 备份文件格式
      const p = data.papers[0];
      questions = p.questions || [];
      paperTitle = p.paper_title || p.subject || file.name;
    }
    if (!questions.length) throw new Error("文件中没有题目");
    chatPaper = { id: data.id, title: paperTitle, questions };
    renderChatPaperList();
    appendChatMsg("assistant", `已加载卷子《${paperTitle || file.name}》共 ${questions.length} 道题，点击下方题目即可提问。`, false);
    saveChatSession();
  } catch (err) {
    showToast("⚠️ 卷子解析失败: " + err.message);
  }
});
el.chatPaperToggle.addEventListener("click", () => {
  const list = el.chatPaperList;
  list.classList.toggle("hidden");
  el.chatPaperToggle.textContent = list.classList.contains("hidden") ? "展开 ▸" : "收起 ▾";
});
function renderChatPaperList() {
  if (!chatPaper) return;
  el.chatPaperTitle.textContent = `📄 ${chatPaper.title || "卷子"}（${chatPaper.questions.length} 题）`;
  el.chatPaperList.innerHTML = "";
  chatPaper.questions.forEach((q, i) => {
    const item = document.createElement("div");
    item.className = "chat-paper-item";
    const stem = (q.stem || "").replace(/\$/g, "");
    item.innerHTML = `<span class="pnum">${i + 1}</span><span class="pstem">${escapeHtml(stem.slice(0, 60))}${stem.length > 60 ? "…" : ""}</span>`;
    item.addEventListener("click", () => {
      const qj = JSON.stringify({ ...q, user_answer: "" });
      sendChatMessage(`请帮我讲解这道题（这是试卷中的一道题 JSON）：\n${qj}`);
    });
    el.chatPaperList.appendChild(item);
  });
}

// 题目长按/右键 → 询问菜单
let askQuestionIndex = null;
let askTimer = null;
function showAskMenu(x, y, idx) {
  askQuestionIndex = idx;
  el.askMenu.style.left = Math.min(x, window.innerWidth - 160) + "px";
  el.askMenu.style.top = Math.min(y, window.innerHeight - 60) + "px";
  el.askMenu.classList.remove("hidden");
}
function hideAskMenu() {
  el.askMenu.classList.add("hidden");
  askQuestionIndex = null;
}
el.askMenuItem.addEventListener("click", () => {
  // 先读取索引再隐藏菜单（hideAskMenu 会清空 askQuestionIndex）
  const idx = askQuestionIndex;
  hideAskMenu();
  if (idx == null || !currentPaper || !currentPaper.questions) {
    showToast("⚠️ 请先打开一张卷子再询问题目");
    return;
  }
  const q = currentPaper.questions[idx];
  if (!q) {
    showToast("⚠️ 题目不存在，请重新打开卷子");
    return;
  }
  const qj = JSON.stringify({
    ...q,
    user_answer: (currentPaper.answers && currentPaper.answers[idx]) || "",
  });
  openChat();
  // 延迟发送，确保聊天界面渲染完成后再发起流式请求
  setTimeout(() => {
    sendChatMessage(`请帮我讲解这道题（这是试卷中的一道题 JSON，含我的作答）：\n${qj}`);
  }, 150);
});
document.addEventListener("click", (e) => {
  if (!el.askMenu.classList.contains("hidden") && !el.askMenu.contains(e.target)) hideAskMenu();
});

// 在 questionCard 挂载询问事件（在卡片 click 监听前追加）
function attachAskEvents(card, idx) {
  card.addEventListener("contextmenu", (e) => {
    e.preventDefault();
    showAskMenu(e.clientX, e.clientY, idx);
  });
  const touchStart = (e) => {
    // 图形题长按走放大预览（attachFigZoom），不与询问菜单冲突
    if (e.target.closest(".q-fig")) return;
    askTimer = setTimeout(() => {
      const t = e.touches[0];
      showAskMenu(t.clientX, t.clientY, idx);
    }, 500);
  };
  const touchEnd = () => clearTimeout(askTimer);
  card.addEventListener("touchstart", touchStart, { passive: true });
  card.addEventListener("touchend", touchEnd);
  card.addEventListener("touchmove", touchEnd);
}

// ---------- 生成中终端面板 ----------
const TERM_TAGS = {
  main: "⚙️ 主模型",
  review: "🔍 子Agent",
  revise: "✏️ 修正",
  memory: "📓 经验",
  system: "💬 系统",
  done: "✅ 完成",
  error: "❌ 错误",
};
let termTimer = null;
let termPolling = false;
let termLastCount = 0;

function openTerminal() {
  el.termWindow.classList.remove("hidden");
  termLastCount = 0;
  el.termLog.innerHTML = "";
  el.termStream.textContent = "等待任务…";
  el.termStream.classList.remove("active");
  el.termCot.textContent = "（思考链未开启）";
  el.termCot.classList.remove("active");
  // 恢复上次位置
  const pos = JSON.parse(localStorage.getItem("quiz-term-pos") || "null");
  if (pos) {
    el.termWindow.style.left = pos.left + "px";
    el.termWindow.style.top = pos.top + "px";
    el.termWindow.style.right = "auto";
    el.termWindow.style.bottom = "auto";
  }
  if (!termPolling) {
    termPolling = true;
    pollProgress();
  }
}
function closeTerminal() {
  el.termWindow.classList.add("hidden");
  termPolling = false;
}

// 可拖动标题栏（触屏 + 鼠标）
function initTermDrag() {
  const win = el.termWindow;
  const bar = el.termTitlebar;
  let dragging = false, startX = 0, startY = 0, ox = 0, oy = 0;
  const down = (e) => {
    dragging = true;
    const pt = e.touches ? e.touches[0] : e;
    startX = pt.clientX; startY = pt.clientY;
    const rect = win.getBoundingClientRect();
    ox = rect.left; oy = rect.top;
    bar.style.cursor = "grabbing";
  };
  const move = (e) => {
    if (!dragging) return;
    const pt = e.touches ? e.touches[0] : e;
    let nx = ox + (pt.clientX - startX);
    let ny = oy + (pt.clientY - startY);
    nx = Math.max(0, Math.min(nx, window.innerWidth - 60));
    ny = Math.max(0, Math.min(ny, window.innerHeight - 40));
    win.style.left = nx + "px";
    win.style.top = ny + "px";
    win.style.right = "auto";
    win.style.bottom = "auto";
  };
  const up = () => {
    if (!dragging) return;
    dragging = false;
    bar.style.cursor = "grab";
    localStorage.setItem("quiz-term-pos", JSON.stringify({
      left: win.offsetLeft, top: win.offsetTop,
    }));
  };
  bar.addEventListener("mousedown", down);
  document.addEventListener("mousemove", move);
  document.addEventListener("mouseup", up);
  bar.addEventListener("touchstart", down, { passive: true });
  document.addEventListener("touchmove", move, { passive: true });
  document.addEventListener("touchend", up, { passive: true });
}
initTermDrag();

let lastStreamKey = ""; // 流会话标识（kind+since），变化时清空显示
async function pollProgress() {
  if (!termPolling) return;
  try {
    const res = await apiFetch("/api/progress/events");
    const data = await res.json();
    const events = data.events || [];
    // 追加新事件
    for (let i = termLastCount; i < events.length; i++) {
      const ev = events[i];
      const line = document.createElement("div");
      line.className = "term-line " + (ev.kind || "system");
      const t = (ev.at || "").slice(11, 19); // HH:MM:SS
      line.innerHTML = `<span class="term-time">${t}</span><span class="term-tag ${ev.kind || "system"}">${TERM_TAGS[ev.kind] || "💬"}</span><span class="term-msg"></span>`;
      line.querySelector(".term-msg").textContent = ev.msg || "";
      el.termLog.appendChild(line);
      el.termLog.scrollTop = el.termLog.scrollHeight;
    }
    termLastCount = events.length;

    // 实时输出流（AI 正在吐的内容 + 思考链 COT）
    const st = data.stream;
    if (st && (st.text || st.cot)) {
      const key = st.kind + "|" + st.since;
      if (key !== lastStreamKey) {
        lastStreamKey = key;
        el.termStream.textContent = "";
        el.termCot.textContent = "";
      }
      const label = TERM_TAGS[st.kind] || "💬";
      if (st.cot) {
        el.termCot.textContent = `🧠 [${label} 思考] ${st.cot}`;
        el.termCot.classList.add("active");
        el.termCot.scrollTop = el.termCot.scrollHeight;
      }
      if (st.text) {
        el.termStream.textContent = `📝 [${label}] ${st.text}`;
        el.termStream.classList.add("active");
        el.termStream.scrollTop = el.termStream.scrollHeight;
      }
    } else {
      lastStreamKey = "";
      el.termStream.classList.remove("active");
      el.termCot.classList.remove("active");
      if (!el.termStream.textContent || el.termStream.textContent === "等待任务…" || el.termStream.textContent === "⏳ 任务进行中…") {
        el.termStream.textContent = data.busy ? "⏳ 任务进行中…（当前步骤无实时输出）" : "等待任务…";
        el.termCot.textContent = "（思考链未开启）";
      }
    }

    el.termStatus.textContent = data.busy ? ("⏳ " + (data.task || "工作中…")) : "空闲";
    if (termPolling) setTimeout(pollProgress, 800);
  } catch {
    if (termPolling) setTimeout(pollProgress, 1500);
  }
}

// 长按 / 右键"生成"按钮 → 打开终端
let genLongPress = null;
el.generateBtn.addEventListener("contextmenu", (e) => {
  e.preventDefault();
  openTerminal();
});
el.generateBtn.addEventListener("touchstart", () => {
  genLongPress = setTimeout(openTerminal, 500);
}, { passive: true });
el.generateBtn.addEventListener("touchend", () => clearTimeout(genLongPress));
el.generateBtn.addEventListener("touchmove", () => clearTimeout(genLongPress));

el.termClose.addEventListener("click", closeTerminal);

// ---------- 主题切换（经典蓝 / 樱花粉 / 落日黄 / 极简黑白） ----------
const THEME_KEY = "quiz-theme";
const THEMES = ["classic", "sakura", "sunset", "minimal"];

function applyTheme(t, animate) {
  if (!THEMES.includes(t)) t = "classic";
  if (animate) document.body.classList.add("theme-transition");
  THEMES.forEach((x) => document.body.classList.toggle("theme-" + x, x === t && t !== "classic"));
  document.body.classList.toggle("theme-classic", t === "classic");
  localStorage.setItem(THEME_KEY, t);
  el.themePanel.querySelectorAll(".theme-opt").forEach((o) => {
    o.classList.toggle("active", o.dataset.theme === t);
  });
  el.themeBtn.textContent = { classic: "🎨 主题", sakura: "🌸 主题", sunset: "🌇 主题", minimal: "◐ 主题" }[t];
  setTimeout(() => document.body.classList.remove("theme-transition"), 450);
}

el.themeBtn.addEventListener("click", (e) => {
  e.stopPropagation();
  el.themePanel.classList.toggle("hidden");
});
el.themePanel.querySelectorAll(".theme-opt").forEach((o) => {
  o.addEventListener("click", () => {
    applyTheme(o.dataset.theme, true);
    el.themePanel.classList.add("hidden");
  });
});
document.addEventListener("click", (e) => {
  if (!el.themePanel.classList.contains("hidden") && !el.themePanel.contains(e.target) && e.target !== el.themeBtn) {
    el.themePanel.classList.add("hidden");
  }
});

// 樱花主题动态气泡：4 个超大模糊色块（blob），缓慢游动 + 呼吸缩放
function initBubbles() {
  if (!el.bubbles) return;
  ["b1", "b2", "b3", "b4"].forEach((c) => {
    const s = document.createElement("span");
    s.className = c;
    el.bubbles.appendChild(s);
  });
}

// 滑块填充：已覆盖部分淡粉（JS 同步 --fill 百分比）
function updateSliderFill(slider) {
  const min = parseFloat(slider.min) || 0;
  const max = parseFloat(slider.max) || 100;
  const pct = ((parseFloat(slider.value) - min) / (max - min)) * 100;
  slider.style.setProperty("--fill", pct + "%");
}
document.querySelectorAll("input[type=range]").forEach((s) => {
  updateSliderFill(s);
  s.addEventListener("input", () => updateSliderFill(s));
});

// 独立聊天页（/chat）：隐藏主内容，自动全屏打开聊天
if (location.pathname === "/chat") {
  document.body.classList.add("chat-page");
}

// ---------- init ----------
applyTheme(localStorage.getItem(THEME_KEY) || "classic"); // 默认经典蓝
initBubbles();
applyMode();
fillSubjectTypes();
updateAutoExamUI();
loadProviders().then(() => {
  loadProviderModels();
  updateAutoExamUI(); // agentConfig 加载完成后刷新全 AI 联动
});
loadHistory();
