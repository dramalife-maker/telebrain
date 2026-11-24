## Context

- `domain/agent` 定義後端的 port：`Backend.Open`／`Resume` 回傳 `Session`，`Session` 有 `ID`、`Prompt`（阻塞到回合結束，回傳 `Finished{StopReason}`）、`Cancel`、`Close`；事件經 `OpenOptions.OnEvent` 送出，種類有文字、思考、工具三種；`OpenOptions` 帶 `Cwd`、`Mode`、`Gate`、`Model`、`Effort`、`MCPServers`（名稱、網址、token）。
- 大腦（`services/brain`）開 session 後立即以 `session.ID()` 寫入紀錄，再用 `Prompt` 連續送 system prompt、briefing、摘要與記憶（`introduce`），之後每則訊息呼叫一次 `Prompt`。`UpsertSession` 命令目前拒絕空的 session id。
- ACP 後端在 `Open` 時就有 session id；codex 的 thread id 要等第一回合的 `thread.started` 事件。
- 本機驗證：`codex exec --json` 有 `--skip-git-repo-check`、`-C`、`-m`、`-c`、`--dangerously-bypass-approvals-and-sandbox`，也有 `exec resume [SESSION_ID] [PROMPT]`；`codex mcp get telebrain -c mcp_servers.telebrain.url=... -c mcp_servers.telebrain.bearer_token_env_var=...` 顯示該伺服器被識別為 `streamable_http` 並使用 bearer token 環境變數。
- app-pm 專案（同樣整合 codex headless）的經驗：回覆文字以整段 `agent_message` 的完成事件到達、沒有 token 級增量；prompt 放 argv 且立即關閉 stdin，stderr 常出現無害的 `Reading additional input from stdin...`；取消用終止行程樹；未收到 `turn.completed` 視為錯誤；他們沒有試過用 `-c mcp_servers.*` 注入，也沒有測過「工具執行到一半被終止後 resume」。
- `go-agent-registry` 提供註冊表與行程樹終止，`go-sessions-schema` 提供 `AgentSessionID` 命名。

## Goals / Non-Goals

**Goals:**

- codex 以官方非互動模式整合，介面與 ACP 後端相同，上層不需判斷協定。
- 大腦能以 codex 運作，包含使用 telebrain 的 MCP 工具。
- 失敗與取消的行為明確且不留殘餘行程。

**Non-Goals:**

- 不用 ACP、`codex app-server` 或長駐行程；不做預熱。
- 不解析 usage，不做串流增量。
- 不做逐工具的權限裁決。
- 不新增契約測試。
- 不處理超過 Windows 命令列長度上限的超長 prompt。

## Decisions

### 每個回合啟動一次 exec 行程

`Prompt` 每次啟動一個 `codex exec --json` 行程並讀取其標準輸出直到結束。替代方案：用 `codex app-server` 常駐——放棄，需要另一套協定，且 app-pm 的規格也只是提到可能；行程池——放棄，沒有量測數據支持。每則訊息的啟動延遲未量測，列為風險。

### prompt 放最後一個 argv 並關閉 stdin

prompt 作為命令列最後一個參數，不經 shell，stdin 啟動後立即關閉。替代方案：用 stdin 傳 `-`——放棄，app-pm 驗證的是 argv 路徑，行為已知。已知限制：超長 prompt 會超過 Windows 命令列上限，不在這次處理。

### 以 thread.started 取得 session id 並延後寫入紀錄

`Session.ID()` 在第一回合前回空字串，第一個 `thread.started` 之後回 thread id；之後的 `Prompt` 使用 `exec resume <id>`。大腦在 `introduce` 與每次 `runPrompt` 結束後檢查 `ID()`，與已寫入紀錄的值不同就重新寫入；`UpsertSession` 命令允許空 session id（Agent 與聊天 id 仍必填）；紀錄的 session id 為空時不呼叫 `Resume`、直接 `Open`。替代方案：`Open` 時先跑一個空回合取得 id——放棄，多一次行程與花費且沒有必要。

### JSONL 事件轉換規則

只依 `type` 與 `item.type` 轉換，未知的忽略。`agent_message` 在 `item.completed` 時整段輸出為一個文字事件，同回合第二段起前置空行；`reasoning` 轉思考事件；`command_execution`、`file_change`、`mcp_tool_call`、`web_search` 在第一次看到該 item（`item.started`，沒有的話 `item.completed`）時送一個工具事件，標題由 item 內容組成；`turn.completed` 結束回合。`error` item 非致命，只暫存訊息，若最後沒有 `turn.completed` 才作為錯誤訊息。

### MCP 以 -c 覆寫注入且 token 只放環境變數

每個 `OpenOptions.MCPServers` 項目產生 `-c mcp_servers.<名稱>.url="<網址>"` 與 `-c mcp_servers.<名稱>.bearer_token_env_var="TELEBRAIN_MCP_TOKEN"`，token 設在子行程環境變數 `TELEBRAIN_MCP_TOKEN`。替代方案：把 token 直接放進 `-c` 的 headers——放棄，命令列在行程清單中可見。多個伺服器時環境變數名稱以伺服器名稱區分（`TELEBRAIN_MCP_TOKEN_<大寫名稱>`，單一伺服器沿用 `TELEBRAIN_MCP_TOKEN`）。

