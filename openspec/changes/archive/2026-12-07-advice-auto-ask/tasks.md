> 所有測試與驗收只用假的 Sender、假的隔離 turn、注入的錯誤與可控時間；**不得對真的 Telegram 發訊，也不得測限流**（擁有者明令）。

## 0. 前置

- [x] 0.1 確認 `advice-send` 已完成（Sender、`inbox_advice_outbound` 含 `pending`、thread `outbound`）；未完成不開工。

## 1. 資料與規則

- [x] 1.1 [after: 0.1] 依 design「設定」「每張卡片的狀態（dev:dba 已審）」：`features.advice_auto_ask`、白名單 `allow_auto_ask`、`auto_ask_fingerprint` 欄位的 migration、上限查詢。驗證：設定與 migration 測試（暫存 DB），包含預設值、跑兩次無變化；上限查詢以 `stamp()` 時間測試今日、60 分鐘與最後一筆。
- [x] 1.2 [after: 1.1] 落實「Question is rewritten in isolation and strictly checked」的檢查部分：domain 問題檢查函式。驗證：表格測試涵蓋 spec 的 Example 與全形數字、換行。
- [x] 1.3 [after: 1.1] 落實「Eligibility for an automatic question」：符合條件判斷，列出每種擁有者介入的資料來源。驗證：逐條件反例測試，含「Owner acted, so no automatic question」「Advice added to todos is never auto-asked」「Advice with a saved memory is never auto-asked」「Too early」「Chat not allowed is never asked」。

## 2. 服務

- [x] 2.1 [after: 1.2, 1.3] 落實「Question is rewritten in isolation and strictly checked」（隔離重寫、先標記已嘗試）、「Automatic question is sent with limits」「Telegram limits stop the feature」（design「產生與檢查」）。驗證：服務測試涵蓋「Successful automatic question」「Question with a number run is rejected and not retried」「New counterpart message allows one more attempt」「Daily limit stops sending」、每聊天每小時 6、間隔 60 秒、每卡 3 次、「Flood wait pauses automatic asking」、peer flood、重寫 prompt 不含 open suggestion list。
- [x] 2.2 [after: 2.1] 落實「Automatic sends are not the owner's own replies」（design「代發訊息不算擁有者發言」）。驗證：決定性測試涵蓋「Update arriving before the send returns is still recognised」與 id 已知的一般情況；手動代發仍算擁有者回覆。
- [x] 2.3 [after: 2.1] 落實「Hourly digest and global pause」（design「通知」）。驗證：以可控時間測試「Owner pauses from Telegram」「Quiet hour sends no digest」、彙整內容、非擁有者按鈕被拒。

## 3. 畫面

- [x] 3.1 [after: 2.1] 落實「Automatic asking is opt-in per feature and per chat」的畫面部分與「Automatic questions are visible on the Advice」，版面照 `dist/proto/advice-send.html` ①②③。驗證：`scripts/test-views.cjs` 與 `scripts/test-mini.cjs` 涵蓋「Card shows the automatic count」、助理代問與未自動送出紀錄、設定開關與白名單勾選（功能關閉時灰色）。

## 4. 文件與整體驗證

- [x] 4.1 [after: 2.2, 2.3, 3.1] `AGENTS.md` 記錄自動詢問（條件、上限、停止、測試不得真發）；`.claude/docs/problems/untrusted-turn-gate-gaps.md` 補一節（自動詢問的注入防線）；`CHANGELOG.md` Added 一句白話；`make build`、`make test`、`make linter`、`make wire` 通過，兩套畫面測試與契約測試全綠。

## 6. 擁有者回報修正（2026-12-07）

- [x] 6.1 落實「Question is rewritten in isolation and strictly checked」新增的兩點：重寫 prompt 說明 outbound 是擁有者本人（以擁有者第一人稱、從擁有者帳號發問）、inbound 是被問的對方，對方要擁有者做的事是擁有者的待辦、不可反過來請對方做；只取產生結果的最後一個非空白行做檢查與送出。驗證：domain 測試涵蓋「The owner's side is told apart」（prompt 文字）與「Explanation before the question is dropped」；既有檢查表格不變。
- [x] 6.2 [after: 6.1] `make build`、`make test`、`make linter` 與契約測試通過。

## 5. 擁有者驗收

- [x] 5.1 [after: 4.1] 擁有者只勾一個信任的聊天、打開開關，觀察一則自動代問與每小時彙整；按一次「暫停自動詢問」確認會關閉。不做限流相關的實機測試。（擁有者已驗收 2026-12-07）
