## Context

首次設定在 `GET /settings/api/config` 回傳 `source` 為 `template` 時出現：`setSimpleMode(true)` 只顯示 Bot token、管理員 ID、家用群組 ID 三個欄位與「進階設定」（`#simple-setup`）。`collect()` 在簡易模式下合成 `allowed`：以群組 ID 為鍵、管理員 ID 為使用者；群組 ID 空白時 `allowed` 為空，驗證會失敗（`ChatConfig::validate` 要求 `allowed` 非空且含 `group_id`、管理員在某個使用者清單中）。

沒有設定時 process 處於設定模式（`RuntimeMode::Setup`），只有設定 listener，沒有 Telegram 收訊。完整 runtime 執行時，bot 以長輪詢呼叫 `getUpdates`；這時另一個 `getUpdates` 請求會讓 Telegram 以 409 結束其中一方，打斷 bot 收訊。

主場可以是私訊：`classify_group_preflight` 已處理私訊（見 `private-chat-task-topics` 規格），私訊的 chat id 等於使用者 id。

`src/chat/telegram.rs` 有 `telegram_method_url(api_url, token, method)` 可組 Bot API 網址。`reqwest` 已是相依。

## Design Source

- 來源：`docs/design/mockups/ComboSetup.dc.html`（2026-11-07 匯出），規則見 `docs/design/console.md` 第 3 節
- 快取：`.spectra/design-cache/console-setup-detect/`

| 項目 | 值 |
|---|---|
| 版面 | 置中，`max-width: 620px`，`padding: 40px 16px 56px`，`gap: 20px` |
| 步驟卡片 | 底 `#FFFFFF`，框 `#E4E4E7`，圓角 12px，`padding: 20px 22px`，`gap: 12px`；標題 16px／600 |
| 步驟編號 | 24px 圓形，12px 白字；未完成底 `#18181B`，完成底 `#15803D` 顯示 ✓，不可操作底 `#A1A1AA`、整張卡片 `opacity: 0.55` |
| 偵測結果 | `fieldset` 左縮 36px，`gap: 6px`；每個選項 `padding: 10px 12px`，圓角 8px，選取框 `#18181B` |
| Token 提示 | 12px；格式錯誤 `#B42318`，格式正確 `#15803D`，未輸入 `#52525B` |
| 完成畫面 | 標題 24px／600，內文 `#3F3F46`、`line-height: 1.8` |

顏色必須用 `tokens.css` 的 token；轉圈動畫包在 `prefers-reduced-motion: no-preference` 內。

## Goals / Non-Goals

**Goals:**

- 新使用者不用自己查 ID 就能完成設定
- 偵測失敗時有清楚的下一步，且可改手動填寫
- 偵測不會打斷正在執行的 bot，也不會把使用者的訊息標成已處理

**Non-Goals:**

- 不改既有設定的設定頁
- 不支援 webhook 模式的 bot（偵測時回報需先移除 webhook）
- 不偵測話題（主場話題 ID 之後在設定頁調整）
- 不自動把 bot 設為群組管理員或開啟話題

## Decisions

### 偵測只在設定模式開放

`POST /settings/api/setup/detect` 在 runtime 狀態為 running 時回 409 與「bot 正在執行，偵測只在首次設定時可用」。這避免與 bot 的長輪詢搶 `getUpdates`。

### getUpdates 不帶 offset

呼叫 `getUpdates` 時帶 `limit=100`、`timeout=0`、`allowed_updates=["message"]`，不帶 `offset`。Telegram 只有在下一次帶 offset 呼叫時才確認更新，所以這些訊息仍會保留給啟動後的 bot。先呼叫 `getMe` 驗證 token，取得 bot 名稱。

### 偵測結果的形狀

依 `chat.id` 去重，保留最新一則；排除 `channel`；依時間由新到舊排序。每筆：`chat_id`、`kind`（`private`、`group`、`supergroup`）、`title`（私訊用對方名稱）、`from_id`、`from_name`、`last_at`（ISO 8601）。

選擇後的填值：

| 選擇 | 管理員 ID | 家用群組 ID |
|---|---|---|
| 私訊 | `from_id` | 留空（主場為私訊） |
| 群組 | 傳訊者的 `from_id` | `chat_id` |

