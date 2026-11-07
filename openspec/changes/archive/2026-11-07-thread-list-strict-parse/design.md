## Context

`chat.allowed.*.thread_ids` 的語意（見 `chat-allowlist` 規格）：省略表示不限制話題，有清單時只放行清單內的話題，`null` 代表 General 主話題。

前端流程：`collectAllowed` 用 `parseThreadList` 組出設定，`collect()` 同時用於送出與 `settingsDirty()` 的比較。`runSettingsAction` 在有未儲存編輯時才呼叫 `persistSettings`，所以無效輸入必須讓 `settingsDirty()` 為 true，否則「套用並重啟」會略過檢查。

允許清單的欄位沒有 `id`，`showFieldErrors` 依 `f-<field>` 查找，無法標到這些列。`clearFieldErrors` 清除 `form` 內所有 `.validation-error` 與 `.invalid`。

後端 `Option<Vec<Option<i64>>>`：字串會讓 JSON 解析失敗，空清單與字面 `1` 由 `ChatAccess` 驗證拒絕。

## Goals / Non-Goals

**Goals:**

- 無效輸入無法存檔，且錯誤顯示在該列欄位上
- 只有字面 `null` 會允許 General

**Non-Goals:**

- 不改後端驗證或 `thread_ids` 語意
- 不改 `parseIdList`（它丟棄無效片段，結果是收窄而不是放寬）
- 不處理已經存進資料庫的資料；舊資料中的 `null` 無法分辨是否出於誤輸入，由操作者自行檢查
- 不調整話題 ID 欄位的版面或文案以外的設定頁結構

## Decisions

### 字面 null 才代表 General

`parseThreadList` 逐片段處理：`trim` 後空字串略過，`null` 轉為 `null`，符合 `^-?\d+$` 轉為數字，其餘保留原字串。比對區分大小寫。全部欄位空白時回傳 `null`，表示省略 `thread_ids`。

替代方案：結尾逗號也視為錯誤。較嚴格，但多打逗號的意圖很明確，略過不會放寬權限。

### 無效片段保留到送出前攔下

回傳值保留無效字串，例如 `['12a', 34]`。這樣 `settingsDirty()` 為 true，「套用並重啟」一定會走 `persistSettings`。

替代方案：`collect()` 直接丟例外。`collect()` 也用於未儲存比較，會在每次輸入時中斷。

### 送出前檢查話題 ID 欄位

`chat.js` 新增 `validateThreadInputs()`，回傳是否全部有效。清單含字串或解析後為空清單（例如只輸入 `,`）都算無效。`persistSettings` 在 `collect()` 之前呼叫，失敗時回傳 false，不送 `PUT`。

### 共用欄位錯誤標記

從 `showFieldErrors` 抽出 `markFieldError(input, errorId, message)`，`validateThreadInputs` 共用，錯誤節點沿用 `.validation-error`，`clearFieldErrors` 不用改。列欄位沒有 `id`，`errorId` 使用 `error-threads-<列序>`。

## Implementation Contract

**行為**

| 輸入 | `parseThreadList` | 存檔 |
|---|---|---|
| 空白 | `null` | 省略 `thread_ids` |
| `null` | `[null]` | `[null]` |
| `null, 42` | `[null, 42]` | `[null, 42]` |
| `34,` | `[34]` | `[34]` |
| `12a, 34` | `['12a', 34]` | 擋下 |
| `1.5` | `['1.5']` | 擋下 |
| `NULL` | `['NULL']` | 擋下 |
| `,` | `[]` | 擋下 |

**失敗模式**

- 擋下時：`showSection('chat')`，錯誤訊息「話題 ID 只能是整數或 null，以逗號分隔」顯示在欄位列下方，欄位帶 `aria-invalid="true"` 並取得焦點，不送 `PUT`，「套用並重啟」不送 apply，輸入保留。
- 字面 `1`：維持由伺服器拒絕，行為不變。

**驗收**

- `node scripts/test-control-panel.cjs` 涵蓋上表
- `cargo test`、`cargo clippy --all-targets`
- 真實後端：debug 模式改 JS 後重新整理即生效，不重啟 telebrain；確認欄位錯誤出現且 `settings_pending_apply` 維持 false

**範圍**

- 包含：`parseThreadList`、話題 ID 送出前檢查、錯誤標記、瀏覽器測試。
- 不包含：Non-Goals 列出的項目；Rust 程式碼。

## Risks / Trade-offs

- [既有資料可能已含誤存的 `null`] → 本變更不處理，回報時提醒操作者檢查
- [`1.0`、`+5` 這類過去可解析的寫法改為被擋下] → 接受，話題 ID 是整數
- [超過 `Number.MAX_SAFE_INTEGER` 的數字失真] → 既有行為，不處理
