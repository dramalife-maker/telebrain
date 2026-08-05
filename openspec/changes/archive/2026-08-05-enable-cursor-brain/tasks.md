## 1. Brain MCP 權限 title 對齊

- [x] 1.1 新增／擴充依 `(server, tool)` 產生允許 title 集合的 helper（至少含 `mcp__<server>__<tool>` 與 `<server>-<tool>: <tool>`），落實設計決策「Brain 權限白名單以「工具身分」比對，而非單一字串格式」；驗證：單元測試對 tool `todo_list` 斷言兩種 title 都在集合內，且無關 server/tool 的字串不在集合內
- [x] 1.2 讓 Brain 權限閘道（含 telebrain 與可選 notion-reporter）改用該 helper 建立白名單，實現 spec `Brain permission gate accepts Cursor MCP tool titles`；驗證：`tests/test_brain.py` 對 Cursor 形 title `telebrain-todo_list: todo_list` 應放行、對未知 title 應拒絕，且既有 Claude 形 `mcp__telebrain__todo_list` 案例仍過

## 2. 文件解鎖 Cursor 當大腦

- [x] 2.1 更新 `README.md` 與 `config.example.yaml`，文件化 `brain.agent` 可指向 Cursor catalog key、MCP 會注入、blocking extension 仍自動拒絕，並移除「本階段不支援 brain=cursor」措辭；設定層不另加 guard（不新增禁止非 claude-code 的 validator），落實設計決策「文件解鎖，設定層不另加 guard」，實現 spec `Documentation states Cursor can be the brain` 與修改後的 `Documentation states Cursor worker prerequisites and limits`；驗證：人工檢視兩檔不再寫 brain 必須維持非 Cursor，且有 Cursor 當 brain 的設定說明

## 3. 回歸與可選手動驗證

- [x] 3.1 確認既有大腦 session／reload／bypass 相關測試在白名單變更後仍全綠，且設定上 `brain.agent` 指向 enabled Cursor catalog entry 時不會被 config 擋下（對應 spec `Cursor catalog agent can serve as the resident brain` 的 config 側約束）；驗證：`pytest tests/test_brain.py tests/test_config.py tests/test_main.py` 全過
- [x] 3.2 整理保留 `scripts/spike_cursor_brain.py` 供人工回歸（不強制進 CI），落實設計決策「Spike 腳本可保留供回歸，但不強制進 CI」；驗證：MCP 已啟動時執行腳本得到工具呼叫成功（非 permission 拒絕）
