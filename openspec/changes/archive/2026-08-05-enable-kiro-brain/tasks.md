## 1. Kiro MCP 權限 title 與閘道

- [x] 1.1 擴充 `permission_titles`（`permission_titles` 擴充 Kiro 形態）：納入至少 `Running: @<server>/<tool>`、`@<server>/<tool>`、bare `<tool>`，並保留 Claude／Cursor 形態；驗證：單元測試以 `project_list` 斷言上述 title 皆在集合內，且 `Running: @telebrain/unknown` 不在集合內
- [x] 1.2 調整 Brain `_gate`：title 命中白名單即放行（不強制 `kind == "other"`），落實設計決策「閘道：先比對 title 白名單，再分 kind」，實現 spec `Brain permission gate accepts Kiro MCP tool titles and empty kind`；驗證：`tests/test_brain.py` 對 `kind=""` + `Running: @telebrain/project_list` 放行，未知 title 仍拒絕，Claude／Cursor 形態與 bypass 回歸仍過

## 2. Windows 指令解析

- [x] 2.1 修正 `_resolve_command`，使 Windows 上 bare `kiro-cli` 不會被強制成不存在的 `.cmd`，且 `agent` 仍解析為 `agent.cmd`，落實設計決策「Windows command 解析：無副檔名時優先讓 OS/PATH 解析，或補 `.exe` 回退」，實現 spec `Windows resolves Kiro CLI command without forcing a missing .cmd suffix`；驗證：`tests/test_acp.py` 覆蓋 `kiro-cli` 與 `agent` 的解析斷言

## 3. 個人待辦 MCP 改名 mytodo_*

- [x] 3.1 將 `Tools`／`TOOL_NAMES`／MCP 註冊的 `todo_add`/`todo_list`/`todo_complete`/`todo_cancel` 改為 `mytodo_add`/`mytodo_list`/`mytodo_complete`/`mytodo_cancel`（不留舊名 alias），落實設計決策「個人待辦 MCP 整組改名為 `mytodo_*`」，實現 spec `Personal todo MCP tools use the mytodo prefix`；驗證：`tests/test_mcp_tools.py` 確認新名可呼叫、舊名不在 MCP tool list
- [x] 3.2 更新大腦 briefing、權限白名單相關測試、spike 腳本中的待辦工具名為 `mytodo_*`；驗證：`tests/test_brain.py` 與相關引用全綠，且 briefing 文字含 `mytodo_add` 而不再指引 `todo_add` 作為現行工具名

## 4. 文件解鎖

- [x] 4.1 更新 `README.md` 與 `config.example.yaml`：文件化 `brain.agent` 可指向 Kiro、MCP 注入、Windows 指令、以及 `mytodo_*` 改名；涵蓋 `Documentation states Kiro worker prerequisites and limits` 與 `Documentation states Kiro can be the brain`；驗證：人工檢視兩檔不再寫 brain 必須維持非 Kiro，且現行工具名為 `mytodo_*`

## 5. 回歸與 spike

- [x] 5.1 確認 `brain.agent` 可指向 enabled kiro catalog，且 brain／config／acp／mcp 相關測試全綠，對應 spec `Kiro catalog agent can serve as the resident brain`；驗證：`pytest tests/test_brain.py tests/test_config.py tests/test_acp.py tests/test_main.py tests/test_mcp_tools.py` 全過
- [x] 5.2 整理保留 `scripts/spike_kiro_brain.py`：至少驗證 `project_list` 與 `mytodo_list` 在 Kiro brain + MCP 下可呼叫成功（不強制進 CI）；驗證：MCP 已啟動時腳本 RESULT PASS
