## 2026-11-07 驗證結果

### 任務

| 任務 | 結果 |
| --- | --- |
| 1.1 | 狀態 API 與成功儲存旗標完成；拒絕與寫入失敗維持原值 |
| 1.2 | supervise 共用旗標、setup 傳遞與 on_ready 清除完成 |
| 2.1 | tokens、共用控制項、字型、focus、減少動態完成 |
| 3.1 | 頂部五項導覽、大腦文字、窄版換行完成 |
| 3.2 | 頁面操作列固定在頂部列下方完成 |
| 3.3 | 後端待套用狀態、可點設定狀態與失敗保留完成 |
| 3.4 | 運行資訊標籤、兩單位 uptime 與抽屜遮蓋完成 |
| 4.1 | 設定／資料雙欄獨立捲動及窄版堆疊完成 |
| 5.1 | Rust、Clippy、瀏覽器回歸檢查完成 |
| 5.2 | psmux 重啟、15 組真實版面檢查、正式成功套用及隔離 setup 失敗檢查完成 |

### 自動檢查

- `cargo test --quiet`：lib 858 passed、1 ignored；main 25 passed；integration 1＋2＋1 passed；其餘測試組為 0。共 887 passed、0 failed、1 ignored。
- `cargo clippy`：exit 0，7 個既有警告（`src/inbox/advice.rs` 5 個、`src/inbox/advice_store.rs` 1 個、`src/schedules.rs` 1 個），未修改這些範圍外程式。
- `node scripts/test-control-panel.cjs`：20 組全數通過。使用 `PLAYWRIGHT_MODULE=%TEMP%/telebrain-ui-tools/node_modules/playwright`。
- `cargo fmt --check`、`git diff --check`、`spectra validate console-shell`：通過。
- Spectra analyze：Coverage、Consistency、Gaps、Localization 為 Clean；Ambiguity 有 3 個 Suggestion，沒有 Critical 或 Warning。
- Impeccable detect：兩個既有 planning-agenda 內距警告為斷點誤報（窄版移除左框線，改用上框線與上內距）；Inter 警告為本次設計指定字型。已對照真實截圖。

### 測試先行與場景對應

- 旗標測試先因 API 缺少 `settings_pending_apply`（Null 而非 false）失敗，再通過。
- token 測試先因缺少 `--bg: #F7F7F5` 失敗，再通過。
- 新外殼測試先因導覽不在頂部列失敗，再通過。
- Top navigation bar 的 Active tool、Top bar stays、Narrow window，以及 List-detail layout 的 Wide／Narrow：既有導覽回歸、新增 console 捲動／窄版測試與 15 組真實後端版面檢查。
- Console design tokens 的 Tokens／No external requests／Reduced motion，以及 color／radius／type scale 範例：`console_design_tokens_match_shared_control_contract` 與 console 請求來源／reduced-motion 瀏覽器測試。單一表面的間距與圓角視覺不另加逐值斷言，依 TDD 的單點可見樣式排除準則，以截圖驗證。
- Runtime info label 的 Label on another tool／Service becomes unreachable 與 8 列 uptime 範例：console runtime label 測試；另測第一次成功前隱藏、抽屜覆蓋。
- Persistent status region 的 Status visible／Pending outside Settings／Reload／Another tab／Unsaved precedence／No pending／Open settings／Service unreachable：console pending 與 cross-tab 測試及既有 shell polling 回歸。
- Coarse runtime status 的 setup／running／Overview／running snapshot：既有狀態 API 與 shell 測試；Saving／Rejected save：新增 `pending_apply_*` 測試；Successful apply／Failed rebuild：下列真實後端與隔離 setup 測試。
- Settings page left navigation 的 First load／Switching sections／Models／Logs polling／Save and Apply stay visible：既有控制台回歸與新增 console 捲動測試。

### 真實後端

協調 session 確認沿用 psmux。PM2 的 telebrain-dev 保持 stopped。依 restart-telebrain 流程送 Ctrl+C，確認 telebrain／cargo／acp_shim 與 8766 listener 清除後，執行 `cargo run -- --console telebrain.db`。新 log 顯示 MCP server 與大腦就緒，實際服務為 `http://127.0.0.1:8766`。

1440×900、1024×900、390×900 各檢查總覽、行事曆、排程、資料、設定，共 15 組。無文件層級水平溢位，頂部列與設定操作保持可見，逐捲動區捲到底後最後控制項未與運行資訊標籤重疊。正式服務儲存並重新整理仍為 pending=true，成功套用並待重建就緒後為 running／pending=false。

失敗驗收依協調 session 更新後的 design／tasks 執行：不改正常模式預檢失敗即退出的既有路徑，也未在正式服務製造失敗。以 repo 外 `%TEMP%/telebrain-shell-setup-*` 的暫存資料庫另開 setup 實例（測試時 ephemeral port 61316），使用假憑證且在進入 Telegram 啟動前由 port 預檢失敗。先儲存尚未被占用的 MCP port，再綁定該 port，確認 apply 回 ok=false、原 setup listener 仍可用、pending=true，重新整理仍顯示「已儲存待套用」。測試完成已關閉 isolated PID 24892，刪除暫存 DB、WAL、SHM 與目錄。

最後確認只有正式 telebrain 程序，8766 回 running、settings_pending_apply=false。

### 截圖與檢查產物

目錄：`C:/Users/msi/AppData/Local/Temp/telebrain-console-shell-live/`

- `live-{overview,calendar,schedule,data,settings}-{1440,1024,390}.png`：15 張真實後端截圖。
- `live-pending-reload.png`：儲存後重新整理。
- `live-applied.png`：成功套用。
- `live-setup-apply-failed.png`：隔離 setup 的失敗狀態。
- `layout-report.json`：15 組無溢位／無 footer 重疊及最後 running／pending=false。
- `setup-report.json`：隔離失敗檢查、程序與資料庫清理結果。

瀏覽器回歸截圖另在 `C:/Users/msi/AppData/Local/Temp/telebrain-console-shell-review/`。

### 範圍

無未完成項目。依更新後契約保留正常模式預檢失敗即退出的既有行為。未新增第六個導覽、未將資料改名、未新增右下新增按鈕、未移除總覽狀態區塊。未修改 PRODUCT.md、docs/design 或 inbox 既有改動；未 archive、commit、push。
