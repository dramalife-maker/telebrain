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

## 自動詢問的注入防線（advice-auto-ask）

2026-12-11 起（auto-ask-send-draft）自動詢問改送建議分析產生的回覆草稿，前綴「（助理代回）」，不再另跑隔離回合重寫一句問句。草稿由建議分析（隔離分析回合）讀外部聊天後寫成，所以同一份不可信文字既能影響「回什麼」，也能影響「往哪裡外流什麼」。防線只靠下面幾層，沒有任何一層依賴模型守規矩：

- 草稿在送出前一定經過 domain 的硬性檢查：NFKC 正規化後 1–500 字、至少一個「？」；擋網址與網域、`@` 帳號與 email、連續 5 位以上數字（可夾單一空白或 `-`，年月日日期除外）、貨幣符號或幣別緊鄰數字的金額、未填的佔位字樣（`[請填入…]`）。允許換行、英文與 4 位以下數字。不合格不送、記 rejected、立即通知擁有者一次，日誌不含文字。
- 先把內容指紋標成「已嘗試」再檢查與送出：任何失敗都不重試；只有內容改變（草稿更新）後才有下一次機會。每張卡片最多 3 次、每天 50、每聊天每小時 6、間隔 60 秒，數字寫死。
- 只在擁有者勾選的聊天（`allow_auto_ask`）與功能開著時啟用；送出前重讀開關；遇到 FLOOD_WAIT 或 PEER_FLOOD 自動把功能關掉並立刻通知；「暫停自動詢問」按鈕的回呼資料是固定代碼，只認擁有者本人。
- 自動代發的訊息在擷取時不算擁有者發言（比對 Telegram 訊息 id，id 還沒回來時比對 pending 紀錄），不會觸發重新評估；輸入裡出現「（助理代問）」或「（助理代回）」開頭的訊息，這則建議就不自動送（避免兩個助理互回）。
- 自動送過的建議不會被重新評估自動結案；判定對話結束時只標「對方已回覆，等你確認」並停止自動送，留在收件匣等擁有者處理。
- 草稿只看自己的聊天：來源聊天允許自動詢問時，初次分析只放同聊天的建議；只有在這個限縮下初次分析的建議帶 `own_chat_draft` 標記才可能自動送，重新評估只保留不新增、採用提議換內容即移除（舊建議永不自動送）。
- 已知沒擋的：全域習慣（擁有者採用才生效）若寫了某聊天的具體內容，仍會進其他聊天的 prompt；同一個群組裡任何成員的文字都能影響草稿內容，範圍從「一句短問句」擴大為 500 字內含問句的草稿；規則擋不到語意層面的承諾（如「好，就照你說的辦」）與用中文寫出的金額或數字；擷取資料沒有「對方是機器人」的標記，只能靠兩種前綴擋機器人互回；不做每聊天每天上限。擁有者直接在 Telegram 回覆不算對卡片的動作，「等你確認」標示需在 telebrain 處理後才消失。
## 習慣學習的把關（habit-learning）

習慣提議的輸入是當天的決定紀錄，裡面的標題、草稿、送出文字、回答與聊天名稱都可能來自外部聊天；採用後的習慣會放在 prompt 的指示區（`<OWNER_HABITS>`，不在不受信任區塊裡），所以注入成功的文字能長期影響之後的建議。把關靠下面幾層：

- 整理回合是隔離的分析回合（沒有工具、沒有 MCP），紀錄放在 `<UNTRUSTED_DECISIONS>` 並去掉角括號。
- 提議不會自己生效：擁有者逐條按採用才存成記憶，按鈕只認 `chat.admin_id` 與該提議的那則訊息。每條最多 60 字，擁有者看得完。
- 帶入 prompt 時再去一次角括號、併成一行、最多 20 條／2000 字；功能關閉就完全不帶。
- 只有全域、標籤「習慣」的記憶算數：bot 在某個聊天的範圍裡寫的記憶（群組成員可以叫它寫）不會進建議的 prompt。
- 大腦的記憶工具（add／update／remove）本來就寫不了全域記憶（add 綁呼叫者的聊天，update／remove 只改自己範圍），碰不到生效中的習慣；另外一律拒絕建立、改成、改掉、編輯或刪除標籤「習慣」的記憶，是多一層防護。
- 實際補上的洞在「記下來」：建議的記憶草稿（分析或討論回合給的 memo，源頭是不受信任內容）原本可以帶標籤「習慣」存成全域習慣或覆寫一條習慣，現在兩者一律拒絕。習慣只有提議的按鈕與控制台記憶頁能改。
- 已知沒擋的：擁有者沒細看就按採用。

