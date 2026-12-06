## Why

擁有者 2026-12-06 決定（grill-me B-Q4–Q7，原型 `dist/proto/advice-send.html`）：建議有待釐清問題、而擁有者一段時間沒處理時，助理以擁有者的帳號在擁有者勾選的聊天代問一題，先把需要的資訊問回來。這是比代發更高風險的實驗功能，預設關閉，並有嚴格的內容檢查、次數與頻率上限、自動停止條件。依賴 `advice-send` 的發送能力與 `inbox_advice_outbound` 紀錄。

## What Changes

- **新增設定**：
  - `features.advice_auto_ask`（預設 false）。
  - 收件匣白名單每一項加 `allow_auto_ask`（預設 false）。只有功能開啟、而且該聊天有勾選時才會自動詢問。
- **觸發條件**：
  - 建議已送出、開啟中、類型是待辦（`action`），而且有待釐清問題。
  - 對方不是機器人。
  - 建議送出（或最近一次被重新評估更新）超過 10 分鐘，期間擁有者沒有處理過這張卡片，也沒在該聊天發言（助理代發的不算）。
  - 這張卡片的目前內容還沒嘗試過。
  - 沒有超過上限。
- **產生問題**：
  - 開一個新的隔離分析 session（沒有工具、沒有 MCP），只放這則建議自己的輸入訊息，請它直接產生一句簡短提問。
  - 安全審查後決定不傳入分析寫的待釐清問題，因為那份分析看過其他聊天的摘要。
  - 系統再做硬性檢查：NFKC 正規化，120 字以內，只允許中文、全形標點、空白和少量英文字母，不能有連續 3 個以上的中文數字，恰好一個問號在結尾。這樣網址、`@`、數字、隱藏字元都會被擋下。
  - 通過後在開頭加「（助理代問）」，以擁有者帳號回覆對方最後一則訊息送出。
- **不重試、不循環**：
  - 每張卡片依內容指紋只嘗試一次。不論送出、檢查不合格、還是發送失敗，都算嘗試過。
  - 只有對方的新訊息讓卡片被重新評估、內容改變後，才會再取得一次機會。
  - 每張卡片最多自動送出 3 次。
- **上限**：
  - 每天（台灣時區）最多 50 則。
  - 每個聊天每小時最多 6 則。
  - 任兩則自動訊息至少間隔 60 秒。
  - 數字寫死在程式裡。
- **自動停止**：
  - 發送遇到 `FLOOD_WAIT` 或 `PEER_FLOOD` 時，把 `features.advice_auto_ask` 設為 false，並立刻通知擁有者。
- **代發的訊息不算擁有者本人回覆**：
  - outbound 紀錄的自動訊息 id，在收件匣擷取時不視為擁有者發言。
  - 所以不會觸發重新評估，也不會被當成擁有者接手。
- **通知**：
  - 每小時彙整一則到主話題，列出這一小時代問的內容與今天的累計數，附「暫停自動詢問」按鈕。按鈕會關掉功能，只接受擁有者本人按。
  - 檢查不合格、或因限流自動停止時，立刻通知（各一次）。
- **畫面**：
  - 卡片顯示「已代問 n/3」。
  - 討論紀錄顯示「助理代問」。
  - 設定頁有開關與紅色警示。
  - 白名單每列有「允許自動詢問」，功能關閉時呈灰色。

## Non-Goals

- 自動回答對方的問題、自動送回覆草稿。
- 每張卡片的停止按鈕（擁有者選擇只保留全部停）。
- 可調整的上限數字。
- 實機驗證 Telegram 限流（擁有者明令禁止，測試一律用假的 user client 與注入錯誤）。

## Capabilities

### New Capabilities

- `advice-auto-ask`：自動詢問的設定、觸發、產生與檢查、上限、停止、通知與畫面。

### Modified Capabilities

(none)

## Impact

- Affected specs: advice-auto-ask（新）
- Affected code: domain/settings（features、whitelist entry）, domain/inbox（auto-ask 規則、問題檢查）, cmd/rdbms/migrate/files（新欄位）, database/repository, services/inbox（排程與擷取排除）, services/agent（隔離 turn 重寫）, services/telegram（彙整通知與按鈕回呼）, controllers/inbox, views/js/inbox, views/js/settings, views/mini, scripts/test-views.cjs, scripts/test-mini.cjs, contract-tests, AGENTS.md, CHANGELOG.md
