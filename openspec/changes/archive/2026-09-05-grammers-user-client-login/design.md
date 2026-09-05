## Context

`user-client-inbox-secretary` 已落地設定頁登入 API、`LoginBackend` trait、mock 測試與 session 檔閘門；正式預設仍是 `UnimplementedLoginBackend`。運算子在設定頁登入會收到 stub 錯誤。既定決策為採用 Rust `grammers`。較新的 grammers 以 `Client` + `SenderPool` + `SqliteSession` 管理授權，登入步驟為 `request_login_code` → `sign_in` →（可選）`check_password`。

## Goals / Non-Goals

**Goals:**

- 正式環境可用設定頁完成真實 Telegram user 登入（含 2FA）
- Session 可重開，且通過既有 `inbox_active`／connected 狀態語意
- 測試仍可注入 mock，不依賴外網 Telegram

**Non-Goals:**

- 本 change 不做 MTProto 長駐收訊／inbox JSONL 擷取 runtime（仍由既有 stub／後續 change）
- 不改 bot token 登入、不支援本 change 內「註冊新帳號」（SignUpRequired 僅回錯誤提示）
- 不把 api_hash／session 明文回傳設定 API
- 不遷移歷史 mock session 檔（若存在則視為無效，需重登）

## Decisions

### 正式後端採 grammers-client（含 session／mtsender）

採用 crates.io 上的 `grammers-client` 與配套 session／sender 相依；在 `GrammersLoginBackend` 內封裝 `Client`、登入 token 與（2FA 時）password token。拒絕改用 TDLib／Python telethon 綁定（與專案純 Rust 約束不符）。

### Session 以 FileBackedSession（JSON）落在 data_dir 固定路徑

路徑約定：與既有 `session_file_path` 同目錄策略對齊，檔名 `telegram_user.session`。因 grammers 預設 `SqliteSession`（libsql）與專案 sqlx（libsqlite3-sys）在 Windows 連結衝突，正式後端改以實作 grammers `Session` trait 的 `FileBackedSession`（記憶體狀態＋魔數前綴 JSON）持久化；仍可被後續 user-client 以同一格式重開。`inbox_active`／status 以「檔存在且為 telebrain grammers session 魔數」判定。舊 mock 純文字 blob 視為無效。

### 登入狀態機跨 HTTP 請求保持後端實例

維持現有 `pending_user_login`：同一輪 `start`→`code`→`password` 共用一個 `Box<dyn LoginBackend>`。Grammers 後端在 `request_code` 時建立 `SenderPool` runner（背景 task）並保存 login token；`submit_code`／`submit_password` 使用同一 client。登入完成或失敗清理時 abort／drop runner。

### 預設工廠改 grammers；mock 僅測試注入

`default_login_backend_factory` 回傳 `GrammersLoginBackend`。單元測試與設定 API 測試繼續注入 `MockLoginBackend`。不在 CI 打真實 Telegram。

### 錯誤對應成中文可讀訊息

將 `SignInError::InvalidCode`、`PasswordRequired`（流程內）、`SignUpRequired`、網路／API 錯誤對應為設定 API 既有 `{ ok: false, error: "..." }` 字串；不洩漏 stack／session 內容。

## Implementation Contract

- **Behavior**:
  - 運算子在設定頁填 api_id／api_hash／phone → 收到簡訊驗證碼 → 送碼（必要時 2FA）→ UI 顯示已連線；本機出現可被後續 user-client 重開的 session。
  - 無有效 session 時 inbox 仍關閉；bot／brain 不變。
- **Interface / data shape**:
  - 既有 REST：`POST /settings/api/user-client/{start,code,password}`、`GET .../status`；成功／步驟欄位語意不變（`need_code`／`need_password`／`authorized`／`connected`）。
  - `LoginBackend` 仍滿足三步登入；session 落地與 `user_client_configured=true` 在授權成功路徑執行。
  - Cargo 新增 grammers 相關依賴。
- **Failure modes**:
  - 無效驗證碼、需先官方 App 註冊、API 憑證錯誤、網路失敗 → HTTP 4xx／JSON error 字串；不寫假 session、不設 configured。
  - 登入中途放棄：pending 清除；不留半套授權當「已連線」。
- **Acceptance criteria**:
  - 單元／整合：mock 路徑回歸；grammers 後端以可替換的網路層或契約測試覆蓋狀態轉換（至少 PasswordRequired 分支與錯誤對應）；`default_login_backend_factory` 非 Unimplemented。
  - 手動：真實帳號走完設定頁登入後 status `connected=true` 且 API 無 session 明文。
- **Scope in**: grammers 登入、session 持久化、預設工廠、gate／status 對齊、錯誤訊息。
- **Scope out**: MTProto update 擷取、digest 模型、recent-dialogs 真實列表（可另 change）。

## Risks / Trade-offs

- [grammers API／session 格式隨版本變動] → 隔離在 `src/telegram_user/`，依賴鎖版
- [登入期間需維持 SenderPool runner] → pending 生命週期明確 drop；避免洩漏 task
- [舊 mock session 檔不相容] → Non-Goal：要求重登；gate 以「可開且已授權」為準
- [無法在 CI 真實登入] → mock＋契約測試；真實煙測手冊化

## Migration Plan

1. 合併後升級並重啟 telebrain。
2. 運算子至設定頁 Inbox 重新登入 user client。
3. 若曾寫入 mock session 檔，刪除後重登。
Rollback：還原預設工廠為 stub／上一版 binary；inbox 回到關閉。

## Open Questions

- Session 檔名最終用 `telegram_user.session` 直接當 SqliteSession 路徑，或改副檔名 `.sqlite`（實作時依 grammers `SqliteSession::open` 行為定案，並同步 gate）。
