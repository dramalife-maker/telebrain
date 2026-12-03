## Why

擁有者回報：設定 → 聊天的「主場話題 ID」只是一個數字欄位，使用者不知道自己家用群組裡各話題的 ID。擁有者要「偵測」的方式，而且家用群組底下可能有多個話題，要讓使用者從清單單選。

## What Changes

- telebrain 記下家用群組（`chat.group_id`）裡、允許的使用者傳來的訊息所在的話題：話題 ID、話題名稱（Telegram 訊息帶有話題建立訊息時取得）、最後看到的時間。只記在記憶體，重啟後清空；不記訊息內容；即使該話題不在允許清單內也照記（只記 ID 與名稱，不處理訊息）。
- 新增 `GET /settings/api/chat/home-threads`：回傳上述話題清單，另加上 sessions 紀錄裡家用群組已有的話題（只有 ID）。
- 設定 → 聊天的「主場話題 ID」旁新增「選擇」按鈕，開啟對話框：單選清單列出「不使用話題」與偵測到的話題（有名稱顯示名稱與 ID，沒有名稱顯示「話題 <ID>」），目前設定的話題預設選中；對話框開著時每 2 秒重抓清單，並提示「看不到想要的話題？到那個話題傳一則訊息（或 @bot），清單會自動出現」。按「使用」把選到的 ID 填進欄位，仍要按「儲存並套用」才生效。

## Non-Goals

- 不用個人帳號（user client）去列出群組的全部話題；家用群組可能是與 bot 的私訊話題，該方式不一定可用。
- 不新增 Telegram 指令。
- 不持久化偵測到的話題。

## Capabilities

### New Capabilities

- `home-thread-picker`: 家用群組話題的偵測紀錄、話題清單 API、設定頁的話題單選對話框。

### Modified Capabilities

（無）

## Impact

- 影響程式：services/telegram 的 dispatcher（收到家用群組訊息時記錄話題，需在話題允許清單過濾之前）、新的記憶體話題紀錄元件、controllers/settings 與 routers（新 API）、讀 sessions 的既有 repository、views/index.html 與 views/js/settings（選擇按鈕與對話框）、scripts/test-views.cjs、Go 單元測試。
- 資料庫：不改。
