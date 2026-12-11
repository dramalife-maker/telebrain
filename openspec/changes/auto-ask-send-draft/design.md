## Context

- 現行自動詢問：services/inbox/autoask.go:170-199（MarkAutoAskAttempt → Writer.Write(InputSnapshot) 另寫一句 → LastQuestionLine → CheckAutoQuestion → AutoAskPrefix「（助理代問）」→ send）。
- 檢查：domain/inbox/advice_autoask_question.go:36-66（NFKC、1–120 字、不准數字、中文數字連續上限、拉丁字母上限、唯一問號在結尾、不准換行）。
- 前綴：domain/inbox/advice_autoask.go:21。上限：advice_autoask.go:11-15（每建議 3、每日 50、每聊天每小時 6、間隔 60 秒）。
- 草稿：分析結果 `reply_draft`（domain/inbox/advice_analysis.go:57），隨重新評估更新。
- 結案：重新評估可設 `resolved_at`（resolved_by reeval），結案的建議不列在 `GET /api/inbox`（inbox-http-api「Resolved advice is hidden」）。

## Decisions

### 送什麼

- 送該建議目前的 `reply_draft`（不再呼叫 Writer、不再取最後一行）；文字為「（助理代回）」＋ 草稿（草稿內的換行保留）。
- 記錄、上限、回覆對象（對方最新訊息）、送前重讀開關、`pending` 辨識都沿用現行。

### 檢查（新函式，取代 CheckAutoQuestion 在自動送出的用途）

- NFKC 正規化、去頭尾空白後：
  - 長度 1–500 字（rune）。
  - 至少一個「？」（半形 `?` 經正規化一併計入）。
  - 擋：
    - 網址：`https?://`、`www.`、`t.me/`、以及 `<字>.<頂級網域>/` 形式（如 `example.com`）。
    - `@` 後接英數或底線（帳號），以及 email 形式。
    - 數字計數制（2026-12-11 pm2 探測後改）：整則草稿阿拉伯數字總數 ≥5 擋（不論分隔；最多扣 2 個年月日日期或 HH:MM 時間）；中文數字連續 4 個以上、或與相鄰阿拉伯數字合併 ≥4 個擋；單一「一」不計入總量。
    - 網址／email：先去所有空白，`。．｡` 轉 `.`，`(at)`/`[at]`/` at `、`(dot)`/`[dot]`/` dot ` 視同 `@`、`.`。
    - 金額：幣別字樣（元、塊、萬、千、百萬、美元、美金、台幣、新台幣、日圓、日幣、人民幣、港幣、歐元、英鎊、圓、USD、NTD、NT、TWD、RMB、JPY、EUR、HKD、$、＄、¥、€、£）緊鄰阿拉伯或中文數字（可夾空白）擋；例外：副詞「萬一」「千萬」。
    - 已知擋不到：中文數字拆段寫、諧音；已知誤擋：數字多的草稿、日期區間、「一塊／兩塊」、含連續中文數字的成語。誤擋只造成不自動送、改通知擁有者。
    - 金額：`$`、`＄`、`NT`、`NTD`、`USD`、`US$`、`RMB`、`¥`、`元`、`塊` 等緊鄰數字（前或後，允許一個空白）。
  - 擋未填的佔位字樣（如 `[請填入…]`，reason `placeholder`）。
  - 允許：換行、英文、4 位以下的數字、年月日日期（`2026-12-11`、`2026/12/11` 不算長數字）。
- 不通過：記 `rejected`（reason code：`length`、`no_question`、`link`、`handle`、`long_number`、`money`），不送，立即通知擁有者一次「A-17 的草稿沒自動送：<原因>」；日誌不得含草稿文字。
- 正規表達式集中在一個函式，附表格測試（含全形偽裝字元）。

### 資格

- 取代「至少一個未回答的待釐清問題」為「有非空且含「？」的草稿」；其餘條件（類型 action、未加入待辦、未存記憶、10 分鐘冷卻、擁有者未動作、對方非 bot、每建議 < 3 次等）不變。
- 移除自動提問回合後，habit-learning 與 inbox-proactive-advice 主規格中「automatic question prompts」字樣一併更新（本變更 delta）。
- 「inputs 含以『（助理代問）』開頭的訊息」的迴圈防護改為辨識「（助理代問）」或「（助理代回）」。
- 指紋：沿用內容指紋（草稿變動即指紋變動），同一內容只試一次。

### 不自動結案

- 重新評估在「有自動送出、擁有者未發言」時也允許 `resolved`（提示：對方的回覆讓這件事不用再問任何東西時才用）；判到 `resolved` 一律不結案，只掛「對方已回覆，等你確認」並停止自動送（2026-12-11 pm1 依擁有者意圖選定）。

- 建議有任何 origin `auto`、status `sent` 的 outbound 時，重新評估不得設 `resolved_at`（resolved_by reeval）；其餘結案方式（待辦完成或取消、擁有者略過）不變。
- 此時若重新評估判定對話已結束：不再自動送（視為不符資格），並在建議上標記「對方已回覆，等你確認」（控制台與 Mini App 卡片顯示），擁有者處理（略過、加入待辦、送出等任一動作）後標記消失。標記可用既有欄位或推導（實作者選最少改動；若需新欄位須先回報 pm1 走 DBA 審查）。

### 介面字樣

- 「已代問 n/3」→「已代回 n/3」；討論串「助理代問」→「助理代回」；設定頁自動詢問說明與警告改為「自動送出回覆草稿」的描述（含必須有問句、500 字、擋連結／帳號／長數字／金額）。

## Implementation Contract

- **行為**：見 spec。
- **驗收**：
  - domain/inbox 表格測試：檢查規則各項通過／擋下（含全形數字、全形 @、`0912-345-678`、`NT 500`、`500元`、`example.com`、無問號、501 字、日期 `12/11`、版本 `v0.31` 允許）。
  - services/inbox：送出內容為前綴＋草稿；不再呼叫 Writer；草稿未變不重試、變了才試；3 次上限；不通過時 rejected＋通知一次；舊／新前綴迴圈防護。
  - 重新評估：有自動送出的建議不被 reeval 結案，並帶「對方已回覆，等你確認」標記；擁有者動作後標記消失；無自動送出的照舊可結案。
  - test-views／test-mini：「已代回 n/3」、「助理代回」、標記顯示。
  - 契約測試（`GOWORK=off`）。