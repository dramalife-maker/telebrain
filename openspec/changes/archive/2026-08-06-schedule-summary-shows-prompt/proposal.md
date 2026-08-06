## Why

排程的摘要格式（`_schedule_line()`，`src/telebrain/mcp/tools.py:495-512`）是 `schedule_add`、`schedule_list`、`schedule_edit` 三個工具共用的回覆內容，但它只印 id/狀態/sphere/kind/title/週期/下次觸發時間/目的地/agent 資訊，完全沒有印出 `prompt` 欄位。建立或修改排程後，agent（或代為驗證的另一個 agent）看不到這個排程實際要送出什麼內容，只能看到「有這麼一筆排程存在」，無法確認排得對不對、也無法在不重新讀資料庫的情況下試跑驗證。

## What Changes

- `_schedule_line()` 的輸出加上 `prompt` 內容。
- `schedule_add`／`schedule_edit`（單筆確認訊息）顯示**完整未截斷**的 `prompt`，因為使用者剛設定完，需要逐字確認排對了。
- `schedule_list()`（列出所有排程）顯示**截斷**的 `prompt`（超過 60 字元截斷並加上刪節號），避免排程一多整則訊息洗版；截斷規則與現有 `_fit()`（`brain.py:365-368`）等既有截斷慣例一致（超過長度時尾端接刪節號）。

## Non-Goals

- 不改變 `prompt` 欄位本身的儲存或驗證邏輯（`schedule_add`/`schedule_edit` 既有的必填/trim 檢查不變）。
- 不新增查詢單一排程完整 `prompt` 的獨立工具——`schedule_add`/`schedule_edit` 的回覆已經給完整內容；`schedule_list` 的截斷版本只是給「掃過一輪有哪些排程」用，需要看完整內容時用 `schedule_edit`（不帶任何要改的參數以外的欄位）或直接查資料庫，不在本次範圍內新增額外工具。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `schedule-management`: 排程摘要（`_schedule_line()`）新增顯示 `prompt` 內容的規則，單筆確認訊息顯示完整內容、`schedule_list` 顯示截斷版本。

## Success Criteria

- 呼叫 `schedule_add` 建立一筆排程後，回覆文字包含該次建立時傳入的完整 `prompt` 內容。
- 呼叫 `schedule_edit` 修改（含只改 `prompt` 以外欄位）一筆排程後，回覆文字包含該排程目前的完整 `prompt` 內容。
- 呼叫 `schedule_list` 時，每一筆排程的摘要行包含該排程 `prompt` 的前 60 個字元；`prompt` 超過 60 字元時，摘要行以刪節號結尾；`prompt` 未超過 60 字元時，完整顯示、不加刪節號。

## Impact

- Affected code:
  - Modified: `src/telebrain/mcp/tools.py`（`_schedule_line()` 及其呼叫端 `schedule_add`/`schedule_list`/`schedule_edit`）
