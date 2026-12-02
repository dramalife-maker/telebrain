## 1. 前置確認

- [x] 1.1 確認「已存 API 金鑰但 session 失效」能否由現有 API 判斷（例如 user client 狀態或 `/api/status`）；沒有的話在既有狀態 API 加唯讀欄位（已存憑證、目前連線狀態），不含機密。驗證：單元測試。

## 2. 前端

- [x] 2.1 [after: automation-tab] 落實 Requirement「Settings navigation groups and effect labels」「AI overview explains providers, agents and the brain」「Brain section shows who answers and how」：依 `source/settings.html` 重排選單與分組、各頁效果標示、未套用提示點與底部提示條（取代「套用並重啟」位置）、AI 總覽、大腦兩張卡片與白話欄位、所有勾選框靠右；心跳移到自動化新子項「心跳」。驗證：test-views 涵蓋對應情境；既有設定情境改選擇器不放寬斷言。
- [x] 2.2 [after: 1.1, 2.1] 落實 Requirement「Inbox settings edit watched chats in place」「Setup wizard embeds the shared inbox connection」：把 `inbox-setup.js` 重構成共用的收件匣連接元件（設定頁對話框／精靈內嵌兩種外殼）；監聽的對話就地勾選即時儲存（沿用 `PUT /settings/api/setup/inbox`，連續勾選需防抖或排隊，失敗時還原並提示）；未登入、首次連接、重新登入（跳過金鑰、保留監聽對話）三種流程；精靈第 5 步依 `source/wizard-inbox.html` 方案 B。驗證：test-views 涵蓋規格情境、勾選失敗還原、重新登入不改白名單、精靈第 5 步不開對話框；既有精靈與收件匣情境通過（不放寬斷言）。

- [x] 2.3 修 automation-tab 留下的錯誤：選「追蹤事項」「外部同步」（及新的「心跳」）時排程清單 `#schedule-nav` 仍顯示在中間欄，因 `.list-detail > .list-detail-list { display: flex }` 蓋過 `hidden`。非排程子項時只顯示側選單與該子項內容。驗證：test-views 在三個非排程子項斷言 `#schedule-nav` 不可見、子項內容緊接側選單；寬窄三種斷點都檢查。

## 3. 規格盤點

- [x] 3.1 盤點 `settings-web-ui`、`setup-wizard`、`heartbeat`、`go-heartbeat-followups`、`control-console-shell`、`inbox-console` 中描述舊設定頁版面、套用按鈕位置、收件匣精靈入口、心跳位置的 requirement，加 MODIFIED／REMOVED delta；寫前先 grep 確認 capability。驗證：`spectra validate settings-redesign`。

## 4. 整體驗證

- [ ] 4.1 [after: 2.2, 3.1] `make build`、`make test`、`make linter` 通過；`scripts/test-views.cjs` 通過；有改後端時 `make contract-test` 全綠；系統匣視窗實際看一次設定頁與精靈第 5 步。
