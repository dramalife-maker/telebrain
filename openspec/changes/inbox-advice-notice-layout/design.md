## Context

建議通知由 `FormatInboxAdviceNotification` 組成純文字，經 `AdviceChat.SendInlineKeyboard`／`EditMessageText` 送出，兩者都不帶 `parse_mode`。按鈕由 `adviceKeyboardOf` 組成，不看類型。追蹤提醒已有 `track:nudge`、`track:close` 兩個回呼，由 `handleTracking` 處理並只限擁有者。記憶由 `SaveAdviceMemo` 存入，知會卡存完會一併略過。

排版與按鈕由擁有者於 2026-12-31 定案。

## Goals / Non-Goals

**Goals:**

- 手機通知預覽先看到事情，打開後先看到要做什麼。
- 三種類型各有合用的按鈕，和控制台、Mini App 一致。

**Non-Goals:**

- 已送出的舊通知不主動改寫；之後因更新而編輯時才變成新樣式。
- 追蹤提醒、催促草稿、進展回覆、自動詢問的訊息樣式不變。
- 沒有記憶草稿時不在 Telegram 撰寫記憶；要自己寫就到控制台或 Mini App。
- 加入待辦會把知會卡改成待辦卡，這條路徑只換按鈕，不改寫通知文字。
- 在控制台修改等誰、等什麼、期限後，不改寫通知文字。

## Decisions

### 通知以 HTML 送出，在 domain 組字並跳脫

通知文字以 Telegram HTML 組成，只用 `<b>` 和 `<pre>`；所有來自分析、聊天名稱的文字一律跳脫 `&`、`<`、`>`。長度以顯示的字元計算，先截斷再加標籤，所以標籤和跳脫序列不會被切斷。`telegram.Client` 新增帶 HTML 的送出與編輯；既有純文字方法不變，其他呼叫端不受影響。主場分流加在最前面的那一行是固定文字，沒有要跳脫的字元。

不用 Rich Message：它走另一個端點，現有的鍵盤與編輯流程都接在 `sendMessage`／`editMessageText` 上。

### 回覆草稿用等寬區塊

`<pre>` 點一下就能複製；引用樣式要長按選字。代價是字型不同，擁有者已接受。

### 依類型的按鈕

**Supersedes**: inbox-advice-memo / Telegram

| 類型 | 第一列 | 第二列 |
| --- | --- | --- |
| 一般 | 加入待辦（或已加入待辦） | 已處理、不需要 |
| 知會 | 記下來（有記憶草稿才有）、加入待辦（或已加入待辦） | 已處理、不需要 |
| 追蹤 | 催、結案 | 不需要 |

追蹤不放「加入待辦」：追蹤與待辦互斥，控制台也沒有。不放「再等」：它延後下一次提醒，剛收到通知時沒有作用。「結案」等於以已處理略過，所以不再放「已處理」。

類型與記憶草稿取自這次要顯示的內容，不取自重新評估前讀到的那一列，文字和按鈕才一致。

### 從 Telegram 記下來

**Supersedes**: inbox-advice-memo / Telegram 上的「記下來」、memo 預覽。

回呼 `advice:memo:<id>`。按下時存目前 `result_json` 裡的 `memo`，走 `SaveAdviceMemo`。通知先列出要記的內容，按之前看得到會存什麼。長期記憶會影響之後的對話，所以只限 `chat.admin_id`，不沿用一般建議按鈕的允許名單。

存完鍵盤換成一顆 `已記下 M-<id>`（`advice:saved:<id>`），按它只回覆「已記下」。存不進去（筆數已滿等）時跳出原因，鍵盤不變。

### 切換類型後更新通知

`SetAdviceKind` 成功後重讀建議，經既有的 `AdviceNotices.RewriteNotice` 改寫已送出的通知。編輯失敗只記 log，不影響切換。

## Implementation Contract

**行為**：見 spec delta 的版型與按鈕表。

**介面**：
- `telegram.Client.SendInlineKeyboardHTML`、`EditMessageHTML`：參數同純文字版本，`parse_mode` 為 `HTML`。
- `FormatInboxAdviceNotification`、`FormatResolvedAdviceNotice` 回傳 HTML；`maxLen` 限制顯示的字元數。
- 新回呼 `advice:memo:<id>`、`advice:saved:<id>`；既有回呼格式不變，舊通知上的按鈕繼續可用。
- `Buttons` 新增記下記憶的相依；沒有它時回覆「收件匣未在執行中」。

**失敗模式**：
- 非擁有者按「記下來」：回「只有擁有者可以操作這個按鈕」，不寫入，鍵盤不變。
- 建議已沒有記憶草稿：回「這則沒有要記的內容」，鍵盤換成目前狀態的鍵盤。
- 建議已略過、已結案：沿用既有回覆並移除鍵盤。

**驗收**：domain、services、application 的單元測試與契約測試；擁有者在正式環境實收三種通知。

**範圍**：在內為建議通知、已結束通知與其按鈕；不在內見 Non-Goals。

## Risks / Trade-offs

- [跳脫遺漏會讓 Telegram 拒收整則通知] → 所有動態文字經同一個組字函式，測試帶 `<`、`>`、`&` 的標題、來源、草稿與記憶。
- [HTML 標籤讓原始字串超過 4096，主場分流的那一行因此另送一則] → 只在內容接近上限時發生，內容不會遺失。
- [記下後在控制台還原卡片，通知會再出現「記下來」，再按會多一筆記憶] → 要擁有者自己還原又再按才會發生，可在情境頁刪除。
- [記憶草稿源自不受信任的訊息] → 只有擁有者按下才寫入，按之前內容已列在通知上。
