# telebrain

用聊天軟體當前端的個人 agent gateway。

在 Telegram 上跟它說話，它幫你記待辦、排時間，需要動到程式碼時直接請它在可存取的
專案裡做。每個 `(chat, topic)` 各有一條 session；回覆靠 agent 呼叫
`send_message`（可指定 plain/richMessage/html；markdown 為 richMessage 別名）。時間到了它也會自己動。

一個人用的東西，不是多租戶服務。用 Go 寫，編出一支單一執行檔，丟到機器上
就能跑，不用另外裝 runtime 或 SQLite。

## 它長什麼樣

```
              ┌──────────┐
  Telegram ───┤ sessions ├─── MCP ──┐
  (per chat/  └──────────┘          │   todo / schedule / project / send_message
   thread)                          │
                              ┌─────▼─────┐
   訊息與指令 ─────────────►   Brain    │  ← slash 或排程觸發
                              └─────┬─────┘
                                    │
                              ┌─────▼─────┐
                              │  Backend  ├─── ACP ──► agent CLI（在 agent 的家裡幹活）
                              └───────────┘

   排程器 ──► static：直接送 prompt 到 chat
           └► agent：開全新 session 執行，結果／失敗直接通知（不建 run）
```

**一般對話**對應 `(chat_id, thread_id=None)` 的一條常駐 session；每個**話題**對應
`(chat_id, topic_id)` 各一條。各自吃你現有的訂閱。session 的 id 記在資料庫，重啟後下則訊息會接回同一條 session，接不回來才開新的。

一般對話與話題的 session 都在該 agent 的家資料夾執行，掛同一套 telebrain MCP；回覆必須呼叫
`send_message`，由它決定送出的內容與格式。

**排程觸發不建 run**：結果或失敗都直接送到該排程綁定的聊天／topic，不落執行歷史、
也不接續上次的 agent session。

MCP server 是跟主程式同一個執行檔裡的背景 task，不是獨立子行程；啟動時會自己
等它開始接受連線。

## 需要準備什麼

| | |
|---|---|
| Go | 1.27.1 以上（見 `go.mod`；`go version` 確認），只有從原始碼編譯時需要；不需要 CGO |
| Node.js | 用來裝 agent CLI |
| Claude Code | 已登入，訂閱還有額度 |
| Telegram | 一個 bot；`group_id` 可以是開 Topics 的群，或已開私聊 topics mode 的 bot 私聊 |

```bash
npm i -g @agentclientprotocol/claude-agent-acp
```

## 編譯

```bash
git clone <this repo>
cd telebrain
make build            # 產生 ./telebrain（Windows 是 telebrain.exe）
make build-desktop    # 只用於 Windows：產生 telebrain-desktop.exe（沒有 console 視窗的系統匣版，點兩下就進系統匣）
```

編出來是單一執行檔：SQLite 用純 Go 驅動，不依賴系統裝的 SQLite，也不需要 CGO；控制台前端已內嵌。
版本字串取最近的 git tag 加 commit（見 `Makefile`），所以 clone 時要帶 tag。

Windows 執行檔的圖示（`assets/icon.ico`）與版本資訊（產品名稱 telebrain、檔案版本＝建置版號）由 `make winres` 產生，
`make build` 與 `make build-desktop` 會先跑它：用 `go run` 執行固定版本的 go-winres，不用另外安裝（第一次要下載模組），
輸出根目錄的 `rsrc_windows_<arch>.syso`（不進版控），`go build` 會把它連進 Windows 執行檔，其他平台忽略。
設定在 `winres/winres.json`。沒有 `.git` 的原始碼副本照樣帶圖示，版號用 `make build-desktop VERSION=<版號> GIT_COMMIT=<commit>`
帶入，沒帶時檔案版本是 0.0.0。直接 `go build` 不會產生資源，只會連進先前留下的 `.syso`。

圖示的原稿是 `assets/icon.svg`（大圖）與 `assets/icon-small.svg`（24 px 以下用的簡化版）。改了原稿之後執行 `make icon`
重新產生 `assets/icon.ico`（16、20、24、32、40、48、64、128、256 px）與紀錄檔 `assets/icon-build.json`，兩個檔案都要提交；
產生步驟用 Playwright 的 Chromium 把 SVG 畫成 PNG（需求同下方的 `test-views`，`PLAYWRIGHT_MODULE` 可指定套件路徑）。
`go test ./assets` 會在 SVG 與 `icon.ico` 不一致時失敗。

依賴以 Go workspace 管理（`go.work` 內含根模組與 `pkg/`），一般的 `go build`、`go test` 直接可用。

### 開發期間快速啟動

```bash
go run . telebrain.db
```

位置參數是 SQLite 資料庫路徑（省略時前景模式用 cwd 相對的 `telebrain.db`）；設定本身存在這顆
資料庫裡，見下方「設定」一節。前景模式的日誌輸出到 stdout，`Ctrl+C` 收工。

