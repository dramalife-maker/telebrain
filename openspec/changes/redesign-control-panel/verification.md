# 驗證記錄

## 結果

- cargo fmt --check：通過。
- cargo test --lib --bin telebrain --quiet：797 passed、0 failed、1 ignored（既有 autostart registry 測試）。
- scripts/test-control-panel.cjs：9 組 Chromium 回歸測試通過，使用隔離的模擬 HTTP API，不操作實際資料庫或 Telegram。
- Impeccable detect --json src/settings/page.html：空陣列，未回報項目。
- git diff --check：通過；Git 提醒 README 與 HTML 的工作目錄換行會正規化為 LF。
- spectra validate redesign-control-panel：通過。analyze 無 Critical／Warning，保留四項補充具體例子的 Suggestion。
- 獨立程式碼審查：兩項 P2（慢速重新載入可能覆寫編輯、排程儲存後焦點遺失）均已由新增測試重現、修正並複查。

## 行為覆蓋

| 行為 | 驗證 |
| --- | --- |
| 390/800/1280px 的設定控制可操作、空白清單、可辨識表單、選取導覽 | 瀏覽器排版測試與截圖檢視 |
| 首次設定簡易模式與進階切換 | first-run setup 測試 |
| 動態模型開關、程式帶入預設、設定分類保留 | model catalog 與 programmatic defaults 測試 |
| 多分頁儲存通知且不覆寫編輯 | other tabs 測試 |
| 重新載入時保護表單 | delayed reload 測試 |
| 儲存期間繼續編輯、避免重複請求、先存後套用、離開提醒與重新連線入口 | save/apply 測試 |
| 驗證／網路／套用失敗保留內容並恢復按鈕 | failure 測試 |
| 排程抽屜 Tab/Escape 與關閉、儲存後焦點返回 | drawer 測試 |
| 瀏覽器使用實際臨時 URL、未就緒不啟動、啟動失敗回報 | tray 單元測試，main dispatch 編譯測試 |

## 執行限制

完整 cargo test 嘗試因現有服務占用 target/debug/telebrain.exe 與 acp_shim.exe 而無法覆寫執行檔。未停止既有服務，改用上述 lib 與主程式測試；完整整合測試本次未完成。

本次沒有重啟或部署現有服務。Tauri 原生視窗與 Windows 預設瀏覽器的實際選單點擊未做桌面人工驗收；共用網頁已在 Chromium 檢查。其他瀏覽器、實體手機觸控及跨機器連線未驗證；此變更維持 loopback-only。

## 後續流程

變更保留於 redesign-control-panel，尚未提交或封存。發布前可執行 spectra-verify 與 spectra-review，再依 Spectra 流程封存。
