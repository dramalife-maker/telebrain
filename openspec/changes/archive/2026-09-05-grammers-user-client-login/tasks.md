<!--
tdd: true — 先寫失敗測試再實作。
-->

## 1. 依賴與 Grammers 登入後端

- [x] 1.1 依 Decision「正式後端採 grammers-client（含 session／mtsender）」與 Requirement「Production login uses grammers MTProto」：加入 grammers 相關 Cargo 依賴並提供 `GrammersLoginBackend`，能對 trait 完成 request_code → submit_code（→ submit_password）狀態機；驗證：單元測試涵蓋 Default factory is not the unimplemented stub（工廠型別／行為非 stub）、Invalid login code surfaces a clear error、2FA／PasswordRequired 分支（可用 mock 網路或可替換驅動，不打真實 Telegram）
- [x] 1.2 依 Decision「錯誤對應成中文可讀訊息」與 Scenario「Unregistered phone is rejected without signup」：SignUpRequired／InvalidCode／網路失敗對應可讀中文 error，不寫 session、不設 connected；驗證：對應單元測試斷言錯誤字串與未授權

## 2. Session 落地與閘門

- [x] 2.1 依 Decision「Session 以 SqliteSession 落在 data_dir 固定路徑」與 Requirement「User-client session file is grammers-reopenable」：授權成功後 session 以 grammers 可重開形式寫入約定路徑；handlers 成功路徑設 `user_client_configured` 且 status `connected`；驗證：Successful grammers login marks connected、Successful login persists session、Reopen after restart without new code（同路徑再開 client／is_authorized 或同等斷言）
- [x] 2.2 依 Scenario「Mock blob is not a valid production session」：僅有舊 mock session 位元組時，production connected／inbox_active 不視為有效；驗證：對應單元測試

## 3. 預設工廠與設定頁路徑

- [x] 3.1 依 Decision「預設工廠改 grammers；mock 僅測試注入」與 Decision「登入狀態機跨 HTTP 請求保持後端實例」：`default_login_backend_factory` 回傳 grammers；`pending_user_login` 跨 start／code／password 共用同一後端實例與 runner 生命週期；驗證：Default factory is not the unimplemented stub；既有 mock 注入的 settings API 測試（Successful login persists session／2FA required）仍通過
- [x] 3.2 依 Requirement「Desktop settings can complete user-client login」：設定頁既有 UI／API 契約不變（步驟字串、不回傳 session 明文）；驗證：Connected status without session echo 相關測試；手動煙測真實帳號登入（可記於任務完成說明）

## 4. 回歸

- [x] 4.1 全庫測試通過；驗證：`cargo test --lib`（若 binary 檔被占用則先停 telebrain 再跑完整 `cargo test`）
