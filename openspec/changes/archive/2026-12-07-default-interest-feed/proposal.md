## Why

擁有者 2026-12-07 想要一份「依興趣整理的動態」，參考的 brief 是：清楚直接、好掃讀、避免標題黨。這不適合放在心跳裡，因為心跳只在有狀況時才發言；所以改成一條預設排程，擁有者不要時可以自己暫停或刪除。

## What Changes

- **預設排程「興趣動態」**：每天 08:30（台灣時間）跑一次 agent 排程，發到主聊天。
  - 指令內容：
    - 先用長期記憶（`memory_list`／`memory_search`）了解擁有者的興趣與專案標籤。
    - 挑 3 到 5 個主題，用網路搜尋各找 1 則最近 24 小時的重要更新。
    - 每則一行重點附來源連結。
    - 語氣清楚直接、可以快速掃讀，不誇大、不用標題黨字眼。
    - 沒有值得看的就說「今天沒有值得看的動態」。
- **建立時機**：只建立一次。擁有者的主聊天設定完成（有目的地）後，啟動或套用設定時檢查並建立，新安裝與既有安裝都適用。
  - 用新的 app_settings 鍵 `state.schedule_interest_feed_seeded` 記錄已經建立過。擁有者已同意新增設定鍵。
  - 擁有者暫停或刪除之後，不會再自動建回來。
- 排程與其他排程一樣，可以在排程頁暫停、編輯、刪除。

## Non-Goals

- 內建新聞來源或 RSS。
- 讓擁有者在設定頁直接編輯興趣清單（興趣來自記憶）。
- 改變心跳。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `schedule-management`：新增「Default interest feed schedule」。

## Impact

- Affected specs: schedule-management
- Affected code: domain/settings（seeded 鍵）, application/schedule（建立預設排程）, services 啟動與套用設定流程, contract-tests, AGENTS.md, CHANGELOG.md
