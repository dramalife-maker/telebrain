<!--
tdd: true — 先寫失敗測試再實作。
Depends on: grammers-user-client-login（可重開 session）落地後再 apply 本 change。
-->

## 1. Update 映射與擷取接線

- [x] 1.1 依 Decision「Update 映射集中在 telegram_user，寫入走既有 inbox 模組」與 Requirement「MTProto updates map into inbox records」：假 update（或同等 fixture）可映射為 `InboxRecord` 並經 whitelist／mention 門檻 append；驗證：Whitelisted DM update is appended、Group mention update is appended、Operator outbound is recorded、Bad update is skipped
- [x] 1.2 依 Decision「本人身份以授權 user 為準」與 Requirement「Capture is driven by the live user-client receive loop」：mention／outbound 判定使用 logged-in user id／username，不硬編碼 bot id；驗證：Receive loop respects empty whitelist、Receive loop uses existing append path

## 2. 長駐 runtime 與監督

- [x] 2.1 依 Decision「收訊 runtime 與 bot dispatcher 並行；以 session 為總開關」與 Requirement「Long-lived user client receives updates when session is valid」：有效 session 時 spawn 收訊、無 session 不 spawn、shutdown／apply abort；驗證：Valid session starts receive loop、No session skips receive loop、Shutdown stops receive loop（單元或整合可觀測旗標／task 生命週期）
- [x] 2.2 依 Decision「監督：暫時失敗重試，耗盡則停用並告警」與 Requirement「Session failure stops the receive loop after retries」：暫時失敗恢復不告警；耗盡停收訊、停用、主場告警、需重登；驗證：Transient failure recovers without alert、Exhausted retries disable and alert

## 3. 最近對話與應用接線

- [x] 3.1 依 Decision「Recent dialogs 由同一已授權 client 提供」與 Requirement「Connected settings can list recent dialogs from the user client」：connected 回真實列表形狀；disconnected 空列表；驗證：Connected lists dialogs、Disconnected returns empty dialogs
- [x] 3.2 依 Decision「依賴登入 change 的 session 格式」：收訊開啟路徑消費 login change 約定的 session 路徑／有效判定，不另發明格式；驗證：與 login 契約一致的單元斷言或整合煙測說明
- [x] 3.3 在應用啟動路徑掛上收訊 task（與 bot／digest 並行）；驗證：無 session 時既有 `cargo test --lib` 不受影響；有 session 時手動煙測「白名單收訊進 JSONL」與「設定頁挑最近對話」

## 4. 回歸

- [x] 4.1 全庫測試通過；驗證：`cargo test --lib`（完整 `cargo test` 在 binary 未被占用時）
