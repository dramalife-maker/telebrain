## 2026-11-06 版面改善驗證

本次依使用者確認範圍，調整總覽與行事曆的月曆、右側明細、摘要及按需新增表單。既有 API 與資料庫邏輯未變動。

- `scripts/test-control-panel.cjs`：16 組瀏覽器檢查通過。新增桌面左右位置、長清單獨立捲動且月曆不移動、選日帶入新增表單、草稿關閉後保留、寫入失敗保留輸入、成功清空、鍵盤展開未排日期與手機內容可達性檢查。
- 視窗：1440×900、1024×768、1440×600、390×844、780×600。前兩者六週月曆在首屏並排顯示，矮視窗與手機可自然捲動，無文件層級水平溢位。
- `cargo test --lib settings::`：135 passed，0 failed。
- `cargo fmt --check`、`git diff --check`、`spectra validate daily-planning`：通過。
- `cargo build --bin telebrain`：無法替換 `target/debug/telebrain.exe`，因執行中的 telebrain 程序占用該檔案（Windows os error 5）。未停止應用；載入新版需停止目前程序、重新 build 再啟動。
- Spectra analyze：無 Critical 或 Warning；30 個 Suggestion，主要是將 todo 誤判為未完成標記及既有場景具體例子的建議。
- Impeccable detect：回報兩處 planning-agenda 左側缺內距。實際桌面左內距 24px；窄版左內距歸零的同時已移除左框線，改為上框線及 20px 上內距。已對照桌面及手機截圖，屬靜態掃描未區分斷點的誤報。

瀏覽器使用攔截 API 的測試資料驗證 HTML/CSS/JS；真實後端由 Rust 設定相關測試驗證。本次未重新執行 Telegram 跨入口操作驗收，也未重啟使用者的應用。

截圖位於 `%TEMP%/telebrain-planning-review/`，包括 `planning-overview-1440x900.png`、`planning-overview-1024x768.png`、`planning-calendar-390x844.png`、`planning-calendar-mobile-details.png`。