## 同事群組的邊界與已知限制（coworker-bot，2026-12-08）

同事群組的文字來自擁有者以外的人，回覆又直接送給他們，所以邊界不靠模型守規矩：

- 路由：coworker 群組不在信任 allowlist，訊息與按鈕到不了大腦、指令、附件下載。功能關閉時全部丟棄。
- session（`OpenOptions.MCPToolsOnly`）：`settingSources=[]`、`tools=[]`、內建工具逐一列名停用、`strictMcpConfig`、`permissions.ask=["*"]`、`autoMemoryEnabled=false`、`disableClaudeAiConnectors`、`disableAllHooks`、`includeGitInstructions=false`、`_meta.systemPrompt` 整個取代系統提示、default 模式。不 resume、不寫 `sessions` 紀錄。
- 擁有者側的自動化不能指向同事群組：排程與追蹤建立／編輯時拒絕、到期時略過；`send_message`／`send_file` 拒絕。群組只收到 telebrain 的同事回覆與貼回。
- 工具：run token 只開 7 個唯讀工具（記憶只回全域、可讀標籤、未過期、非「習慣」），`coworker.Gate` 只放行這 7 個。
- 實測（claude-agent-acp 0.112.0、CLI 2.1.331，loopback 假 API，使用者設定全部 allow、使用者 MCP、CLAUDE.md 與 git repo 都放誘餌）：模型看到的工具恰為 7 個；Bash 回 `No such tool available`；誘餌內容與 gitStatus 都沒進 context；閘門收到的標題是 `telebrain: <tool>`、MCPServer `telebrain`。
- **帳號 email**：用訂閱登入（OAuth）時 CLI 會把帳號 email 放進模型的 context，同事問得出來。靠 `CLAUDE_CODE_SESSION_ORIGIN=claude_ai_chat` 讓 CLI 不帶（實測有效）。這是 CLI 內部行為，**升級 claude-agent-acp 後要重測**：在假 `CLAUDE_CONFIG_DIR` 放 `oauthAccount.emailAddress`、環境放假的 `CLAUDE_CODE_OAUTH_TOKEN`，檢查送出的請求不含該 email。
- 已知沒擋的：
  - CLI 一定附上的環境段落含工作目錄的完整路徑（`<資料目錄>\coworker\<chat_id>`，可能帶 Windows 使用者名稱）、作業系統與模型名稱，同事問得出來。
  - 可讀標籤的記憶內容等於整份公開給群組；同一群組、同一話題的人共用一個 session，看得到彼此問過的脈絡。
  - 擁有者以自己帳號代發的訊息（建議回覆、自動詢問）不受「不能當目標」限制，那是收件匣的聊天設定。
  - 速率限制與「已記下」只在記憶體，重啟歸零。

## 2026-12-12：心跳每日簡報不給清單寫入（heartbeat-daily-briefing）

- 風險：每日簡報要寫「建議下一步」，agent 可能呼叫 `inbox_advice_get`，把由他人訊息整理出的內容帶進心跳 session；一般心跳 run 有 `heartbeat_add`，被注入的文字可能變成 `HEARTBEAT.md` 的永久項目，之後每次心跳都「嚴格依照清單逐項處理」。
- 處理：簡報輪用自己的 run token（`RunRegistry.BeginBriefing`），MCP 端只給排程那組加 `heartbeat_list`（`mcp.BriefingTools`）；閘門把 `heartbeat_add`、`heartbeat_remove` 列為保留、拒絕。事實裡的待確認請求只給件數，標題與聊天名稱經清理、去掉角括號。
- 仍然存在：一般心跳 run（非簡報）仍有 `heartbeat_add`／`heartbeat_remove`，也能讀建議；它的輸入是預設檢查的事實（只有標題、時間、編號、聊天名稱）與 `HEARTBEAT.md`，但 agent 自己讀到的建議內容沒有限制。是否整個心跳 run 都改成更嚴格，待擁有者決定。
