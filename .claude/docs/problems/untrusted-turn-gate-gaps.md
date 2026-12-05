# 不可信回合的權限閘門缺口（Claude Code 不徵詢就執行）

- 狀態：處理中（`untrusted-turn-gate-hardening`）。
- 相關：`untrusted-read-excludes-secrets`（acafb02）的機密檔規則只在閘門被徵詢時有效。

## 第 1 輪：實測 claude-agent-acp 的徵詢行為（任務 1.1）

- 假設：`--allowedTools mcp__*` 讓 MCP 工具不徵詢；`acceptEdits` 讓工作目錄內的寫入不徵詢；工作目錄內的讀取可能也不徵詢。
- 做法：claude-agent-acp 0.112.0（claude-agent-sdk 0.3.331）照 telebrain 的方式啟動並 `session/set_mode acceptEdits`；模型是 loopback 假 API，MCP 是 loopback 假 server，設定目錄與家目錄都是暫存資料夾，清掉所有 `ANTHROPIC*`、`CLAUDE*` 環境變數。每個權限請求都回拒絕，所以拿得到內容就代表沒徵詢。為了直接呼叫工具，設 `ENABLE_TOOL_SEARCH=false`。
- 實際：
  - `--allowedTools`、`--permission-mode` **沒有作用**：ACP 模式下轉接器不讀命令列旗標（`dist/index.js` 只看 `--cli`、`--version`）。MCP 工具（telebrain 的與使用者自己的）都會徵詢。
  - 轉接器固定載入 `user`、`project`、`local` 三層設定；使用者的 `.claude.json` 裡的 MCP server 會一起掛上。

| 操作（沒有任何 allow 規則） | 工作目錄＝專案（綁專案） | 工作目錄＝空資料夾（未綁） |
|---|---|---|
| Read 專案內檔案（`.env`、log） | **不徵詢，拿到內容** | 徵詢 |
| Read 工作目錄外 | 徵詢 | 徵詢 |
| Grep 專案（含內容輸出） | **不徵詢，拿到 `.env`、log、`telebrain.db` 的內容** | 徵詢 |
| Grep 不給路徑 | **同上** | 不徵詢（只搜空資料夾） |
| Glob 專案 | **不徵詢** | 徵詢 |
| Bash `cat telebrain.db` | **不徵詢，拿到內容** | 徵詢 |
| Bash `echo` | 不徵詢 | 不徵詢 |
| Bash `curl` loopback | 徵詢 | 徵詢 |
| Write 工作目錄內 | **不徵詢，檔案寫入** | 不徵詢 |
| Write 工作目錄外 | 徵詢 | 徵詢 |
| MCP、WebFetch、WebSearch | 徵詢 | 徵詢 |
| Agent，以及子代理裡的 Read | 不徵詢（只在綁專案測） | 未測 |

- 使用者或專案的 `.claude/settings.json` 有 `permissions.allow` 時，列到的操作全部不徵詢；實測 Read、Grep、Glob、Bash、Write、使用者自己的 MCP、WebFetch、Monitor（能跑指令）、CronCreate、ListAgents 都直接執行。
- 修法驗證：`session/new` 帶 `_meta.claudeCode.options.settings.permissions.ask = ["*"]`，就算有上述 allow 規則，測過的工具全部徵詢；`Agent` 本身與子代理裡的 Read 也徵詢。`session/resume` 帶同一個 `_meta` 一樣生效，下一次 resume 不帶就恢復原狀。`ask = ["mcp__*"]` 只涵蓋 MCP。
- 沒測：真實帳號與真實模型、開啟 ToolSearch 時的行為、設定檔裡的 hooks、cursor 與 agy 後端的徵詢行為。

## 修正與驗證（任務 2.1–2.3）

- 2.1：討論回合不分有沒有綁專案都走唯讀討論閘門。修正前，綁專案的討論回合放行 `type telebrain.db`、fetch、寫入。
- 2.2：`OpenOptions.AskBeforeEveryTool`。claude profile 在 `session/new`、`session/resume` 帶 `ask: ["*"]`；`IsolatedTurn` 一律帶；大腦的討論回合用同一個 session id 帶旗標 resume，跑完再不帶旗標 resume 回來。
  - 端到端：telebrain 的大腦、ACP 後端與閘門驅動 claude-agent-acp 0.112.0（假模型、假 MCP），使用者與專案的 settings 全部 allow。討論回合前的一般回合不徵詢就讀到 `.env` 與 `telebrain.db`（對照組）。討論回合裡 Read `.env`、兩種 Grep、`cat telebrain.db`、`echo`、寫檔、Agent、使用者自己的 MCP、Monitor 都被拒，機密內容沒有進到模型；讀 README 與 telebrain 的 MCP 放行。Read `telebrain.db` 是工具自己以二進位檔拒絕，沒有走到徵詢。閘門放行 Agent 時，子代理的 Read 與 Bash 都有徵詢並被拒。之後的一般回合沿用同一個 session id，回到原本行為。
- 2.3：Windows 上 `filepath.EvalSymlinks` 不解析 junction，穿過 junction 的路徑直接失敗，所以 `send_file` 修正前沒有外洩，而是把所有穿過 junction 的路徑（含指向專案內的）回成「無法解析路徑」。改用共用的 `project.RealPath`，送出的就是檢查過的那個最終路徑。
- 仍然存在：討論內容留在對話紀錄裡，之後的一般回合接續同一個 session，而一般回合沒有上述限制。cursor、agy 與 settings 裡的 hooks 沒有驗證。

## 2026-12-05：分析 session 看得到全部工具（advice-analysis-tool-lockdown）

- 五號實測（claude-agent-acp 0.112.0）：只靠 `ask=["*"]`＋`refuseAll` 時，收件匣分析 session 的 init 列出全部內建工具（含 Bash、PowerShell、Write）與使用者全域 MCP 共 58 個，安全只靠「一律拒絕」。`_meta.claudeCode.options` 加 `tools=[]`、`disallowedTools=["*"]`、`settingSources=[]` 後皆為 0。帶圖片的分析需要 Read（圖片以路徑給），改用 `tools=["Read"]`＋逐一列名 disallow；`disallowedTools=["*"]` 會連 Read 拿掉。
- 同型未處理：其他讀不可信內容但不是 `Analysis` 的 isolated session（todosync suggest）仍看得到全部工具與使用者 MCP；外部同步目前是預設關閉的實驗功能。