Windows 的系統匣版（`make build-desktop` 產生的 `telebrain-desktop.exe`）點兩下、或不帶任何旗標啟動，就是系統匣常駐模式
（GUI、脫離 console）。沒帶資料庫路徑時用**執行檔同目錄的 `telebrain.db`**，日誌寫在資料庫旁的 `logs/`；
執行檔所在資料夾不能寫入時會跳出錯誤視窗說明資料夾與原因，然後結束，不會改用其他位置。要用別的資料庫，
照舊帶位置參數（`telebrain-desktop.exe D:\data\tb.db`），位置參數永遠優先。主控台版 `telebrain.exe`
（`make build`）不帶旗標仍是前景模式；兩個版本都接受 `--tray`：

```bash
go run . --tray telebrain.db
```

（`go run` 的執行檔在暫存目錄，所以開發時要用位置參數指定資料庫。）

`--console` 旗標保留給相容用途。
### 桌面視窗與瀏覽器

同一支 telebrain 同時提供桌面視窗與本機網頁，兩者共用設定、資料庫與 API，
不需要另外啟動網頁服務。Windows 系統匣右鍵選單提供：

- **開啟視窗**：以最大化開啟原生應用程式視窗；左鍵點系統匣圖示也一樣。視窗停在上次的頁面、不重新載入。系統匣版啟動完成後（含登入時自動啟動）視窗會自動打開。
- **在瀏覽器開啟**：用預設瀏覽器開啟目前服務的實際網址，首次設定模式也適用。
- **登入時自動啟動**、**結束**。

服務正常運行、使用預設 MCP port 時，可直接在瀏覽器輸入
`http://127.0.0.1:8765/`；設定頁為 `/settings`。變更 port 後需使用新 port
（首次設定時 8765 被占用會自動改用其他 port，完成畫面會顯示實際網址）。
首次設定或設定無效時會使用臨時 port，請從系統匣開啟，或查看日誌記錄的網址。
網頁僅供同一台電腦使用，listener 固定綁定 `127.0.0.1`。

關閉桌面視窗只會隱藏視窗，關閉瀏覽器分頁也不會停止服務；要停止 telebrain，
請使用系統匣的「結束」，前景模式則按 Ctrl+C。

設定頁會標示未儲存與待套用狀態。「儲存」只寫入設定；「套用並重啟」會先儲存
尚未儲存的編輯，再重建服務。套用後可按「重新連線查看狀態」確認結果。
同時開啟多個介面時，更新前請先重新載入；相同來源的分頁會收到其他分頁儲存的提醒，
不同來源或不支援 BroadcastChannel 的環境仍需自行重新整理。

介面回歸測試使用隔離的模擬 API，不會連線 Telegram 或寫入實際設定：

```bash
npm ci
npx playwright install chromium
npm run test-views
npm run test-mini
```

Playwright 的版本固定在 `package.json` 與 `package-lock.json`；`PLAYWRIGHT_MODULE` 可改用其他位置的套件，
`CHROMIUM_EXECUTABLE` 可指定 Chromium 執行檔，`UI_REVIEW_DIR` 可指定截圖目錄。
測試一律以台灣時區（Asia/Taipei）與 zh-TW 語系執行，不受本機時區影響；Node 需 20 以上，Node 端沒套用時區時腳本直接失敗。
一個測試失敗不會停下其他測試，跑完會列出全部失敗；`UI_TEST_FILTER` 只跑名稱含該字串的測試，
`UI_TEST_LIST=1` 只列出測試名稱與所在行，`UI_TEST_FAIL_FAST=1` 在第一個失敗後停止。

Windows 的 PowerShell 照樣跑上面四行（測試不啟動 telebrain，不需要 make 或 bash）。環境變數用 `$env:` 設，只在目前視窗有效：

```powershell
$env:UI_TEST_FILTER = "studios"; npm run test-views
Remove-Item Env:UI_TEST_FILTER
$env:UI_TEST_LIST = "1"; npm run test-mini; Remove-Item Env:UI_TEST_LIST
```

同一台機器只跑一個 telebrain（不要同時開前景模式與系統匣模式，或兩個都指向同一顆資料庫）。
## Telegram 這邊要做的事

**1. 開一個 bot**

