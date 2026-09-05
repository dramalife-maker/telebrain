## Context

grammers 重開 `SenderPool` 需要 `api_id`；再走驗證碼需要 `api_hash`。目前只存 session 檔與 `user_client_configured`，憑證只活在當次 HTTP 請求。設定系統已有 `SECRET_MASK`／`masked`／`keep_masked_secrets` 可複用在 `api_hash`。

## Goals / Non-Goals

**Goals:**

- 授權成功後持久化 `api_id` + `api_hash`
- GET 設定回填；`api_hash` 遮罩；不經 status 洩漏
- 重啟後可讀出憑證以 reopen／預填再登入

**Non-Goals:**

- 不改 session 檔格式、不實作長駐收訊（`grammers-inbox-receive`）
- 不強制持久化 phone／2FA 密碼（phone 可選預填，本 change 可不做）
- 不把憑證存進 session 檔本身（進 SQLite 設定列，與 bot token 同層管理）

## Decisions

### 憑證進 app_settings（InboxConfig 擴充）

新增 `inbox.user_client_api_id: Option<i32>`（或 `i32` 以 0＝未設）與 `inbox.user_client_api_hash: String`（空＝未設）。schema 加欄、load／save 往返。拒絕只寫旁路檔（與其他設定分裂）。

### api_hash 走 SECRET_MASK；api_id 可明文回 GET

`api_id` 非高敏、重開必用，GET 可回填數字。`api_hash` 比照 bot token：`masked()` 換成 `SECRET_MASK`，`keep_masked_secrets` 在 PUT／部分更新時保留原值。status API 不回 `api_hash`。

### 寫入時機：授權成功

在 `finish_user_client_authorized`（或同等）把當次 pending 登入使用的 api_id／api_hash 寫入設定並 `user_client_configured=true`。僅 `request_code` 成功但未完成授權則不持久化 hash（避免半套）。若實作上 pending 需暫存憑證直到授權完成，暫存在 `PendingUserLogin`，不先落 DB。

### 設定頁預填

載入 config 時填 `f-uc.api_id`；`api_hash` 若已設定則顯示遮罩或「已設定」並送出時帶 `SECRET_MASK` 以保留。開始登入時若欄位為遮罩則用 DB 原值。

## Implementation Contract

- **Behavior**: 完成一次真實／mock 登入後重啟（或重載設定），api_id 仍在；api_hash 無需重打即可再登或供 reopen 讀取。
- **Interface**: InboxConfig 新欄位；GET `/settings/api/config` 含遮罩後的 inbox 憑證；user-client status 仍無 raw hash／session。
- **Failure modes**: 遮罩誤當新 hash 寫入 → keep_masked 還原；未授權完成不寫憑證。
- **Acceptance**: Round-trip DB 測試；masked／keep 測試；登入成功後欄位有值；status 無 hash。
- **Scope in**: 持久化、遮罩、設定頁預填、授權成功寫入。
- **Scope out**: 收訊 runtime、phone 必存、改 session 格式。

## Risks / Trade-offs

- [api_hash 與 bot token 同庫] → 本機單使用者假設；權限與 DB 檔 ACL 不變
- [舊庫無欄] → ensure_column／schema 預設空

## Migration Plan

開庫加欄預設空；已登入使用者需再登一次以寫入憑證，其後重啟免重填。

## Open Questions

- 無。
