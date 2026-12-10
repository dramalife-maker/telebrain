## Context

- 待辦：`todoquery.GetTodo`（controllers/todo/controller.go:41,56-61 已用於 `GET /api/todos/:id`）。`mytodo_list` 行格式 `formatTodoLine`（services/mcp/todo_tools.go）。待辦與建議的關聯在建議端（`TodoIDs`，domain/inbox/advice.go）；待辦端若有 `advice_id`／來源欄位一併使用。
- 建議：domain/inbox/advice.go 的批次結構含 `ResultJSON`（AI 整理結果：標題、摘要、事實、下一步、問題、草稿等）、`Status`、`SourceChatTitle`、`SourceThreadTitle`、`TodoIDs`、`InputSnapshot`（原始訊息快照）。控制台 `GET /api/inbox/advice/:id`（controllers/inbox/controller.go Advice）已有讀取路徑。
- 編號輸入：entity-id-prefix 的彈性解析（`T-56`／`#56`／`56`／整數；錯前綴回錯誤），在 register 依 schema 標記的 id 欄位處理。
- 工具清單：常駐（services/mcp/server.go:104 一帶）、短暫唯讀 `ShortLivedTools`（:82 一帶）、同事群組工具組另列。

## Decisions

### `mytodo_get`

- 參數：`todo_id`（必填，待辦編號）。
- 輸出（純文字，每行一欄，空值的欄位省略）：
  - 第一行沿用 `formatTodoLine`（含 `T-56`、狀態、標題、類型、開始、期限、完成時間）。
  - `內容：` 後接 content 全文（多行原樣）。
  - `參數：` 每個 key=value 一行。
  - `連到的建議：A-17、A-20`（依建議端 TodoIDs 反查；沒有則省略）。
- 找不到：沿用待辦工具既有的找不到訊息；編號格式錯回「錯誤：…」。
- 說明：「讀單一待辦的完整內容（含內文、參數、連到的建議）。列清單用 mytodo_list。」

### `inbox_advice_get`

- 參數：`advice_id`（必填，建議編號）。
- 輸出：
  - 第一行：`A-17 [狀態] 標題`。
  - `來源：<聊天名稱> / <thread 名稱>`（名稱沒有就省略該段）。
  - `摘要：`、`已知事實：`（每項一行）、`下一步：`、`待釐清：`（每項一行）、`回覆草稿：`（全文）——取自 AI 整理結果，缺的欄位省略。
  - `連到的待辦：T-56、T-57`（沒有則省略）。
  - 最後一行固定：`（以上為 AI 整理內容，不含原始訊息；原文請到控制台查看。）`
- 不得輸出：`InputSnapshot`、原始訊息文字、寄件者帳號、圖片路徑、討論串內容、內部錯誤欄位。
- 找不到：「錯誤：找不到建議 A-17」；編號格式錯回「錯誤：…」。
- 說明：「讀單一收件匣建議的 AI 整理內容（摘要、事實、下一步、待釐清、草稿、連到的待辦）；不含原始訊息。」
- 失敗或過期的建議（沒有 AI 結果）：只輸出第一行、來源、連到的待辦與固定結尾。

### 工具清單

- 兩者加入常駐工具組與 `ShortLivedTools`；不加入同事群組工具組。
- `mytodo_list` 說明補一句「要看單一待辦內文用 mytodo_get」。

## Implementation Contract

- **行為**：見 spec。
- **驗收**：
  - services/mcp 單元測試：`mytodo_get` 有內文／參數／連到建議、全空欄位省略、找不到、錯前綴；`inbox_advice_get` 完整欄位、缺欄位省略、失敗建議、找不到、錯前綴；輸出不含輸入快照文字（測試資料的快照放可辨識字串並斷言不出現）。
  - 工具清單測試：常駐與短暫清單含兩者，同事群組不含。
  - 契約測試（`GOWORK=off`）。