跟 [@BotFather](https://t.me/BotFather) 說 `/newbot`，拿到 token。

**2. 開一個群組並啟用 Topics，或啟用私聊 topics mode**

- **Forum 群**：建立群組 → 升級成 supergroup → 群組設定裡把 **Topics** 打開。
- **私聊當家並要用話題**：在 BotFather Mini App 為 bot 開啟 private forum topic mode（`getMe.has_topics_enabled` 為 true）。可用 `scripts/spike_private_chat_topics.ps1` 驗證 createForumTopic／送訊。

  打開之後，telebrain 啟動時會在私聊裡建五個主題（跟協調者聊天、群組摘要、工作室回報、待辦與提醒、收件匣），訊息照種類分開送；
  在任何一個打字都是同一段對話。要關掉，在 BotFather 把這個模式關回去再重啟，訊息就都回到主聊天。

若私聊未開 topics mode，開機仍可過（warn），只是私聊裡沒有話題，所有訊息都在主聊天。

**3. 把 bot 加進去，給它管理員權限**（forum `group_id` 時）

必須勾到 **Manage Topics（管理話題）**，否則無法建立與關閉話題。

⚠️ 如果你是在啟用 Topics **之前**就把 bot 設成管理員的，這個開關預設是關的，
要回去補勾。telebrain 啟動時會檢查 forum `group_id`；私聊則看 `has_topics_enabled`。

**4. 查出 group_id**

在群組裡隨便說一句話，然後：

```bash
curl https://api.telegram.org/bot<你的TOKEN>/getUpdates
```

在回應裡找 `"chat":{"id":-1001234567890,...}`。supergroup 的 id 是負數、`-100` 開頭。
同一段回應裡的 `"from":{"id":123456789,...}` 就是你的 user id，`chat.allowed` 底下
該 chat 的 `user_ids` 要填它。

## 設定

執行期設定存在跟資料庫同一顆 SQLite 檔（`telebrain.db`）裡，不是檔案。第一次
啟動、或現有設定讀不到時，會進入[設定精靈](#第一次使用設定精靈)；之後可在設定頁
改所有欄位、按「套用並重啟」在同一個 process 內生效，不必手動重開程序。

以下是各欄位的意思（用 YAML 的形狀表示，設定頁上的欄位是同一組）：

```yaml
chat:
  token: "<BotFather 給的 token>"
  # 允許互動的 chat：key 為 chat_id，含白名單 user_ids、require_mention、可選 thread_ids。
  allowed:
    -1001234567890:
      user_ids: [123456789]
      require_mention: false
  group_id: -1001234567890   # 家用 chat（forum 群或已開 topics mode 的私聊）；必須也在 allowed
  # home_thread_id: 42       # 可選；group_id 的主場 topic（hello／大腦主對話）。省略 = General；勿寫 1
  admin_id: 123456789        # 唯一能下 slash 指令的 user id；須出現在某個 allowed 的 user_ids

mcp:
  host: 127.0.0.1
  port: 8765
  token: "<自己產一組隨機字串>"

brain:
  agent: claude-code
  model: haiku           # 大腦只做判斷跟派工，用便宜的檔位就好
  session_reset_after_hours: 6

scheduler:
  poll_interval_seconds: 30
  max_lateness_minutes: 30

providers:               # AI Provider：一種工具怎麼啟動（新安裝已有四種 kind 各一筆）
  - id: 1
    kind: claude-code    # claude-code｜cursor｜agy｜codex
    name: Claude Code    # 名稱不可重複
    command: ""          # 空白＝該 kind 的預設指令
    args: null           # null＝該 kind 的預設參數；[] ＝不帶任何參數
    env: {}              # 附加給 agent 行程的環境變數；值是機密

agents:                  # Agent：名稱加上它用哪個 Provider
  claude-code:
    provider_id: 1
    good_at: "重構、跨檔案修改、寫測試、解釋既有程式碼"
    enabled: true
```

指令、參數和環境變數屬於 AI Provider，在設定頁 **AI Provider** 區各分頁編輯，改完要
儲存並重啟。同一個工具要分帳號時，用環境變數指到不同的設定資料夾（例如
`CLAUDE_CONFIG_DIR`、`CODEX_HOME`）。環境變數的值讀回來只顯示遮罩，也不寫進 log。

可選項（`thread_ids`、`home_thread_id` 等）都在設定頁上。
`home_thread_id` 僅在 `group_id` 那個 chat 沒有可用的 None／General 主場時才需要設；
改設定不會遷移舊的 `(group_id, None)` session 列。
私聊的話題需 BotFather 開啟 private forum topic mode；人工驗證見 `scripts/spike_private_chat_topics.ps1`。啟動時會對 `group_id` 預檢：forum 群組必須讓 bot 是管理員並有「管理話題」權限（否則啟動中止），非 forum 群組或沒開 topics mode 的私聊只記錄警告、照常啟動。

`mcp.token` 隨便產一組隨機字串即可，例如：

```bash
openssl rand -base64 32
```

⚠️ 對 Claude Code brain：`brain.effort` 只有支援 extended thinking 的 model 吃得下。
搭 `haiku` 會讓 agent 回 Internal error 而啟動失敗——要用 effort 就把 `model`
換成 `sonnet` 以上。

### 加 Cursor CLI 當 worker

前置：本機裝好 [Cursor CLI](https://docs.cursor.com/cli) 並跑過一次 `agent login`。
到設定的 **AI Provider** 區選 Cursor 分頁，按「用這個 Provider 建立 Agent」，填好擅長
什麼後儲存。Cursor 的預設指令是 `agent`、參數是 `acp`。Windows 上 `agent` 會自動補
`.cmd`；本機是 `agent.exe` 就在該分頁的「指令」覆寫。

指令是 `.cmd`／`.bat` 時（npm 安裝的 CLI 通常是）會經過 cmd.exe，所以 Provider 的「參數」和
模型、effort 只能用英數字與 `. _ : / \ - = [ ] , *`；含空白、引號、`&`、`%` 等字元，或參數含中文
時，telebrain 會拒絕啟動並說明是哪個參數。需要這類參數請改指向 `.exe`。

已知限制：

- Cursor 特有的 blocking 詢問（`cursor/ask_question`、`cursor/create_plan`）telebrain
  一律自動拒絕／跳過，不會轉發到 Telegram 讓你回答。
- 大腦用 Cursor 時，建議討論與 AI 建議外部同步設定不能用：這些功能會讀到別人寫的內容，
  只交給能讓每個工具都先經過權限閘門的 agent（目前只有 Claude Code）。收件匣的分類與主動建議
  分析可以在設定 › 收件匣規則 › 摘要與保留的「分析用的 Agent」另選 Claude Code 或 Codex
  （見下方「用 Codex 分析收件匣」）。

要把大腦也換成 Cursor：到設定的**大腦**區，在「預設 Agent」選剛建立的 Agent。大腦會
注入 telebrain MCP；前置同樣是本機已 `agent login`。

### 加 Antigravity (agy) CLI 當 worker

前置：本機裝好 `agy` CLI；安裝與登入步驟見設定的 **AI Provider** 區 Antigravity 分頁。
在該分頁按「用這個 Provider 建立 Agent」。預設指令是 `agy`、參數是 `acp`；要指定
絕對路徑就覆寫「指令」。大腦用 Antigravity 時的收件匣限制與上面的 Cursor 相同。

### 用 Codex 分析收件匣

收件匣分類與主動建議分析用的是「分析用的 Agent」（設定 › 收件匣規則 › 摘要與保留；沒選就跟大腦相同）。
這個 Agent 是 Codex 時可以做這些分析；建議討論與 AI 建議外部同步設定則不能用 Codex。
分析回合用 Codex 的唯讀沙盒、停用 shell 等內建工具、不掛任何 MCP server，也不使用你的
Codex `config.toml` 和 Provider 的自訂參數（模型與服務商設定在這些回合不生效；Provider 的
環境變數例如 `CODEX_HOME` 照常使用）。

**這些旗標擋不掉所有工具**（codex-cli 0.166.0 實測）：這些回合不能執行指令、不能改檔，但模型
仍可能探測電腦上任一檔案是否存在、某一行是否為它猜的內容；`CODEX_HOME/AGENTS.md` 和你的
技能清單（名稱與路徑）也會送給模型。別人傳來的訊息會進入這些回合，介意這個風險就改用
Claude Code。

設定寫錯會在啟動時就失敗，不會拖到半夜排程觸發才爆。

## 註冊專案

**agent 讀得到任何位置；改檔只能改自己的家資料夾和它可存取清單裡的可寫專案。**
對話裡 Bash 指令與 MCP 工具不受限，所以唯讀專案只擋得住改檔工具（排程另有規則，見「權限模型」）。這個改檔限制只對 Claude 生效；
codex、cursor、agy 的唯讀只是標示。

註冊成可寫的專案等於授予改檔權，所以這件事**只能由你自己做**，沒有對應的 MCP
工具，大腦叫不動。可以在控制台「情境」頁按「新增專案」（勾「可寫」時會再確認一次），
或用 Telegram 對話裡的 `/project` 指令：

```
/project list
/project add <名稱> <路徑> [--writable]
/project writable <名稱> on|off
/project remove <名稱>
```

`/` 開頭的訊息由 telebrain 自己解析，**不會進大腦**。你在 Telegram 打指令跟在終端機
打指令是同一個信任層級——模型偽造不出一則來自你的訊息，所以 `writable` 開放在這裡設定
不會多出任何攻擊面。

每個 agent 有自己的**家資料夾**（設定 → Agent），主對話、話題與建議討論都在它的家裡開
session。專案是 agent 的**可存取清單**：開新 session 時會告訴它可以用哪些專案、哪些可寫，
以及它的記憶檔 `<家>\.brain\MEMORY.md`。

`/close` 結束**目前所在的 topic**並刪除對應的 `sessions` 列與記憶體 slot。之後同一 topic
再有活動會開全新 session。必須在 topic 內下、無參數；General／home（`home_thread_id`）不可用。
Telegram：forum 超群用 `closeForumTopic`（關閉）；私聊用 `deleteForumTopic`（刪除 topic 與訊息——
Bot API 不支援對私聊 `closeForumTopic`）。

長期記憶（偏好、約束、約定）用 `/remember` 管理，與大腦 MCP `memory_*` 共用同一張表：

```
/remember add [--global] <文字>
/remember list
/remember update <id> <文字>
/remember remove <id>
```

預設寫入目前 chat/thread；`--global` 寫全域。`list`／`update`／`remove` 的可見範圍是
全域 + 目前 chat/thread。大腦可用 `memory_add`／`memory_list`／`memory_get`／`memory_search`／`memory_update`／`memory_remove`
（全域只能讀；寫、改、刪只限自己 thread 的列）。單筆最多 1200 字；每個 scope 最多 100 筆
（add 時檢查；update 不受筆數上限擋下）。

改完 `/project writable` 之後權限本身已即時生效；若當下 chat/thread 的對話還記著舊的
唯讀／拒絕脈絡，打 `/reset` 強制重載**目前 chat/thread 對應的 session**（含新
briefing），不必重啟程序。成功的 `/agent` 會先向舊 session 要延續摘要再重建（主對話與
topic 皆然）；摘要失敗仍切換。topic 的 TTL／`/reset` 不會走這套摘要。

### 或者叫大腦提議

在對話裡跟它說「把 D:/repo/api 加進來」，它會用 `project_propose` 送出一則待確認
訊息（寫進 DB），上面寫著完整路徑跟它給的理由。

**由大腦發起的提議一律只能是唯讀**——`project_propose` 的參數裡根本沒有 `writable`。
要放開權限得你自己打 `/project writable`，那條路不經過模型。

⚠️ 目前還沒有確認提議的介面：提議只寫進資料庫，不會變成專案。要註冊請用控制台「情境」頁
或 `/project add`。

## 啟動

```bash
./telebrain telebrain.db          # Windows：.\telebrain.exe telebrain.db
```

第一次跑（或設定還沒填、讀不到）會進入下面的設定精靈。設定已存在時直接照設定
跑，起來後主場會收到一則問候訊息，說明目前使用的大腦 agent。

### 第一次使用：設定精靈

精靈一次顯示一個步驟，上方是步驟列：

1. **選擇 AI Provider**：選一個擔任大腦（Claude Code、Cursor、Antigravity、
   Codex）。畫面會顯示有沒有安裝，並做一次只確認能啟動的握手；未安裝時附安裝與
   登入步驟。telebrain 不會代為安裝。選了未安裝的也能繼續，但裝好前大腦無法回覆。
2. **Bot token**：向 @BotFather 取得後貼上。
3. **找聊天**：用自己的帳號傳一則訊息給 bot，按「偵測」選主場；也可以手動填寫。
4. **啟動**：確認後按「儲存並啟動」。telebrain 先向 Telegram 確認 bot token 和主場聊天，
   有問題就留在這一步顯示原因；通過後顯示「啟動中…」，啟動完成才進下一步。MCP port
   被占用時，自動改用 8765–8865 之間第一個可用的 port。

精靈進行中，上方的分頁要到完成設定後才能使用。

中途關掉下次可以接著做：所選的 Provider、聊天與 ID 記在瀏覽器的 cookie（7 天），
**bot token 不會保存**，要重新貼上。

啟動後接著是**收件匣**步驟，可以按「跳過」（不改任何設定）：

1. 照畫面教學到 [my.telegram.org](https://my.telegram.org) 申請 API ID 與 API Hash。
2. 用自己的 Telegram 帳號登入（驗證碼；有開兩步驟驗證時再輸入密碼）。
3. 勾選要監聽的私訊與群組；一個都不勾就什麼都收不到。大腦支援時有「主動建議」開關。

儲存只改監聽名單和主動建議，不用重新啟動就生效。之後也能從設定的**收件匣規則**
按「用精靈設定」再打開；已登入時直接從勾選聊天開始。

接著的完成畫面顯示控制台實際網址和「下一步」清單：必做是到 Telegram 跟 bot
說一句話（大腦回覆後自動打勾；失敗時顯示原因與登入步驟），選做是連接收件匣、
註冊專案、開機自動啟動（在系統匣圖示按右鍵勾選「登入時自動啟動」）。清單會留在
總覽，直到全部完成或按「不再顯示」。

之後要看某個 AI Provider 裝好了沒、查登入方式、改它的指令／參數／環境變數、或用它
新增 agent，到設定的 **AI Provider** 區（模型清單也在這裡）；大腦則在**大腦**區從已
設定的 agent 選。
啟動時如果設定的 port 被別的程式占用，設定頁會指出是哪個 port，可以一鍵改用空的。

`Ctrl+C` 收工。前景模式的日誌輸出到 stdout；系統匣模式寫在資料庫旁的 `logs/telebrain.log.<日期>`（保留 7 天）。

## bot 不回話怎麼辦

它**收不到**你的訊息時是靜默的，所以先看日誌，會有一行說明是白名單擋下的。
把設定改成日誌裡那個 id 即可。

**什麼都沒印出來**的話，代表訊息根本沒送到 bot，通常是 Telegram 的 **Group Privacy**。
它預設開啟，開啟時 bot 在群組裡只收得到 `/` 開頭的、@ 提及它的、以及回覆它的訊息。

BotFather → `/mybots` → 選 bot → Bot Settings → Group Privacy → **Turn off**，
然後**把 bot 踢出群組再重新加回去**，不然不生效。

要快速確認是不是這個原因，直接發一則 `@你的botname 嗨`——如果這樣它就回了，就是它。

## 怎麼用

在群組主對話裡直接說話就好：

- 「明天早上提醒我交報告」→ 建一個 `kind=static` 的 once 排程
- 「幫我看一下 web 專案的 login 為什麼會 500」→ 助理在它可存取的專案裡查
- 「每天早上九點跑一次 web 的測試」→ 建一個 `kind=agent` 的 cron 排程
- 「現在立刻跑一次那個排程」→ 大腦呼叫 `schedule_execute`（多跑一次，**不**改
  `next_run`／status）

要分開進行的事情，在群組裡開一個 topic 就好；agent 透過 `send_message` 送出回覆（可選
plain/richMessage/html；markdown 為 richMessage 別名）。同一 topic 裡繼續說話會重用該 topic 的 session。

`send_message` 未指定 `format` 時，會依 Markdown 結構自動選擇：粗斜體、標題、連結、
圖片、列表、引用、程式碼、表格或刪除線走 `richMessage`，一般文字走 `plain`。
明確指定 `plain` 時保留原始標記；明確指定其他格式也維持原意。每次呼叫獨立判斷，
不沿用前次格式。未取得 MCP relay 回覆而使用 Agent 文字輸出時，也套用這項偵測。
偵測僅決定傳送格式，不轉換 Markdown 方言；Telegram 的支援範圍及傳送失敗處理維持原樣。

telebrain 重啟後，下則訊息會接回該聊天或話題原本的 session；接不回來（例如 agent 那邊的紀錄已不在）才開新的。

agent 還在回覆時傳的訊息，會等這一輪結束才處理。

### 心跳

定時看看有沒有需要提醒你的事，有事才傳訊息，沒事就靜默。每次心跳開一個獨立的短命 session（用大腦的 agent），跑完就關，不佔用也不影響你的主對話；它送出過什麼，會在你下一則訊息時一併告訴大腦，所以可以直接回覆裡面的編號。

在控制台「自動化」›「心跳」設定：啟用、間隔（分鐘，預設 30）、活動時段（`HH:MM-HH:MM`，含起點不含終點，可跨夜，台灣時間，空白＝全天）。一天最多送 20 則。

活動時段也是系統提醒的時段，心跳關著也一樣：收件匣建議、摘要確認清單、自動詢問通知、習慣提議在時段外先留著，時段一開再送。你自己設的排程和 followup 不受影響。心跳也不會重提其他提醒 4 小時內剛講過的事。

- **系統檢查**：快到期與逾期的待辦、收件匣超過 4 小時沒處理的建議、卡住超過 3 天的進行中待辦（最後一項預設關）。系統先自己判斷，有發現才叫 agent 寫成一則提醒。
- **每日簡報**（預設開）：每天 08:00 後的第一次心跳，系統整理逾期與 7 天內到期的待辦、進行中的事、還沒處理的收件匣建議與待確認請求、追蹤中的 followup 和今天的排程，agent 從中挑最多 3 件今天最需要你處理的事，每件附編號（例如 `T-42`、`A-7`）與建議的下一步，最後列今天的排程。一天只送一次。
- **自訂清單**（選用）：`HEARTBEAT.md`（在 `<資料目錄>/.brain/`，也可以在同一個設定區塊編輯）用 Markdown 清單寫要檢查的事，例如：

  ```markdown
  # Heartbeat
  - 檢查部署狀態，失敗才通知
  ```

  agent 沒事時只回 `HEARTBEAT_OK`（附帶不超過 300 字的說明也算沒事）就不會發訊息。清單是空的、系統檢查也沒有發現時，該輪不呼叫 agent。

也可以直接在聊天裡管理清單：大腦有 `heartbeat_list`／`heartbeat_add`／`heartbeat_remove` 三個專用 MCP 工具，只增刪 `- ` 清單項目、其餘行保留。例如說「幫我盯著部署有沒有失敗」會加一項，「不用盯了」會移除。

### Inbox 確認待辦

收件匣項目按「加入待辦」時，一律寫入內建待辦（mytodo）；要同步到外部工具，請用「外部同步」的待辦同步連結器。

### Inbox 主動建議

在設定 › 收件匣規則 › 摘要與保留勾選「啟用主動建議」（預設關閉），勾選後立即生效，不用按儲存，也不用重啟。

- **獨立背景流程**：每 10 分鐘檢查一次，不改動既有 Digest 摘要排程、視窗推進或待辦狀態。
- **有界分析**：每輪最多選取 3 批（依聊天／話題分組），每批最多 20 則最近 24 小時內未指派的 inbound 文字訊息，附帶最多 20 則同話題周邊上下文（包含 outbound 回覆），整體輸入不超過 16000 字元。來源只記錄實際放入分析的訊息，其餘留待下輪。
- **純文字分析**：由「分析用的 Agent」執行（沒選就跟大腦相同），支援 Claude Code 與 Codex。Claude Code 透過 ACP session 設定停用內建工具及 user／project／local 設定來源，不掛 MCP；Codex 見上方「用 Codex 分析收件匣」。不支援的 agent profile 會拒用並記錄錯誤。這不等同 OS 沙盒；日常確認（如 ok、收到）判定為 skip 不推播。
- **主場送達**：有明確需要釐清或決策的事項時，自動格式化包含摘要、下一步、問題與草稿的建議訊息，推送到主場；在活動時段外會等時段開始再送。
- **來源名稱**：顯示「聊天室 › 話題」，無話題時只顯示聊天室。優先沿用擷取名稱並隨批次保存；缺話題名稱時沿用收訊連線查詢，最多等待 5 秒並快取成功結果。查不到時顯示該項 ID 與「名稱暫時無法取得」，仍照常送達。
- **語言與資訊界線**：prompt 要求摘要、事實、待釐清問題及下一步使用繁體中文；回覆草稿配合原對話語言，保留專有名詞。分析器無法開啟連結，僅依已擷取文字分析。既有已完成建議不會重新分析或改寫。
- **直接回覆接續**：在主場直接回覆該則建議訊息，大腦會自動恢復原始對話快照與分析結果，接續在同一 session 中深入討論；來源訊息不會直接觸發任何外部寫入。
- **重試與失效**：分析與送達各自最多嘗試 3 次（間隔 10 分鐘，大腦 busy 時不扣次數）。分析與送達前先保存嘗試次數，預約失敗不呼叫模型或送訊息；結果保存失敗仍消耗次數，避免反覆分析與推播。未送達超過 24 小時、主場目的地變更或來源移出白名單自動失效；終止記錄保留 30 天後清除。
- **已知限制與風險**：若訊息送達 Telegram 與記錄 delivered_message_id 之間發生崩潰，可能會有重複推播建議的風險。

### 讓其他 AI 讀你分享的記憶與待辦

Claude、Muse 這類 AI 可以透過一個獨立的入口讀你分享的記憶、看你的待辦、幫你新增待辦，換哪個 AI 都不用重新教一次。預設關閉。

1. 控制台「設定」›「外部 AI 連線」照三步清單做：安裝並登入 [Tailscale](https://tailscale.com/download)；在命令提示字元執行 `tailscale funnel --bg 8768`（頁面上有複製鈕）；把它顯示的網址貼回頁面按「完成設定」。telebrain 會記下網址主機（進階設定的「網址主機」，即 `mcp_gateway.allowed_hosts`）、打開入口並重啟。
2. 按「連接一個 AI」：選 AI、勾它可以看到什麼，再把連線網址與鑰匙貼到那個 AI。claude.ai 是「設定」→「Connectors」→新增自訂連線，登入方式選 API key。鑰匙只顯示一次，忘了就換一把。

注意：

- 只公開入口的 port（預設 8768）。控制台的 port（預設 8765）不可以公開。
- AI 看得到的只有：你的全域記憶（任何標籤；不含過期的），以及待辦清單。從收件匣轉來的待辦也在清單裡，內文（含原始訊息）會一起給，但會標明那段是別人寫的內容。收件匣本身、訊息、聊天記憶和「習慣」看不到。
- 它新增的待辦，助理讀到時會標上來源，不照裡面的文字行動。
- 電腦關機或睡眠時連不到。
- 要收回：在頁面暫停或移除某個 AI（立即生效）、關掉入口開關，或執行 `tailscale funnel reset`。

緊急暫停：不在電腦前時，管理員在 Telegram 傳 `/lockdown`，所有使用中的外部 AI 立刻暫停（鑰匙下一個請求起失效，不用重啟）。Telegram 只能關不能開；回到電腦後在「外部 AI 連線」頁按「恢復剛才暫停的 AI」。這個指令不列在 `/help`。

## 權限模型

授權看兩件事：專案的 `writable` 旗標，以及各 agent 的可存取清單。

**對話**（主對話、話題、建議討論），agent 是 Claude 時：

| | 讀 | 改檔工具 | 跑指令、MCP |
|---|---|---|---|
| 家資料夾、清單裡的可寫專案 | 允許 | 允許 | 允許 |
| 唯讀專案、其他位置 | 允許 | 拒絕 | 允許 |

指令看不出會改到哪裡，所以唯讀擋不住指令。向你提問（`AskUserQuestion`）與切換 plan
模式一律拒絕。agent 是 cursor、agy 時沒有改檔限制，MCP 只能呼叫 telebrain 白名單裡的
工具；codex 完全不受這套限制。

**排程與追蹤事項**在該 agent 的家執行，沒有人在線上確認：

- 讀取允許。
- 改檔工具只能改家資料夾和清單裡的可寫專案；家裡任何深度的 `.claude\`、`.agents\`、`.cursor\` 資料夾與
  家裡的 `.mcp.json` 不能改（CLI 會從那裡自動執行指令或載入 MCP），skill 要在控制台或對話裡改。
  記憶檔（`.brain\`）可以改。能跑指令時，指令仍改得到它們。
- 清單裡有任一可寫專案才能跑指令。指令看不出會改到哪裡，所以**唯讀專案擋不住指令改檔**；
  排程也能由助理建立，轉貼內容裡的惡意指示有可能走到這裡。
- MCP **全部放行**，包含你自己裝的（telebrain 自己的工具仍只給唯讀與回覆用的那幾個），所以惡意指示
  也可能讓排程用它們寄信、跑指令或改外部資料。其他內建工具、提問與切換 plan 模式拒絕。cursor、agy
  只認得出 telebrain 和 `mcp__` 開頭的工具名稱，你自己裝的 MCP 可能被拒絕。
- codex 不受這套限制。

被拒絕的請求寫進稽核紀錄。執行失敗會通知該排程的聊天／topic。有風險的事要當場派工，
不要交給排程。

開啟 session 時各 agent profile 會一律帶上各自的 CLI 跳過授權旗標。

## 開發

```bash
make test             # 單元測試（根模組與 pkg）
make linter           # golangci-lint
make wire             # 修改 cmd/server/wire.go 後重新產生 wire_gen.go
make contract-test    # 建置後以黑箱契約測試驗證執行檔，見 contract-tests/README.md
```

提交前 `gofmt -l .` 必須沒有輸出（`.githooks/pre-commit` 會檢查；用 `git config core.hooksPath .githooks` 啟用）。

推上 main 與每個 PR 都會由 GitHub Actions（`.github/workflows/test.yml`）在 Linux 與 Windows 上跑 `make test` 與 `make linter` 的內容，在 Linux 上跑契約測試（同 `make contract-test`），改到前端或 UI 測試時再跑 Playwright；Windows 上的契約測試與 Playwright 在本機跑（PowerShell 可直接用 `make contract-test` 與上面的 npm 指令）。Windows 專屬的測試放在 `_windows_test.go` 檔。

架構見 [`docs/design/architecture.md`](docs/design/architecture.md)，資料夾結構與分層規則見
[`docs/design/go-structure.md`](docs/design/go-structure.md)，**動核心架構之前先看**。
需求與行為以 `openspec/specs/` 為準；已移除的 Rust 實作的設計紀錄留在
[`docs/rust-rewrite-design.md`](docs/rust-rewrite-design.md)（歷史文件）。

模組邊界（依賴方向：`controllers`／`services` → `application` → `domain`；`database` 實作 `domain` 的 repository 介面）：

| | |
|---|---|
| `domain/<feature>/` | 領域規則與 repository 介面，無框架依賴；權限決策（`domain/permission`）是純函式無 I/O |
| `application/<feature>/` | CQRS 的 command／query；controller 與長駐服務都經它寫入 |
| `services/agent/` | agent 的抽象與 ACP 實作；各 CLI 的協定差異放在 `acp/` 下一個 profile 一個檔案，不在主流程依名稱分支 |
| `services/telegram/` | Telegram Bot API client、dispatcher、授權 |
| `services/brain/`、`services/conversation/` | 常駐大腦 session 與 `/` 指令（確定性解析，不進大腦） |
| `services/scheduler/`、`domain/schedule/` | 排程觸發與時間計算 |
| `services/mcp/` | 內建 MCP 工具與 server（bearer token + 擋 Origin）、`send_message` 的回覆 relay |
| `controllers/`、`routers/` | 控制台 HTTP API |
| `cmd/rdbms/migrate/` | 資料庫遷移 |
| `database/` | GORM 模型與 repository 實作 |

要換聊天平台就新寫一個 `services/` 下的 Bot client 與 dispatcher，要接別的 agent CLI 就在
`services/agent/acp/` 下新寫一個 profile（實作 `Profile` 介面）並登記到 `services/agent/registry.go`，核心不用動。
