## 1. 啟動流程

- [x] 1.1 落實 Requirement「Tray mode activation」：先讀 `docs/design/go-structure.md` 第 5 節、Rust 版 `src/tray/`、`src/main.rs` 的 tray 流程與 `openspec/specs/windows-tray-mode`；`cmd/server` 加 `--tray`，未指定資料庫時用 `%APPDATA%\telebrain\telebrain.db`，HTTP 服務先起再起 Wails；系統匣相關程式以 build tag 限定 Windows，非 Windows 帶 `--tray` 回明確錯誤。驗證：旗標與預設路徑解析的 table-driven 測試；不帶 `--tray` 時契約測試第一到三批維持全綠。

## 2. 系統匣與視窗

- [x] 2.1 [after: 1.1] 落實 Requirement「Tray menu and window」：Wails v3 `SystemTray`（章魚圖示，從既有 assets 取得，缺圖示時建立失敗而非用色塊）、三項選單、左鍵開視窗、關閉只隱藏、重開沿用同一視窗並在網址不同時導向。視窗管理邏輯抽成可用假視窗測試的元件。驗證：以假視窗測試「關閉後重開是同一個視窗」「已顯示時只聚焦不新建」「網址不同才導向」。
- [x] 2.2 [after: 2.1] 落實 Requirement「Single instance brings back the window」：具名 mutex，第二個實例通知既有實例顯示視窗後以 0 結束（通知管道自選，只能走本機，需在 design 或 AGENTS.md 說明）。驗證：測試以兩個測試行程確認第二個取得不到 mutex 並送出通知、第一個收到後呼叫顯示視窗；強制結束後可重新取得。

## 3. 結束、日誌、setup 與自動啟動

- [x] 3.1 [after: 1.1] 落實 Requirement「Graceful shutdown from tray」：系統匣結束與 Ctrl+C 共用同一個關閉函式，含逾時。驗證：測試以假 agent 進行中的回合觸發關閉，斷言 agent 行程樹結束、port 釋放、在逾時內返回。
- [x] 3.2 [after: 1.1] 落實 Requirement「Tray-mode logs and failures」：系統匣模式日誌寫入資料庫旁 `logs/` 並每日輪替（檔名格式與 Rust 版相同，`/api/logs` 才讀得到）；目錄建立失敗與無法恢復的錯誤以對話框顯示並以非零碼結束；進入 setup 模式時開啟並聚焦 `?view=settings`。驗證：日誌路徑與輪替檔名的測試；`/api/logs` 在系統匣模式回 `source: file`；setup 模式觸發視窗開啟的測試（假視窗）。
- [x] 3.3 [after: 2.1] 落實 Requirement「Auto-start on login」：登錄機碼讀寫抽成介面，Windows 實作用 `golang.org/x/sys/windows/registry`。驗證：以假登錄測試勾選寫入（含引號路徑與 `--tray`）、取消移除、啟動時勾選狀態反映登錄值；Windows 實作另有一個寫入暫存子機碼後清除的測試。

## 4. 建置與收尾

- [x] 4.1 [after: 2.2, 3.1, 3.2, 3.3] `Makefile` 新增桌面建置目標（`-ldflags "-H windowsgui"`），更新 `AGENTS.md`；`make test`、`make linter`、`make wire` 通過；契約測試第一到三批以前景模式連跑兩次全綠且 `contract-tests/` 無修改。

## 5. 擁有者驗收

- [ ] 5.1 [after: 4.1] 擁有者以桌面建置產物在複製的資料庫上手動驗收：左鍵與選單開視窗、關閉後重開是同一視窗、再次啟動叫回視窗、勾選／取消自動啟動並查登錄、結束後工作管理員無殘留行程、刪除設定後啟動會開到設定頁。
