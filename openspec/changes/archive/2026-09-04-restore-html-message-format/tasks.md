## 1. Allowlist 與契約測試

- [x] 1.1 將 MCP format allowlist 恢復為含 `html`（連同既有 `plain`／`markdown`／`richMessage`），使 `send_message(format="html")` 通過驗證；驗證：針對 allowlist／`send_message` 拒絕未知 format 的單元測試，以及呼叫 `format="html"` 不再回「format 只能是 …」錯誤
- [x] 1.2 更新 delta 對應的 Reply format defaults to plain and resets every turn 行為：省略 format 仍為 plain、跨輪不延續；驗證：既有 relay／tools 相關測試仍通過，並補上或調整 html 接受案例

## 2. Agent 說明與 ChatAdapter 契約

- [x] 2.1 更新 brain briefing、`send_message` 工具說明、scheduler prompt，重新列出 `html` 並保留 `richMessage` 指引；驗證：briefing 測試改為斷言含 `html`（移除「不應再列出 html」），且仍提到其他既有 format
- [x] 2.2 確認 ChatAdapter delivers replies using the requested format：`MessageFormat::Html` 仍映射 Telegram HTML parse mode、送出路徑不變；驗證：`cargo test` 相關 chat／scheduler html 測試通過，全套件無回歸

