## 1. 驗證

- [x] 1.1 用 codex 那次的做法（loopback 假模型、暫存設定、不碰真實帳號與 session）實測 Claude Code（`claude-agent-acp`）在目前啟動參數 `--allowedTools mcp__*`、`--permission-mode acceptEdits` 下，哪些操作會送 ACP 權限請求、哪些不會。要測：
  - 讀工作目錄內的檔案、讀工作目錄外的檔案
  - Grep、Glob 搜尋
  - 呼叫 telebrain MCP 工具、呼叫使用者自己的 MCP 工具
  - WebFetch、WebSearch
  - Bash

  結果寫進新問題紀錄 `.claude/docs/problems/untrusted-turn-gate-gaps.md`，限時約 30 分鐘。沒辦法用假模型驅動 Claude Code 的話，照實記錄並回報 pm1。

## 2. 修正

- [x] 2.1 落實 Requirement「Discussion turns use the read-only gate in every session」的閘門部分：討論回合不分有沒有綁專案，都用唯讀討論閘門：只放行 read、search 和 telebrain 允許的 MCP 工具，execute、fetch、edit、move、delete 和其他種類一律拒絕（安全審查 HIGH）。驗證：單元測試涵蓋綁可寫專案和綁唯讀專案時，execute（例如 `type telebrain.db`）、fetch、edit、move、delete 都被拒；機密檔被拒；專案內一般檔案放行。
- [x] 2.2 [after: 1.1] （pm1 已定案）`domain.OpenOptions` 加上「每個工具都要徵詢」旗標；Claude profile 在 session/new 和 session/resume 時帶 `_meta.claudeCode.options.settings.permissions.ask=["*"]`。IsolatedTurn 一律帶這個旗標。大腦討論回合關掉目前行程，用同一個 session id 帶旗標 resume，跑完再關；下一個一般回合 resume 時不帶旗標。原本的指示如下：依 1.1 的結果補上「不徵詢就做」的路徑。可行方案如下，選最小可行的一種，寫進回報並先告知 pm1：
  - 不可信回合期間，`mcp__*` 也要送權限請求或由伺服器以 run token 限制。
  - 大腦工作目錄改成不含機密檔的資料夾。
  - 改用 Claude Code 會對讀取徵詢的權限模式。

  驗證：1.1 那套假模型情境中，不徵詢的讀取拿不到 `telebrain.db` 內容，未允許的 MCP 工具被拒。
- [x] 2.3 落實 Requirement「send_file resolves the final path before the project check」：專案範圍檢查改用最終路徑，含 junction 和 reparse point。驗證：用暫存資料夾建 junction 測試，指向專案外時拒絕、指向專案內時放行。

## 3. 整體驗證

- [x] 3.1 [after: 2.1, 2.2, 2.3] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；契約測試第一到十一批以 Go 執行檔跑一次全綠（`GOWORK=off`）。
