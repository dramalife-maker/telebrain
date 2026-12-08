## Context

- `ProjectList`（services/mcp/general_tools.go:186）回傳純文字，只列名稱、可寫與否、描述；`project.Project` 有 `Path`。
- `send_file` 要求絕對路徑，且以 `project.ResolvePath(entry.Path)` 判斷是否在專案內（general_tools.go:302-304）。
- 先例：`mytodo_type_list` 以 `json.Marshal` 回傳 JSON 文字（services/mcp/todo_tools.go:168）。

## Decisions

- 輸出 JSON 物件：`{"projects":[{"name":string,"path":string,"writable":bool,"description":string}]}`；只列已啟用的專案；description 沒有時為 `""`。
- path 用 `project.ResolvePath(entry.Path)` 的結果（與 send_file 判斷用的同一個值）；解析失敗時用原始 `entry.Path`。
- 空清單：`{"projects":[],"hint":"還沒有註冊任何專案。可以用 project_propose 提議一個。"}`；有專案時不帶 hint。
- 錯誤維持既有「錯誤：…」純文字。
- 工具說明：「列出已啟用的專案（JSON：name、path、writable、description）。path 是絕對路徑，可直接用來組 send_file 的 path。各 agent 能改哪些專案看它自己的可存取清單（設定 → Agent）。要加新專案用 project_propose。」

## Implementation Contract

- **行為**：見 spec。
- **驗收**：services/mcp 單元測試（解析 JSON 驗欄位：有描述、無描述、可寫／唯讀、空清單含 hint）；更新 contract-tests 的 project_list 期望；契約測試（`GOWORK=off`）全綠。