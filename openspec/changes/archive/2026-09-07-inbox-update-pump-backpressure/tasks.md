<!--
Each task: behavior/contract + verification. File paths are locators only.
tdd: true — 先寫失敗測試再實作。
-->

## 1. Pump／consumer 分離

- [x] 1.1 依 Decision「Pump 與 consumer 分離」與 Requirement「Update pump must not block on inbox persistence」：先寫失敗測試「Slow append does not stall the update pump」（Fake source + 可延遲的 consumer／閘門）；驗證：測試先紅
- [x] 1.2 實作泵浦 task（抽流＋映射＋送入有界 channel）與 consumer（`try_append_observed`）；驗證：1.1 轉綠；既有無 session／whitelist 測試仍過

## 2. 啟動順序與 Configuration 契約

- [x] 2.1 依 Decision「啟動順序：先泵浦，側載工作不擋抽流」與 Scenario「Dialog listing does not gate the first pumped messages」：`list_dialogs` 並行或延後，不阻擋第一批 pump；驗證：對應測試通過
- [x] 2.2 依 Decision「grammers `update_queue_limit` 契約：不在庫內靜默丟」與 Requirement「Catch-up must not silently drop updates in the grammers queue」：`UpdatesConfiguration` 為 `catch_up: true` 且 `update_queue_limit: None`；應用 channel 有界具名常數；驗證：單元／靜態斷言或測試讀到的配置契約成立，且程式中不存在「僅把 limit 設成 1000 當主修法」的路徑
- [x] 2.3 依 Decision「可觀測性」與 Scenario「Application queue pressure is observable」：channel 滿導致 pump 阻塞時打 warn；驗證：測試可觸發或 mock 斷言有 warn／計數鉤子

## 3. 回歸

- [x] 3.1 收訊 supervision、shutdown、capture 閘門行為不變；驗證：`cargo test --lib telegram_user::receive`（及必要的 inbox 相關測試）通過