### 家用群組留空時以私訊為主場

簡易模式送出時，家用群組 ID 空白就以管理員 ID 作為 `group_id`，`allowed` 以該 ID 為鍵、管理員為使用者。符合既有驗證，也和私訊主場的行為一致。

### Token 的處理

請求 body 帶 `token`。值為 `SECRET_MASK` 時改用已儲存的 token（若有）。token 不寫入 log，也不出現在錯誤訊息或回應中。格式先以 `^\d{6,}:[A-Za-z0-9_-]{20,}$` 檢查。

### 錯誤對應

| 情況 | 回應 |
|---|---|
| runtime 執行中 | 409，`bot 正在執行，偵測只在首次設定時可用` |
| token 格式錯誤 | 400，`Bot token 格式不正確` |
| `getMe` 回 401 | 400，`Bot token 無效，請到 @BotFather 確認` |
| `getUpdates` 回 409（已設定 webhook） | 400，`這個 bot 設定了 webhook，請先移除 webhook 再偵測` |
| 逾時或網路錯誤 | 502，`連不到 Telegram，請檢查網路後再試` |
| 成功但沒有訊息 | 200，`chats: []` |

對 Telegram 的請求逾時 10 秒。

### 可測試的 Telegram 呼叫

偵測邏輯放在接受 `api_url` 的函式（例如 `detect_chats(client, api_url, token)`），handler 傳入正式網址。Rust 測試以本機 mock 伺服器提供 `getMe`、`getUpdates` 回應，不連外網。

### 首次設定畫面

保留 `f-chat.token`、`f-chat.admin_id`、`f-chat.group_id` 三個輸入元素與 `id`，`collect()` 只改群組留空的處理。步驟 2 在 token 格式正確前不可操作。偵測結果以 radio 呈現；選擇後兩個 ID 欄位顯示為唯讀並填好；「我想手動填寫」切換為可編輯。「儲存並啟動」走既有的儲存與套用流程，首次設定不顯示套用確認框；成功後顯示完成畫面，「前往總覽」使用既有重新連線網址。「進階設定」保留在頁尾。

## Implementation Contract

**介面**

```json
POST /settings/api/setup/detect
{ "token": "123456789:AA..." }
→ 200 { "ok": true, "bot": { "username": "my_bot" },
        "chats": [ { "chat_id": -100200300, "kind": "supergroup", "title": "家",
                     "from_id": 10000001, "from_name": "Power", "last_at": "2026-11-08T05:00:00Z" } ] }
```

**行為**

| 操作 | 結果 |
|---|---|
| 貼上格式錯誤的 token | 提示格式錯誤，步驟 2 不可操作 |
| 偵測沒有結果 | 顯示「還沒收到任何訊息…再按一次偵測」 |
| 選群組 | 管理員 ID 與家用群組 ID 自動填入並唯讀 |
| 儲存並啟動成功 | 顯示完成畫面與在主場傳訊息的提示 |

**驗收**

- `cargo fmt --check`、`cargo test`、`cargo clippy --all-targets`、`node scripts/test-control-panel.cjs`
- Rust 測試涵蓋錯誤對應表每一列與去重、排序、排除 channel，且斷言回應與 log 不含 token
- 瀏覽器測試以 mock 涵蓋 token 格式、偵測成功與空結果、選私訊與群組的填值、手動填寫、群組留空時 `allowed` 的合成
- 真實驗收只用 repo 外的暫存資料庫實例，以使用者提供的測試 bot token 驗證；若沒有測試 token，只驗證格式錯誤與錯誤 token 的回應，不使用正式 bot 的 token

**範圍**

- 包含：偵測接口、首次設定畫面、群組留空處理、測試與文件。
- 不包含：Non-Goals。

## Risks / Trade-offs

- [使用者把正在執行的 bot token 貼進另一份首次設定] → 只能在該 process 的設定模式呼叫；另一台機器上的 bot 仍可能被 409 打斷，於提示文字說明偵測時暫時不要讓這個 bot 在別處執行
- [Telegram 只保留約 24 小時的未確認更新] → 空結果提示請使用者再傳一次訊息
- [token 外洩到 log] → 不記錄 token，測試斷言 log 輸出不含 token
