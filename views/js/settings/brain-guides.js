// 各 AI Provider 的安裝與登入教學，精靈、AI Provider 區與下一步清單共用；limit 是該 Provider 固定顯示的限制說明。指令是 Windows PowerShell 指令，依各家官方
// 文件；改指令前要重新對照 links 的頁面。install 與 login 合計 3 到 5 步；command 有值時畫面提供複製按鈕。
const BRAIN_GUIDES = {
  'claude-code': {
    name: 'Claude Code',
    install: [
      { text: '安裝 Node.js 22 以上（下載頁：nodejs.org）。裝好後開一個新的 PowerShell，確認版本。', command: 'node --version' },
      { text: '安裝 Claude Code。', command: 'irm https://claude.ai/install.ps1 | iex' },
      { text: '安裝 telebrain 連接 Claude Code 用的轉接器。', command: 'npm install -g @agentclientprotocol/claude-agent-acp' },
    ],
    login: [
      { text: '執行 claude，照瀏覽器畫面登入。免費方案不含 Claude Code。', command: 'claude' },
    ],
    links: [
      { label: 'Claude Code 安裝說明', url: 'https://code.claude.com/docs/en/setup' },
      { label: '轉接器 claude-agent-acp', url: 'https://github.com/agentclientprotocol/claude-agent-acp' },
    ],
  },
  cursor: {
    name: 'Cursor',
    limit: '收件匣的主動建議、分類、討論不能用，也不能用於 AI 建議外部同步設定',
    install: [
      { text: '在 PowerShell 安裝 Cursor CLI。', command: "irm 'https://cursor.com/install?win32=true' | iex" },
      { text: '開一個新的 PowerShell，確認裝好了。', command: 'agent --version' },
    ],
    login: [
      { text: '登入，指令會打開瀏覽器。', command: 'agent login' },
    ],
    links: [
      { label: 'Cursor CLI 安裝說明', url: 'https://cursor.com/docs/cli/installation' },
      { label: 'Cursor CLI 登入說明', url: 'https://cursor.com/docs/cli/reference/authentication' },
    ],
  },
  agy: {
    name: 'Antigravity',
    limit: '收件匣的主動建議、分類、討論不能用，也不能用於 AI 建議外部同步設定',
    install: [
      { text: '在 PowerShell 安裝 Antigravity CLI。', command: 'irm https://antigravity.google/cli/install.ps1 | iex' },
      { text: '開一個新的 PowerShell，確認裝好了。', command: 'agy --version' },
    ],
    login: [
      { text: '執行 agy，第一次會打開瀏覽器，用 Google 帳號登入。', command: 'agy' },
    ],
    links: [
      { label: 'Antigravity CLI 安裝說明', url: 'https://antigravity.google/docs/getting-started?tab=cli' },
      { label: 'Antigravity CLI 的 ACP 說明', url: 'https://antigravity.google/docs/cli/acp/' },
    ],
  },
  kiro: {
    name: 'Kiro',
    install: [
      { text: '官方列出的 Windows 版本是 Windows 11。在 PowerShell 安裝 Kiro CLI。', command: 'irm https://cli.kiro.dev/install.ps1 | iex' },
      { text: '開一個新的 PowerShell，確認裝好了。', command: 'kiro-cli --version' },
    ],
    login: [
      { text: '登入，照畫面選擇登入方式。', command: 'kiro-cli login' },
    ],
    links: [
      { label: 'Kiro CLI 安裝說明', url: 'https://kiro.dev/docs/getting-started/installation/' },
      { label: 'Kiro 登入說明', url: 'https://kiro.dev/docs/getting-started/authentication/' },
    ],
  },
  codex: {
    name: 'Codex',
    limit: '可做收件匣分類與主動建議分析（注意聊天中的提示注入），不能用於建議討論與 AI 建議外部同步設定',
    install: [
      { text: '開一個新的 PowerShell，安裝 Codex CLI。', command: 'powershell -ExecutionPolicy ByPass -c "irm https://chatgpt.com/codex/install.ps1 | iex"' },
    ],
    login: [
      { text: '登入，指令會打開瀏覽器，用 ChatGPT 帳號登入。', command: 'codex login' },
      { text: '確認登入狀態。', command: 'codex login status' },
    ],
    links: [
      { label: 'Codex CLI 安裝說明', url: 'https://learn.chatgpt.com/docs/codex/cli' },
      { label: 'Codex 指令列表', url: 'https://learn.chatgpt.com/docs/developer-commands?surface=cli' },
    ],
  },
};