### 一律 bypass 且不諮詢權限閘門

每次都傳 `--dangerously-bypass-approvals-and-sandbox`，`OpenOptions.Gate` 與 `Mode` 不影響 codex。這是已知的安全取捨：codex 無法逐個工具允許或拒絕，與 claude-code、cursor、agy 的 ACP 權限閘門不同。記錄於規格與 `AGENTS.md`。

### 取消用行程樹終止並保留 thread id

`Prompt` 的 context 取消時，用 `go-agent-registry` 的行程樹終止函式結束 codex，回傳 context 的錯誤，不當作「串流中斷」；已取得的 thread id 保留。「在工具執行到一半被終止後 resume 是否正常」未驗證，列入手動冒煙。

## Implementation Contract

**Behavior**

- 設定 profile 為 `codex` 的 agent 可作為大腦或工作者；每則訊息會啟動一次 codex，回覆整段送出；大腦可呼叫 telebrain 的 MCP 工具；工具權限全開。
- 取消或失敗都不留殘餘行程；失敗時使用者收到包含 codex 錯誤訊息的錯誤。

**Interface / data shape**

- `codex.NewBackend(command string, args []string) domain.Backend`；`Open`／`Resume(id)` 回傳實作 `domain.Session` 的 session；`Resume` 的 id 為空視同 `Open`。
- 命令列（新 session）：`<command> <args...> exec --json --skip-git-repo-check --dangerously-bypass-approvals-and-sandbox -C <cwd> [-m <model>] [-c model_reasoning_effort=<effort>] [-c mcp_servers.* ...] <prompt>`；（續接）`<command> <args...> exec resume <thread_id> --json ... [-m ...] [-c ...] <prompt>`，不帶 `-C`，行程工作目錄為 `Cwd`。
- 環境：繼承目前行程環境，移除 `TERM`，加入 `TELEBRAIN_MCP_TOKEN`（或帶名稱後綴的變數）。
- 事件：`domain.Event` 的文字、思考、工具三種；回合結束回 `Finished{StopReason: "end_turn"}`。
- 失敗訊息：`turn.failed` 與 codex `error` 的訊息、行程標準錯誤（移除 stdin 提示）、或固定文字 `codex stream ended without turn.completed`。
- 大腦：`session.Record.AgentSessionID` 可為空字串；回合結束後 id 改變就重新 `Upsert`。

**Failure modes**

- 行程啟動失敗：`Prompt` 回傳包含指令名稱的錯誤。
- 輸出無法解析的行：忽略並記錄日誌，不中斷回合。
- 逾時：沿用既有的 `TimeoutError`，以回合內持續沒有輸出的時間計算（預設值與 ACP 後端的 prompt 逾時相同）。
- 取消：回傳 context 錯誤，不回「串流中斷」。

**Acceptance criteria**

- 規格 `go-codex-backend` 的每個 scenario 都有 Go 測試：假 `codex` 可執行檔（測試二進位自我重新執行，按環境變數輸出指定的 JSONL 並記錄收到的參數與環境）。
- `make test`、`make linter`、`make wire` 全過；Go 契約測試連跑兩次全綠且不修改契約測試。
- 手動冒煙清單：真實 codex 完成一輪對話、續接一輪、呼叫 telebrain MCP 工具一次、取消一次後再送訊息。

**Scope boundaries**

- 在範圍內：codex 後端、事件轉換、MCP 注入、註冊表登記、大腦的 session id 延後寫入、`UpsertSession` 允許空 id、`AGENTS.md`。
- 不在範圍內：ACP 或 app-server、usage、串流增量、逐工具權限、契約測試、超長 prompt。

## Risks / Trade-offs

- [大腦的 `introduce` 會連續送多個 prompt，每個都要啟動一次 codex，啟動延遲與花費累加] → 沒有量測數據；列入手動冒煙觀察，必要時另開 change 合併介紹文字。
- [MCP 以 `-c` 注入尚未實際端到端驗證工具呼叫] → 已驗證設定被識別；端到端列入手動冒煙，失敗時回報，不改為其他做法。
- [權限全開，大腦用 codex 時工具不受限] → 已由使用者接受；在文件註明。
- [工具執行到一半被終止後 thread 可能無法乾淨 resume] → 沒有驗證；若續接失敗，大腦既有的「resume 失敗就開新 session」流程會接住。
- [超長 prompt 超過 Windows 命令列上限] → 已知限制，不處理。
- [codex JSONL 格式隨版本改變] → 未知事件與 item 一律忽略；測試固定一組已知格式。

## Migration Plan

純程式碼變更，沒有資料庫遷移。回滾為還原 commit；已存的 codex session 紀錄（若有）在回滾後會因 agent 無法解析而由大腦走預設流程。

## Open Questions

- 真實 codex 對 `-c mcp_servers.*.bearer_token_env_var` 的端到端行為（手動冒煙確認）。
