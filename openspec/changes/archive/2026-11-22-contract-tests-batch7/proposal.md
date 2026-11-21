## Why

附件上傳與待辦同步是 Go 版還沒搬的兩塊，Rust 版也沒有契約測試保護。待辦同步會呼叫外部 MCP 伺服器並寫回外部 id，行為細節多（參數範本、狀態對應、缺參數時暫停推送），搬移前需要黑箱測試鎖住。

## What Changes

- 第七批契約測試，對應以下 Requirement：
  - `telegram-document-upload`：「Document Attachment Ingestion」、「Document Storage Location and Naming」、「Attachment Notice in Agent Prompt」。
  - `doc-download-cleanup`：全部四條（下載紀錄、依保留期限清理、檔案已不存在時的冪等處理、保留期限可設定）。
  - `todo-sync-connectors`：「Todo connector storage」、「Argument templates」、「External id extraction」、「Connector API」、「Connector routing configuration」、「Token cleared when the connector URL changes」。
  - `todo-connector-params`：「Connector parameter definitions」、「Parameter placeholders and value resolution」、「Missing required parameters hold the push」、「Todo type instruction for the brain」、「Brain tools for connector parameters」。
  - `todo-sync`：全部四條（同步連結、同步執行、排程與手動執行、同步狀態）。
- 擴充假服務：假 Bot API 支援 `getFile` 與檔案下載；新增假外部 MCP 伺服器（Streamable HTTP），記錄收到的工具呼叫與參數，可依腳本回傳外部 id 或錯誤。
- 依時間觸發的情境（清理、同步排程）優先以手動觸發 API 或縮短的間隔驗證；單一測試超過 90 秒就記錄並略過。

## Non-Goals

- `telegram-document-upload`「Oversized Bot API downloads fall back to the user-client document fetch」（依賴 MTProto，留給收件匣那一批）。
- `todo-sync-connectors`「AI-suggested connector settings」與 `todo-connector-params`「Parameter editing in the settings page and console」（依賴 agent 擷取與 UI）。
- 修改 Rust 程式。若發現 Rust 行為與 spec 不符，記錄並回報。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `contract-tests`：新增第七批情境。

## Impact

- Affected specs: contract-tests
- Affected code（main 分支）:
  - New: contract-tests/ 下的第七批測試檔、假外部 MCP 伺服器
  - Modified: contract-tests/ 的 harness、假 Bot API、README.md
  - Removed: none
