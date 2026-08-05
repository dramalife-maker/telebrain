# telebrain

用聊天軟體當前端的個人 agent gateway。

在 Telegram 上跟它說話，它幫你記待辦、排時間，需要動到程式碼時把工作派給
Claude Code 之類的 agent CLI 去做。每個任務在群組裡開一個 topic，進度和結果
都回報在那裡。時間到了它也會自己動。

一個人用的東西，不是多租戶服務。

## 它長什麼樣

```
              ┌──────────┐
  Telegram ───┤   大腦   ├─── MCP ──┐
              └──────────┘          │   todo / schedule / project / dispatch
                                    │
                              ┌─────▼─────┐
   chat 派工 ─────────────────►   runs    │  ← 只有當場派工建 run
                              └─────┬─────┘
                                    │
                              ┌─────▼─────┐
                              │  executor ├─── ACP ──► agent CLI（在你的 repo 裡幹活）
                              └───────────┘

   排程器 ──► static：直接送 prompt 到 chat
           └► agent：開全新 session 執行，結果／失敗直接通知（不建 run）
```

**大腦**本身就是一條常駐的 agent session，吃你現有的訂閱而不是另外付 API 錢。
它的工作目錄是空的、除了 MCP 工具什麼都沒有——它只負責判斷你要什麼、然後派工。

**工人**是每次派工新起的 agent 行程，在指定的 repo 裡工作。它手上沒有 telebrain
的工具，不能派工也不能改待辦。

**排程觸發不建 run**：結果或失敗都直接送到該排程綁定的聊天／topic，不落執行歷史、
也不接續上次的 agent session。

## 需要準備什麼

| | |
|---|---|
| Python | 3.11+ |
| Node.js | 用來裝 agent CLI |
| Claude Code | 已登入，訂閱還有額度 |
| Telegram | 一個 bot、一個開了 Topics 的 supergroup |

```bash
npm i -g @agentclientprotocol/claude-agent-acp
```

## 安裝

```bash
git clone <this repo>
cd telebrain

python -m venv .venv
.venv\Scripts\python -m pip install -e ".[dev]"     # Windows
# .venv/bin/python -m pip install -e ".[dev]"       # macOS / Linux
```

## Telegram 這邊要做的事

**1. 開一個 bot**

