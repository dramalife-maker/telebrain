## 1. 共用投遞層

- [x] 1.1 `domain/reminder`：提醒時段判斷（沿用 `heartbeat.active_hours` 的解析，不看 `heartbeat.enabled`）、對象字串、4 小時過濾。驗證：時段邊界表（含跨午夜、未設定）、四小時邊界表的單元測試。
- [x] 1.2 [after: 1.1] migration：`reminder_notices`（subject 主鍵、最後提醒時間、來源）與 `held_notices`（來源、對象、文字、是否帶暫停鈕、時間）；repository 與 2 天清理。驗證：repository 測試（只用暫時 DB）、migration 測試。
- [x] 1.3 [after: 1.2] 投遞服務：時段內直接送並記錄；時段外純文字通知存 `held_notices`；時段一開把留著的純文字通知合成一則送出並刪除。驗證：「Night notices of automatic asking arrive together」「Held notices survive a restart」。

## 2. 各來源接上

- [x] 2.1 [after: 1.3] 收件匣建議推播：時段外不保留送出名額，時段一開從最舊的送；送出後記錄 `advice:<id>`。驗證：「Advice found at night waits for the morning」「No window sends all day」。
- [x] 2.2 [after: 1.3] 摘要確認清單：落在時段外的確認時間改在時段一開送一次；送出後記錄各則 `message:` 對象。驗證：「Digest time outside the window moves to the opening」。
- [x] 2.3 [after: 1.3] 每日習慣整理：提案照時間存，訊息等時段開了再送。驗證：「Habit proposals wait for the window」。
- [x] 2.4 [after: 1.3] 自動詢問的通知與每小時摘要改經投遞層，完整送出並記錄。驗證：「Summary of automatic asking is never shortened」。
- [x] 2.5 [after: 1.2] 心跳：`Filter` 再拿掉 4 小時內別的管道提過的對象；送出後把非簡報的發現記到 `reminder_notices`。驗證：「Finding just reminded elsewhere waits」「Heartbeat leaves out an Advice just asked about」「Briefing does not block a reminder」。
- [x] 2.6 [after: 2.1] 確認排程、followup、同事轉問、啟動與 session 遺失通知沒經過投遞層。驗證：「Owner's own schedule is not held」。

## 3. 文件與整體驗證

- [x] 3.1 [after: 2.6] 設定頁 `heartbeat.active_hours` 說明改成心跳與系統提醒的時段；`AGENTS.md` 心跳段落補投遞層；`CHANGELOG.md` Changed 一句白話（含 21:00 習慣提案在預設時段下改成隔天早上）。
- [x] 3.2 [after: 3.1] `make test`、`make linter`、契約測試（`GOWORK=off`）在擁有者機器上全綠。

## 4. 合併後修正

- [x] 4.1 從沒跑過摘要時，前一天落在提醒時段外的摘要時刻，在時段開始時補跑，先於當天的時刻；有跑過摘要的行為不變。驗證：「First digest ever waits for the opening too」，以及時刻 22:00 與 07:00 並存、沒設時段、前一天時刻在時段內（不補跑）三種情況的表格測試。
- [x] 4.2 習慣提議：沒有訊息的待定提議，只要時段開著且 24 小時內提出就送，不再用現在的時段推斷提議當時；送失敗至少隔 10 分鐘再試；送出後記錄訊息失敗時，同一個行程內不重送。驗證：「Widened hours still send the kept proposals」「Failed send is tried again later」、超過 24 小時不送、記錄失敗不重送。
- [x] 4.3 [after: 4.1, 4.2] `make test`、`make linter` 全綠。
