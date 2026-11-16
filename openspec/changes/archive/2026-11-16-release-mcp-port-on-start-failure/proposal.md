## Problem

首次設定按「儲存並啟動」後，若正常啟動在 MCP listener 已綁好之後才失敗（例如大腦或 Telegram 起不來），程式會退回設定模式；使用者修正設定再按儲存時，套用預檢回報「MCP server 啟動失敗：port N 已被其他程式佔用」，而 N 正是 telebrain 自己的 MCP port。使用者只能結束程式重開才能繼續。

## Root Cause

`App::run`（`src/main.rs`）一開始就 `tokio::spawn` MCP server（持有正式 port 的 listener），接著以 `?` 依序執行 MCP 就緒探測、`chat.start`、`chat.preflight`、`brain.start`。任一步回傳錯誤時，函式直接返回，`mcp_handle` 被丟棄但 task 沒有被 abort（tokio 丟棄 `JoinHandle` 只會 detach），listener 持續佔著 port。`supervise` 的錯誤分支接著進入設定模式，設定模式的套用預檢以 `currently_bound = None` 試綁同一個 port，於是失敗；即使預檢通過，下一輪 `bind_mcp_listener` 也會失敗。

## Proposed Solution

`App::run` 在 MCP server 啟動之後、回傳 `RunEnd` 之前的任何錯誤返回，都必須先 abort MCP server task 並等它結束（listener 釋放），再把原錯誤往上回傳。`supervise` 錯誤分支的其餘行為（`app.shutdown()`、還原 pending apply、進入設定模式）不變。

## Non-Goals

- 不改大腦或 Telegram 啟動失敗本身的原因與訊息。
- 不改設定模式的 ephemeral port 機制與套用預檢的豁免規則。
- 不處理首次設定未偵測到 agent CLI 的引導（另案）。

## Success Criteria

- 正常啟動在 MCP listener 綁定後失敗並退回設定模式時，該 MCP port 在進入設定模式前已可被重新綁定。
- 退回設定模式後修正設定並套用，預檢不再回報該 port 被佔用，且下一輪正常啟動能綁回同一個 port。
- 既有正常啟動、正常模式套用、收工路徑行為不變；`cargo test` 全過。

## Impact

- Affected code:
  - Modified: src/main.rs
  - Modified: openspec/specs/settings-web-ui/spec.md（經由 delta spec）