跟 [@BotFather](https://t.me/BotFather) 說 `/newbot`，拿到 token。

**2. 開一個群組並啟用 Topics**

建立群組 → 升級成 supergroup → 群組設定裡把 **Topics** 打開。
（私訊沒有 topic，所以部署形態一定是群組。）

**3. 把 bot 加進去，給它管理員權限**

必須勾到 **Manage Topics（管理話題）**，否則開不了任務 topic。

⚠️ 如果你是在啟用 Topics **之前**就把 bot 設成管理員的，這個開關預設是關的，
要回去補勾。telebrain 啟動時會檢查並直接告訴你。

**4. 查出 group_id**

在群組裡隨便說一句話，然後：

```bash
curl https://api.telegram.org/bot<你的TOKEN>/getUpdates
```

在回應裡找 `"chat":{"id":-1001234567890,...}`。supergroup 的 id 是負數、`-100` 開頭。
同一段回應裡的 `"from":{"id":123456789,...}` 就是你的 user id，`allowed_user_ids` 要填它。

也可以先隨便填一個數字，啟動之後在群組裡講一句話，日誌會印出被擋下來的 id：

```
WARNING telebrain.chat.telegram 丟棄來自 user 123456789（chat -100...）的訊息：不在 allowed_user_ids [0] 裡
```

## 設定

```bash
cp config.example.yaml config.yaml
```

`config.yaml` 不進版控（裡面有 token）。要填的：

```yaml
database: ./telebrain.db

chat:
  token: "<BotFather 給的 token>"
  allowed_chat_ids:      # 哪些聊天室，不符的訊息一律靜默丟棄
    - -1001234567890
  allowed_user_ids:      # 哪些人。群組是共用空間，過了聊天室不代表這個人可以用
    - 123456789
  group_id: -1001234567890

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
  timezone: Asia/Taipei   # 全域排程時區；所有排程共用

agents:
  claude-code:
    command: claude-agent-acp
    good_at: "重構、跨檔案修改、寫測試、解釋既有程式碼"
    enabled: true
```

### 加 Cursor CLI 當 worker

前置：本機裝好 [Cursor CLI](https://docs.cursor.com/cli) 並跑過一次 `agent login`。

```yaml
agents:
  claude-code:
    command: claude-agent-acp
    good_at: "重構、跨檔案修改、寫測試、解釋既有程式碼"
    enabled: true

  cursor:
    command: agent          # Windows 上會自動補 .cmd；本機是 agent.exe 就直接寫全名
    args: ["acp"]
    profile: cursor          # 套用 Cursor 的協定差異（authenticate、mode id、resume）
    good_at: "同 Cursor 訂閱涵蓋的重構、寫測試工作"
    enabled: true
```

已知限制：

- Cursor 特有的 blocking 詢問（`cursor/ask_question`、`cursor/create_plan`）telebrain
  一律自動拒絕／跳過，不會轉發到 Telegram 讓你回答。

要把大腦也換成 Cursor：在上面啟用 `cursor` agent 後，把 `brain.agent` 設成 `cursor`
（或你的 catalog key）。大腦會注入 telebrain MCP；前置同樣是本機已 `agent login`。

```yaml
brain:
  agent: cursor
```

### 加 Kiro CLI 當 worker／大腦

前置：本機裝好 `kiro-cli` 並跑過一次 `kiro-cli login`。Windows 可寫 `kiro-cli`
（telebrain 會在 PATH 找到 `.exe` 時使用），或直接寫 `kiro-cli.exe`。

```yaml
agents:
  claude-code:
    command: claude-agent-acp
    good_at: "重構、跨檔案修改、寫測試、解釋既有程式碼"
    enabled: true

  kiro:
    command: kiro-cli
    args: ["acp"]
    profile: kiro            # 套用 Kiro 的協定差異（不呼叫 authenticate、mode id、resume）
    good_at: "同 Kiro 訂閱涵蓋的重構、寫測試工作"
    enabled: true
```

要把大腦也換成 Kiro：在上面啟用 `kiro` agent 後，把 `brain.agent` 設成 `kiro`
（或你的 catalog key）。大腦會注入 telebrain MCP（個人待辦工具名為 `mytodo_*`）；
前置同樣是本機已 `kiro-cli login`。`brain.model` / `brain.effort` 會以
`kiro-cli acp --model … --effort …` 傳入（Kiro ACP 不支援 session 內改 config）。

```yaml
brain:
  agent: kiro
  model: claude-haiku-4.5   # kiro-cli chat --list-models 可見可用 id
```
⚠️ 對 Claude Code brain：`brain.effort` 只有支援 extended thinking 的 model 吃得下。
搭 `haiku` 會讓 agent 回 Internal error 而啟動失敗——要用 effort 就把 `model`
換成 `sonnet` 以上。

`mcp.token` 隨便產一組：

```bash
python -c "import secrets; print(secrets.token_urlsafe(32))"
```

設定寫錯會在啟動時就失敗，不會拖到半夜排程觸發才爆。

## 註冊專案

**agent 只碰得到註冊過的專案，沒註冊的路徑一律拒絕。**

註冊專案等於授予檔案存取權，所以這件事**只能由你自己在指令列做**，沒有對應的
MCP 工具，大腦叫不動。

```bash
.venv\Scripts\python -m telebrain project add web D:/repo/web --description "前端專案"
```

`web` 就是你之後在對話裡叫它的名字。預設是唯讀，確定行為沒問題再放開：

```bash
.venv\Scripts\python -m telebrain project writable web on
```

其他指令：

```bash
python -m telebrain project list
python -m telebrain project add <name> <path> --writable    # 直接以可寫註冊
python -m telebrain project writable <name> off
python -m telebrain project remove <name>
```

路徑不存在、名字重複都會當場擋下並以非零狀態結束，不會留下半筆資料。

### 或者在 Telegram 上做

同一組操作在對話裡也有：

```
/project list
/project add <名稱> <路徑> [--writable]
/project writable <名稱> on|off
/project remove <名稱>
/reset
/bypass on|off
```

`/` 開頭的訊息由 telebrain 自己解析，**不會進大腦**。你在 Telegram 打指令跟在終端機
打指令是同一個信任層級——模型偽造不出一則來自你的訊息，所以 `writable` 開放在這裡設定
不會多出任何攻擊面。

改完 `/project writable` 之後權限本身已即時生效；若大腦對話還記著舊的唯讀／拒絕脈絡，
打 `/reset` 強制重開大腦 session（含新 briefing），不必重啟程序或關掉對話。

### 或者叫大腦提議

在對話裡跟它說「把 D:/repo/api 加進來」，它會用 `project_propose` 送出一則待確認
訊息，上面寫著完整路徑跟它給的理由，你按「允許」才真的註冊。

**由大腦發起的提議一律只能是唯讀**——`project_propose` 的參數裡根本沒有 `writable`。
要放開權限得你自己打 `/project writable`，那條路不經過模型。

## 啟動

```bash
.venv\Scripts\python -m telebrain --config config.yaml
```

MCP server 會被自動當成子行程帶起來，你不用另外開。（要單獨除錯的話：
`python -m telebrain.mcp --config config.yaml`）

起來之後群組裡會收到一則訊息，列出大腦用哪個模型、有哪些 agent 可以派工，
以及上次有沒有沒跑完的工作。

`Ctrl+C` 收工。加 `-v` 會輸出 DEBUG 等級的日誌（含每則收到的訊息）：

```bash
.venv\Scripts\python -m telebrain --config config.yaml -v
```

## bot 不回話怎麼辦

它**收不到**你的訊息時是靜默的，所以先看日誌。兩層白名單各有一行：

```
WARNING ... 丟棄來自 chat -100xxx 的訊息：不在 allowed_chat_ids [...] 裡
WARNING ... 丟棄來自 user 123456789（chat -100xxx）的訊息：不在 allowed_user_ids [...] 裡
```

把設定改成日誌裡那個 id 即可。

**什麼都沒印出來**的話，代表訊息根本沒送到 bot，通常是 Telegram 的 **Group Privacy**。
它預設開啟，開啟時 bot 在群組裡只收得到 `/` 開頭的、@ 提及它的、以及回覆它的訊息。

BotFather → `/mybots` → 選 bot → Bot Settings → Group Privacy → **Turn off**，
然後**把 bot 踢出群組再重新加回去**，不然不生效。

要快速確認是不是這個原因，直接發一則 `@你的botname 嗨`——如果這樣它就回了，就是它。

## 怎麼用

在群組主對話裡直接說話就好：

- 「明天早上提醒我交報告」→ 建一個 `kind=static` 的 once 排程
- 「幫我看一下 web 專案的 login 為什麼會 500」→ 開一個 topic 派工去查
- 「每天早上九點跑一次 web 的測試」→ 建一個 `kind=agent` 的 cron 排程

派工之後任務會在群組裡開一個新 topic，進度就地更新、結果另外發一則。

**跑完之後可以在同一個 topic 裡接著問**，會接回同一條 agent session，它還記得剛剛
做過什麼。telebrain 重開過也接得回去。topic 不會自動關閉，要不要收起來由你決定。

**在主對話裡追問同一件事也會回到原本那個 topic**，不會另開一個，worker 一樣接著先前
的脈絡。大腦是靠自己記得上次派工的編號來接的，所以 `session_reset_after_hours` 到了
或你打過 `/reset` 之後，同一件事會被當成新的來辦、另開一個 topic——這時想接回去就在
原本的 topic 裡直接問。

同一個 topic 裡不論跑過幾輪，topic 名稱、進度訊息和結果報告上的編號都是第一輪那個。

先前那一輪如果沒能成功啟動（agent 起不來之類），接不回舊 session，這時會在同一個
topic 開新的一輪並明講「它不記得之前談過什麼」。

任務**進行中**不要插話，目前還不支援，它只會回你「還在跑」。

## 權限模型

只有一個授權旗標：`projects.writable`。能跑 shell 就能改檔（`sed -i` 就夠了），
所以「唯讀但能跑指令」是個假的組合，不做這種區分。

| | 讀 | 改檔 | 跑指令 |
|---|---|---|---|
| 沒註冊的路徑 | 拒絕 | 拒絕 | 拒絕 |
| `writable: false` | 允許 | 拒絕 | 問你 |
| `writable: true` | 允許 | 允許 | 允許 |
| telebrain 自己的 repo | 允許 | 問你 | 問你 |

**排程觸發時所有「問你」都直接變成拒絕**（沒有人在線上回答），失敗則直接通知
該排程綁定的聊天／topic，不會只靜默留在資料庫。有風險的事要當場派工，不要交給排程。

每個 run 的報告最後都會列出實際執行過的動作，包含被拒絕的那些。

### 全域 bypass（跳過所有「問你」）

`/bypass on` 開啟後，上表所有「問你」的格子（含 telebrain 自己的 repo）一律自動變成
「允許」，不會再跳出確認訊息。`/bypass off` 關掉。這個旗標只存在記憶體裡，
**process 重開就消失**，回到 `config.yaml` 的 `permissions.bypass_default`（預設 `false`）。

⚠️ 開著的時候，大腦可以在你完全沒看過的情況下修改 telebrain 自己的原始碼。用
`/bypass on` 前想清楚；開啟期間每個 run 的狀態列會標 `⚠️ Bypass ·` 提醒你，最終報告
裡因為 bypass 而自動放行的動作會標成 `[Bypass 允許]`，方便事後回頭檢查做了什麼。

大腦本身平常只能呼叫白名單裡的幾個 MCP 工具（`mytodo_add`、`project_propose`、
`dispatch` 等），不讀檔、不改檔、不跑指令，硬試會被拒絕。`/bypass on` 開著時例外：
大腦背後的 agent 自帶的讀檔/改檔/跑指令工具會直接放行，等於它不用先派工給
worker，就能自己直接動手——這一條不分專案、不看 `writable`，`/bypass` 開著就是
全部放行。

若在 `config.yaml` 把 `permissions.bypass_default` 設成 `true`，telebrain 開機時
bypass 就是 on 的狀態，且會在日誌與開場訊息強制印出警告。

## 開發

```bash
.venv\Scripts\python -m pytest tests -q
```

架構文件在 [`docs/architecture.html`](docs/architecture.html)（用瀏覽器開）。
裡面的「偏離之處」一節記錄了實作刻意跟原設計不同的地方與原因——**動那些之前先看**。

模組邊界：

| | |
|---|---|
| `config.py` | 所有可調的東西 |
| `permissions.py` | 權限決策，純函式無 I/O |
| `agents/base.py` | agent 的抽象介面 |
| `agents/acp.py` | ACP 實作 |
| `chat/base.py` | 聊天平台的抽象介面 |
| `chat/telegram.py` | Telegram 實作 |
| `projects.py` | 專案寫入，模型碰不到 |
| `commands.py` | 聊天軟體上的 `/` 指令，確定性解析不進大腦 |
| `approvals.py` | 大腦的提議送到聊天軟體上等確認 |
| `mcp/tools.py` | 內建工具（方法的 docstring 就是送給模型的規格） |
| `db/store.py` | telebrain 側：runs / audit_log |
| `db/userdata.py` | MCP 側：todos / schedules / projects |

要換聊天平台就新寫一個 `chat/` 下的 adapter，要接別的 agent 就新寫一個
`agents/` 下的 backend，核心不用動。

## 現況

能跑的：大腦對話、派工、執行、權限判斷、排程、結果回報。

**整套還沒有在真實環境從頭跑到尾過。** 目前的驗證是 144 個單元測試，加上兩支
針對 ACP 與 MCP 的整合 spike（agent 確實看得到工具、確實叫得動、DB 確實有資料）。
第一次啟動大概還會撞到東西。

已知還沒做的：

- 任務**進行中**沒辦法插話，要等它跑完（`runs.waiting_input` 這個狀態還沒實作）
- 長輸出只做截斷，沒有摘要（完整內容留在 `runs.output`）
- 常駐的大腦 session 靠 `session_reset_after_hours` 定期重開，不是真的記憶管理
