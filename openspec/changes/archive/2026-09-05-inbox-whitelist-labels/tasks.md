<!--
tdd: true
-->

## 1. 儲存與 Config

- [x] 1.1 依 Decision「欄位與 Config 形狀」／「遷移」與 Requirement「Inbox whitelist entries may carry a display label」／「SQLite stores inbox secretary and user-client settings」：`inbox_whitelist.label`；`InboxWhitelistEntry`；load／save 往返；空白→NULL；`ensure_column`；驗證：Label round-trips with chat id、Blank label is treated as absent、Legacy whitelist rows gain nullable label、Round-trip digest times and whitelists

## 2. 收訊門檻

- [x] 2.1 依 Decision「欄位與 Config 形狀」與 Requirement「Listen gating ignores label」／「Inbox listen lists are separate DM and group whitelists」：`is_whitelisted` 只比 id；測試組裝改用 entry；驗證：Listen gating ignores label、Whitelisted DM is captured、Empty DM whitelist listens to nothing

## 3. Settings UI

- [x] 3.1 依 Decision「設定頁列編輯」與 Requirement「Settings page manages inbox whitelist, digest times, and retention」／「Settings can edit whitelists manually and from recent chats」：DM／群組列編輯 id＋名稱；recent pick 帶 title；過濾仍依 id；驗證：Whitelist editor shows id and label、Manual label edit persists、Pick prefills label from dialog title、Pick from recent dialogs、page／API 相關測試通過
