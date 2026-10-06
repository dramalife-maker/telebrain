## 1. 驗證 spec 與既有測試對應

- [x] 1.1 mcp_agent sink runs an isolated one-shot session mounting only the destination MCP：requirement 的每個新 scenario 都有對應測試通過。驗證：在 `src/inbox/sink.rs` 執行 `cargo test --lib sink`，確認 `權限閘只放行目的地_mcp_的工具`、`權限閘拒絕其他_server_與內建工具`、`權限閘_server_名稱含特殊字元時比對正規化後的_title`、`權限閘_server_名稱為空時一律拒絕`、`prompt_以分隔標記包住不可信內容並移除內容中的標記` 五個測試全數通過。
- [x] 1.2 主 spec 不再描述 bypass：archive 後 `openspec/specs/inbox-todo-destination/spec.md` 的該 requirement 含 auto mode、權限閘與不可信標記的文字。驗證：`spectra validate inbox-sink-permission-gate` 通過，archive 後以 grep 確認該檔不含 `bypass mode`。 [after: 1.1]
