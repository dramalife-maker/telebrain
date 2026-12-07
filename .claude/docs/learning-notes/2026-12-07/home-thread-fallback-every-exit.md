# 家用群組沒指定話題的目的地，要在每個出口用同一個解析

- 日期：2026-12-07
- 類型：bug

## 發生什麼

存在家用群組、話題是 NULL 或 0 的排程，執行時直接照資料列送，結果都落在 General，沒有送到 `chat.home_thread_id`。

修正 schedule-home-thread-fallback 時，design 只列了 `services/scheduler`。不過 followup 另外有兩條路徑也用資料列的話題：

- `CompleteFollowup`：把結果排進 relay，並通知主對話。
- `ListPendingNotices`：決定哪個對話拿到結果。

如果只改排程器，排程送到主場話題了，回覆卻還排在「群組、無話題」那一格，沒有人會取走；主場話題的助理也拿不到結果。

## 規則

- 同一個目的地的解析放在 domain（`schedule.ResolveThread`），每次用到時讀當下已存的設定，不回填資料列。
- 一次執行開頭解析一次，把結果寫進記憶體裡那份 row；訊息、檔案、prompt、relay 回覆鍵、錯過／失敗／放棄通知都用同一個值。
- 改目的地規則時，`grep` 所有讀 `MessageThreadID` 的地方（排程器、followup command／query、relay），不要只看 design 列的檔。
- 0 和 NULL 都代表「沒有話題」：寫入時一律存成 NULL，比對允許清單時兩者視為相同。
