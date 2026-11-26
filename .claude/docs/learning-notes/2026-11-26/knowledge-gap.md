<tl;dr>
**何時要想起這則：** 升級 agent CLI 或 ACP 轉接器（例如 `@agentclientprotocol/claude-agent-acp`）之後；或是任何權限閘門用工具「標題」做精確比對的地方。
**不要做：**
- 升級 ACP 轉接器後只確認大腦能回覆，就當作沒事。
- 假設 `toolCall.title` 的格式在版本之間不會變。
**要做：**
- 升級後跑一次會呼叫 MCP 工具的排程，或看當天 log 裡權限被拒的 title 原文。
- 新的 title 格式要加進 `mcp.PermissionTitles`，並補契約情境（假 agent 用新格式徵詢）。
- 其他自己比對 title 的閘門也要一起盤點（例如 `services/inbox/mcpsink.go` 的 `destinationGate`）。
**意圖：** 排程與大腦工具的權限必須跟著上游格式走，否則所有排程都會靜默失敗。
</tl;dr>

## 使用者為何希望這樣改（意圖）

使用者每天依賴排程（晨報等）。升級後一整個早上的排程全部失敗，使用者是從結果才發現的。

## 問題描述

claude-agent-acp 從 0.64 升到 0.112 之後，MCP 工具的權限請求 title 變成 `telebrain: send_message`。`mcp.PermissionTitles` 沒有這種格式，排程、followup 與大腦的工具閘門都拒絕，排程失敗通知寫「agent 沒有呼叫 send_message」。從 11-26 06:01 起每個排程都失敗。

## 解決方法

main e1e2d16：`PermissionTitles` 加入 `<server>: <tool>`；其他 server 同名工具仍拒絕；新增 `Test_Schedule_AgentPermissionTitleServerColon`。

## 避免方法

- 升級 ACP 轉接器時，先讀新版 `permissions/presentation.js` 的 title 組法，或用假 agent 跑一次契約測試。
- 長期可改用 toolCall 的 `name`（原始工具名，例如 `mcp__telebrain__send_message`）比對，不依賴 title 的顯示格式。

## 相關檔案

- `services/mcp/server.go`、`services/scheduler/`、`services/brain/advice.go`、`services/inbox/mcpsink.go`
