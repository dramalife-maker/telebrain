## Problem

`console-shell` 的程式碼審查找到 5 個問題，都在已 commit 的 `4fe5025` 之中：

- 存入無效 bot token 或錯誤 `group_id` 後套用，process 轉入設定模式，但「已儲存待套用」消失，設定頁還顯示「沒有未儲存的變更」。操作者會以為沒有待處理的設定。
- 「有未儲存的變更」文字以 `#CA8A04` 顯示在白底，對比約 2.9:1（依色值計算），低於 `docs/design/console.md` 要求的 4.5:1。
- 三個模型下拉選單沒有使用等寬字型，不符 `control-console-shell` 規格。
- 狀態色票 `--pending-*`、`--dirty-*` 沒有被引用，舊側欄 CSS 仍留著，改色票畫面不會變，舊規則也可能干擾後續變更。
- 按「新增待辦」時的 `scrollIntoView` 固定使用 `behavior: 'smooth'`，不符合減少動態的規定。

## Root Cause

- 待套用旗標：`supervise` 在 `on_ready` 清除旗標，但 `App::run` 呼叫 `on_settings_ready` 的時間點只是 listener 就緒，`chat.start`、`preflight`、`brain.start` 都還沒執行。`console-shell` 的設計把這個時間點誤認為完整 runtime 就緒。
- 其餘四項：實作時遺漏，測試只檢查 token 值存在，沒有檢查實際使用。

## Proposed Solution

- `on_ready` 清除旗標時記下舊值；`App::run` 回傳錯誤轉入設定模式前還原，且不覆蓋啟動期間新儲存的 true。
- `--warn` 只用於色點等非文字用途，狀態文字改用 `--dirty-text`。
- 模型下拉選單使用 `--font-mono`，移除對不到元素的選擇器。
- 狀態膠囊改用色票變數，刪除已無作用的舊側欄 CSS。
- 依 `prefers-reduced-motion` 決定捲動行為。

## Non-Goals (optional)

範圍排除記錄在 `design.md`。

## Success Criteria

- 新設定在 `chat.start` 失敗而轉入設定模式後，`GET /api/status` 回傳 `settings_pending_apply: true`，頂部顯示「已儲存待套用」。
- 啟動成功後旗標為 false；啟動期間新儲存的設定在啟動成功後仍為 true。
- 有未儲存編輯時，頁面操作列狀態文字對白底的對比至少 4.5:1。
- 大腦、Agent、排程三處模型下拉選單的計算字型都是 `--font-mono`。
- 系統要求減少動態時，按「新增待辦」的捲動沒有動畫。
- 1440／1024／390 三種寬度的版面與修正前相同，`cargo test`、`cargo clippy`、`node scripts/test-control-panel.cjs` 全數通過。

## Impact

- Affected code:
  - Modified: src/main.rs
  - Modified: src/settings/page.html
  - Modified: src/settings/tests.rs
  - Modified: scripts/test-control-panel.cjs
  - Modified: openspec/specs/desktop-app-shell/spec.md
  - Modified: openspec/specs/control-console-shell/spec.md
