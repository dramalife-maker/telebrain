## 1. 實測 codex 與 agy

- [x] 1.1 在測試環境（暫存資料夾、不使用正式資料庫或 bot、不發 Telegram 訊息）實測 codex 與 agy 在 Auto 模式下，讀檔、搜尋、列檔、寫檔、執行是否會呼叫權限詢問，以及 `PermissionAsk.raw` 的 kind 與路徑欄位。無法在本機測（未安裝或未登入）時記錄並略過。驗證：結論以註解寫在 `ask_paths` 旁；若有新路徑欄位，取得的 raw 範例作為 2.1 的測試資料。

## 2. 開放所有大腦

- [x] 2.1 [after: 1.1] 實作修改後的「Read-only project access during advice discussion turns」：建議討論輪次對所有 profile 登記範圍並附可讀專案提示（session 未綁專案時），移除僅 claude-code 的判斷與「無法強制讀取權限」log；`ask_paths` 依 1.1 結果補 codex／agy 的路徑欄位。驗證：`cargo test` 涵蓋 Every profile is told（kiro、cursor、codex、agy 皆附提示）、綁專案 session 不附、claude-code 既有 gate 測試期望不變、codex／agy raw 範例（若有）路徑擷取正確；`cargo fmt --check` 與 `cargo clippy --all-targets` 無新增問題。
