## 1. 確認卡

- [x] 1.1 落實 Requirement「Todo tools return a confirmation card」：在 `src/mcp/tools.rs` 新增產生卡片的函式（圖示與動作、標題、狀態／類型／開始／期限、參數、缺少參數、`【回覆指示】` 行；缺值段落省略；標題與參數值依 Rich Markdown 規則跳脫），`mytodo_add`、`mytodo_update` 與經 `set_todo` 的 `mytodo_start`／`mytodo_complete`／`mytodo_cancel` 成功時改回傳卡片；失敗訊息不變。驗證：tools.rs 新增測試涵蓋五個工具的第一行、空欄位省略、參數行、缺少參數行，以及以 `resolve_rich_message_content`（`src/chat/rich_message.rs`）解析含 `*`、`_` 的標題仍照字面顯示；既有斷言舊回傳字串（如 `已新增待辦 #`）的測試依新格式更新期望。修改前新測試須失敗。

## 2. 大腦指示

- [x] 2.1 落實 Requirement「Brain relays the todo card unchanged」：`src/brain.rs` 的 `default_brain_briefing_template` 加上原樣轉貼卡片、省略 `【回覆指示】` 行、最多補一句話的指示。驗證：brain.rs 測試斷言預設 briefing 含此指示（修改前失敗）。

## 3. 整體驗證

- [x] 3.1 執行 `cargo fmt --check`、`cargo clippy --all-targets`（不新增警告）、`cargo test --lib`，回報實際數字。 [after: 1.1, 2.1]
