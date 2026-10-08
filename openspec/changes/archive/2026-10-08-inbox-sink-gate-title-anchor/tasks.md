## 1. 驗證 spec 與既有測試對應

- [x] 1.1 mcp_agent sink runs an isolated one-shot session mounting only the destination MCP：新增的 title 錨定 scenario 與 Example 表格每一列都有測試涵蓋。驗證：執行 `cargo test --lib sink`，確認 `權限閘要求_title_以目的地前綴開頭且有工具名`、`權限閘只放行目的地_mcp_的工具`、`權限閘拒絕其他_server_與內建工具` 通過。
- [x] 1.2 主 spec 不再描述 contains：archive 後 `openspec/specs/inbox-todo-destination/spec.md` 的該 requirement 描述開頭錨定與工具名 token 規則。驗證：`spectra validate inbox-sink-gate-title-anchor` 通過；archive 後 grep 該檔不含 `it contains \`@<server>/\``。 [after: 1.1]
