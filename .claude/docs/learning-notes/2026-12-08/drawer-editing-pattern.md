# 控制台用右側抽屜編輯：未儲存先確認、按鈕圖示優先

- 日期：2026-12-08
- 類型：ui

## 發生什麼

heartbeat-checklist-drawer 和 memory-edit-drawer 把原本在頁面上就地展開的編輯框，改成共用 agent 抽屜樣式的右側抽屜：

- 頁面上只留摘要（「N 條／尚未設定」或記憶卡片），按鉛筆圖示開抽屜。
- 沒儲存就按 ✕、點陰影或按 Esc 關閉時，先跳確認；儲存失敗時抽屜不關。讀取失敗時，文字框與儲存鈕停用，不會用空內容蓋掉原資料。
- 焦點：開抽屜時移到第一個欄位，關閉後回到觸發的按鈕。

驗收 heartbeat-checklist-drawer 時發現，編輯鈕還是文字「編輯…」，不符合 pm1 補上的「圖示優先」設計（`btn-icon`＋`#i-pencil`，`aria-label`／`data-tip` 寫用途），於是退回修正。

兩份的變異都一樣：把 requestClose 裡的 dirty 判斷拿掉、直接關閉，對應的 test-views 會失敗（memory 那一份是等確認框逾時，也算抓到）。

## 規則

- 新的編輯介面優先用右側抽屜：未儲存時關閉要先確認，儲存失敗不關，讀取失敗就不能存。
- 按鈕一律圖示優先：編輯用 `btn-icon` 加鉛筆，關閉用 `dialog-close-icon btn-icon` 加 ✕，儲存與刪除用 `btn-icon-text`。驗收時對照 design 逐顆檢查 class 與圖示，不能只看功能。
- 用 test-views 驗收 UI 變異時，失敗不一定是 AssertionError，也可能是 TimeoutError（在等一個不會出現的元素），要看完整輸出再判斷。
