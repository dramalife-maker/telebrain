## 1. Config：`chat.home_thread_id`

- [x] 1.1 新增失敗測試：home_thread_id configuration validation — 字面 `1` 載入失敗；省略／`null`／非 1 整數成功。驗證：紅燈測試先失敗。
- [x] 1.2 實作設定欄位：`chat.home_thread_id`（`ChatConfig.home_thread_id: Option<i64>`、禁止字面 1）使 1.1 轉綠；對應 Optional home_thread_id selects the operator home thread。驗證：`cargo test` 相關 config 測試通過。

## 2. 主場判定 helper

- [x] 2.1 新增失敗測試鎖住 Main-chat classification follows operator home for group_id 真值表（有／無 home × group／非 group × None／home／其他 thread）。驗證：紅燈。
- [x] 2.2 實作主場判定 helper（設計決策「主場判定 helper」），供 Brain／hello 共用。驗證：2.1 轉綠。

## 3. Hello 目標

- [x] 3.1 新增失敗測試或可測 seam：Startup hello is delivered to the operator home key（有 home 時 thread 為 home 字串；無 home 時 `None`）。驗證：紅燈。
- [x] 3.2 實作 hello 目標改走 operator home（設計決策「hello 目標」）；preflight 維持不變。驗證：3.1 轉綠；單元確認未改 preflight 呼叫對象。

## 4. Brain main-only 路徑

- [x] 4.1 新增／調整失敗測試：New main-chat sessions receive the memory list after briefing、Successful add notifies a live main-chat session when present — 設 home 時只打 `(group_id, home)`，`(group_id, None)` 不打。驗證：紅燈。
- [x] 4.2 新增／調整失敗測試：Main-chat session is summarized before TTL or reset close、Fresh main-chat sessions receive the stored summary after briefing、User can force-reload the brain session via slash command 的 main-chat summary 分支 — 設 home 時僅 home key 摘要。驗證：紅燈。
- [x] 4.3 實作 main-only 路徑一律改吃 helper（briefing／memory／notify／TTL／`/reset` 摘要），對應 Each chat/thread maps to exactly one session 下 home 為獨立 key。驗證：4.1、4.2 轉綠；`cargo test` 通過。

## 5. 文件

- [x] 5.1 `config.example.yaml` 與 `README.md` 說明 `home_thread_id` 用途與「僅在沒有 None 主場時設定」；註明不遷移舊 `(group_id, None)` session。驗證：內容審查對齊 design Non-Goals／Migration。
