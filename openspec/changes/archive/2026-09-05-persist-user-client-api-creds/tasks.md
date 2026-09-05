<!--
tdd: true
-->

## 1. Schema 與 Config

- [x] 1.1 依 Decision「憑證進 app_settings（InboxConfig 擴充）」與 Requirement「SQLite stores inbox secretary and user-client settings」：schema／load／save 含 api_id 與 api_hash，往返成立；驗證：Schema present after connect、Round-trip user-client api credentials
- [x] 1.2 依 Decision「api_hash 走 SECRET_MASK；api_id 可明文回 GET」與 Requirement「User-client API credentials persist across restarts」：masked／keep_masked 對 api_hash 生效，status 不回 raw hash；驗證：Successful login stores api_id and api_hash（遮罩斷言）、單元測 masked keep

## 2. 登入寫入與設定頁

- [x] 2.1 依 Decision「寫入時機：授權成功」與 Requirement「Login success persists API credentials for reopen」：授權完成才寫入；未完成不寫；驗證：Authorized login writes credentials、Incomplete login does not persist credentials
- [x] 2.2 依 Decision「設定頁預填」與 Requirement「Settings page prefills stored user-client API credentials」：載入預填 api_id、遮罩 api_hash、開始登入可沿用原 hash；驗證：Prefill api_id after prior login、Masked api_hash keeps prior value on login start（頁面／API 測試）
- [x] 2.3 依 Scenario「Restart reopen does not require retyping credentials」：重載設定後 runtime／測試可讀出已存 api_id（與 hash）供 reopen；驗證：對應單元或整合斷言

## 3. 回歸

- [x] 3.1 全庫相關測試通過；驗證：`cargo test --lib`
