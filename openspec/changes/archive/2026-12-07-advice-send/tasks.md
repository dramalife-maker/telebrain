> 所有測試與驗收只用假的 Sender／user client 與注入的錯誤；**不得對真的 Telegram 發訊，也不得測限流**（擁有者明令）。

## 1. 資料與發送能力

- [x] 1.1 依 design「發送紀錄表（dev:dba 已審）」新增 migration 與 repository，同步 `docs/design/go-inbox-db.md`。驗證：migration 測試（暫存 DB）涵蓋表與四個索引存在、CHECK 拒絕非法 origin／status／UTC 格式的 created_at／sent 但無訊息 id、刪除建議後紀錄保留且 advice_id 變 NULL、跑兩次無變化。
- [x] 1.2 依 design「Sender」在 `domain/userclient` 定義介面與 `PeerFloodError`，`services/userclient` 實作並轉換 Telegram 錯誤。驗證：單元測試以 RPC 錯誤樣本涵蓋 `FLOOD_WAIT_120` → `FloodWaitError{120}`、`PEER_FLOOD` → `PeerFloodError`、話題與回覆參數正確組出請求（假的 RPC 呼叫端，不連線）。

## 2. 後端

- [x] 2.1 [after: 1.1, 1.2] 落實「Advice sending is an opt-in experiment」（設定部分）與「Send an Advice message from the owner's account」（design「回覆對象」「送出流程」）：`features.advice_send`、send command、`POST /api/inbox/advice/{id}/send`。含 design「防重送與本機濫用」（idempotency key、Origin 與 send token）。驗證：命令與 controller 測試涵蓋「Disabled by default」（API 403）、「Request without the send token is refused」「Repeated request is not sent twice」、「Reply draft is sent as a reply」「Unfilled placeholder is refused」「Flood wait is reported and recorded」「Dismissed Advice cannot be sent」、peer flood、未就緒 503；契約測試（`GOWORK=off`）以假 user client 驗證成功送出與紀錄。
- [x] 2.2 [after: 2.1] 落實「Sent messages appear in the Advice discussion」的後端部分：thread API 加 `outbound`，討論 prompt 帶最近已代發內容。驗證：查詢與討論 prompt 單元測試。
- [x] 2.3 [after: 2.1] 落實 `telegram-mini-app`「Mini App can send Advice messages」。驗證：路由白名單測試更新；「Send route is allowlisted and rate limited」。

## 3. 畫面

- [x] 3.1 [after: 2.2] 落實「Confirmation before sending」、「Sent messages appear in the Advice discussion」的畫面部分與設定頁開關（design「畫面」「設定頁」），版面照 `dist/proto/advice-send.html` ①②。驗證：`scripts/test-views.cjs` 涵蓋「Disabled by default」（不顯示按鈕）、「Owner edits and sends a question」「Draft with placeholder cannot be sent」「Discussion lists a manual send」、失敗保留文字。
- [x] 3.2 [after: 2.3, 3.1] 手機 Mini App 同樣的按鈕與 bottom sheet 確認。驗證：`scripts/test-mini.cjs` 涵蓋送出與 placeholder 停用。

## 4. 文件與整體驗證

- [x] 4.1 [after: 3.2] `AGENTS.md` 收件匣段落記錄代發（實驗、確認、outbound 表、測試不得真發）；`CHANGELOG.md` Added 一句白話；`make build`、`make test`、`make linter`、`make wire` 通過，兩套畫面測試與契約測試全綠。

## 5. 擁有者驗收

- [x] 5.1 [after: 4.1] 擁有者打開開關，在一則自己信任的建議上手動代發一則（少量，不做壓力測試），確認對方收到、回覆對象正確、討論紀錄顯示「你代發」。（擁有者已驗收 2026-12-07（手機代問實測））
