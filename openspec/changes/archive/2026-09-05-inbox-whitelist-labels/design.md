## Context

`inbox_whitelist` 現為 `(chat_id PK, kind)`；設定頁用逗號分隔 id。`chat_allowed` 已有可選 `label`。運算子要白名單也能標名稱。

## Goals / Non-Goals

**Goals:**

- 每筆白名單可選顯示名稱，往返 SQLite／設定 API／UI
- 從最近對話加入時以 title 預填名稱（可事後改）
- 收訊／mention 門檻仍只比對 `chat_id`

**Non-Goals:**

- 不改 bot `chat.allowed` 白名單
- 名稱不參與匹配、不做唯一約束
- 不自動從 Telegram 同步改名（僅挑選當下帶入／手填）

## Decisions

### 欄位與 Config 形狀

`inbox_whitelist.label TEXT`（NULL／空白＝無名稱）。記憶體改為 `InboxWhitelistEntry { chat_id: i64, label: Option<String> }`；`InboxConfig.dm_whitelist`／`group_whitelist` 改為 `Vec<InboxWhitelistEntry>`。`is_whitelisted` 只比對 `chat_id`。JSON：`[{ "chat_id": 111, "label": "小美" }]`；缺 `label` 或空字串視為無名稱。

### 設定頁列編輯

DM／群組各改為列編輯（chat id + 名稱），取代逗號字串。挑選 recent-dialog：寫入對應列並以 `title` 預填 label（無 title 則 label 空）。過濾「已在白名單」仍依 chat id。

### 遷移

`ensure_column(..., "label", "TEXT")`；舊列 label 為 NULL。無需改 kind／chat_id。

## Implementation Contract

- **Behavior**: 設定可存／見名稱；挑選帶 title；收訊行為與僅 id 時相同。
- **Interface**: DB `label`；API `inbox.dm_whitelist`／`group_whitelist` 為物件陣列；`InboxWhitelistEntry`。
- **Failure modes**: 空白 label → NULL；重複 chat_id 同 kind 仍由 PK 約束（存檔前 UI／驗證去重或回錯，對齊現況 id 列表語意）。
- **Acceptance**: schema 有 label；往返含名稱；UI 測試／字串斷言；whitelist 單元測仍只依 id；recent pick 帶 title。
- **Scope in**: schema、Config、settings 讀寫／UI、whitelist 輔助、測試與規格。
- **Scope out**: 自動改名同步、bot allowlist、digest 文案強制用 label。
