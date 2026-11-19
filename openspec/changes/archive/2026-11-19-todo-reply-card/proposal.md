## Problem

使用者在 Telegram 請大腦新增或修改待辦時，成功回覆的格式每次都不一樣。待辦工具只回一句「已新增待辦 #31」之類的短句，大腦再用自己的話組回覆，所以欄位順序、措詞、有沒有附期限都不固定。

## Root Cause

`mytodo_add`、`mytodo_update`、`mytodo_start`、`mytodo_complete`、`mytodo_cancel`（`src/mcp/tools.rs`）成功時只回傳簡短文字，沒有提供可直接轉給使用者的固定格式；預設 briefing 也沒要求回覆格式。

## Proposed Solution

- 五個待辦工具成功時回傳一張固定格式的確認卡（純文字，多行）：
  1. `<圖示> 已<動作>待辦 #<id>`：✅ 新增、✏️ 更新、▶️ 開始、✔️ 完成、✖️ 取消。
  2. 待辦標題。
  3. 有值的欄位以 `｜` 連接：`狀態：<未開始／進行中／已完成／已取消>`、`類型：<名稱>`、`開始：<時間>`、`期限：<時間>`；時間沿用待辦既有的顯示格式。
  4. 有填參數時：`參數：<顯示名稱> <值>`，多個以 `、` 連接，只列該待辦對應連接器有定義的參數。
  5. 對應連接器有必填參數缺值時：`⚠️ 缺少參數：<顯示名稱>（補上後才會同步）`。
- 卡片後附一行給大腦的指示（以固定前綴標示，例如 `【回覆指示】把上方卡片原樣傳給使用者，最多在卡片後補一句話。`），讓大腦知道怎麼用。
- 預設 briefing 加一句：待辦工具回傳卡片時，必須原樣放進 send_message 的 text，最多在卡片後加一句話，不可改寫卡片內容。
- 卡片的標題與參數值在以 richMessage 送出時，必須照字面顯示（需要時跳脫 Rich Markdown 符號）。
- 失敗時的回傳維持現狀（錯誤訊息）。

## Non-Goals

- 排程、followup、長期記憶的回覆格式。
- 讓系統直接送出卡片、繞過大腦（仍由大腦呼叫 send_message）。
- 控制台介面。

## Success Criteria

- 五個待辦工具成功時都回傳符合上述格式的卡片，欄位缺值時整段省略。
- 有必填參數缺值時卡片包含 `⚠️ 缺少參數：` 行。
- 預設 briefing 含原樣轉貼卡片的指示。
- 標題含 Rich Markdown 符號時，以 richMessage 送出仍照字面顯示。
- `cargo test --lib` 新增案例通過。

## Impact

- Affected specs: todo-reply-card（新）
- Affected code:
  - Modified: src/mcp/tools.rs, src/brain.rs
  - New: none
  - Removed: none
