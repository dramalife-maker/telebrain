## 1. 資料與狀態

- [x] 1.1 符合「Advice delivery and dismissal times」：`inbox_advice_batches` 新增 `resolved_at`、再判斷水位與再判斷嘗試欄位（migration 冪等，既有 sent 列的水位以 snapshot 最高 message id 回填）；略過／復原對已結束建議回 HTTP 400。驗證：src/db/store.rs 與 src/inbox/advice_store.rs 新增 migration、回填、略過拒絕測試，`cargo test` 全過。

## 2. 再判斷

- [x] 2.1 [after: 1.1] 符合「Re-evaluation of sent Advice after operator replies」：每輪主動建議找出水位之後有運營者 outbound 的已送出建議（同 chat＋thread、未略過、未結束、白名單內、24 小時內），每輪最多 3 則，以隔離分析 session 回傳 resolved／update；update 就地改寫結果、resolved 寫 `resolved_at`；寫入時若已略過則丟棄結果；每個水位最多 3 次嘗試、間隔 10 分鐘，耗盡後保留原內容並推進水位；不取得新紀錄的來源所有權。驗證：src/inbox/advice.rs 測試涵蓋 spec 各 scenario（結束、改寫、其他話題不觸發、已略過不呼叫、分析中略過、只有 inbound 不觸發、失敗上限），`cargo test` 全過。

## 3. 主場通知與對外介面

- [x] 3.1 [after: 2.1] 符合「Home notification follows re-evaluated Advice」：結果寫入後以 ChatAdapter 編輯原主場通知（不另發、不刪除），update 用初次送出的格式，resolved 改為不含原內容的結束短句並保留 Advice id 與來源；編輯失敗只記 log、不重試、不回滾，「內容未變」視為成功。驗證：以 mock ChatAdapter 的測試斷言編輯呼叫與文字內容，`cargo test` 全過。
- [x] 3.2 [after: 2.1] 符合「Resolved Advice leaves operator surfaces」、「Inbox listing API」與「Direct replies restore discussion context」：`GET /api/inbox` 與 pending_count 排除已結束建議並回傳改寫後內容、保留原 `sent_at`；直接回覆比對到已結束建議時走一般處理，比對到已改寫建議時附上新內容。驗證：src/settings/tests.rs 與 src/brain.rs 新增對應測試，`cargo test` 全過、`node scripts/test-control-panel.cjs` 全過。