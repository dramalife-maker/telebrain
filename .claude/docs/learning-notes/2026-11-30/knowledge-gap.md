<tl;dr>
**何時要想起這則：** 驗收「點兩下啟動」或任何從檔案總管開啟的行為；或 cobra 寫的 Windows GUI（`-H windowsgui`）程式。
**不要做：**
- 用 `Start-Process` 模擬點兩下：父行程是 pwsh，不會觸發只在 Explorer 啟動時才發生的行為。
- 看到「命令列可以、點兩下不行」就先猜 SmartScreen。
**要做：**
- 用 `explorer.exe <exe 完整路徑>` 啟動，再確認父行程是 explorer.exe、程式活過 5 秒、`/api/status` 回 running。
- cobra 的 GUI 程式要清空 `cobra.MousetrapHelpText`。
**意圖：** 系統匣版要能讓沒有技術背景的使用者在空電腦上點兩下就啟動。
</tl;dr>

## 使用者為何希望這樣改（意圖）

使用者把 telebrain-desktop.exe 複製到空電腦測試首次設定精靈，點兩下沒反應，連 logs 和資料庫都沒產生，只能從命令列啟動。

## 問題描述

cobra 在 Windows 上有 mousetrap：父行程是 Explorer 時，印出「This is a command line tool」並 sleep 5 秒後結束。系統匣版沒有主控台，提示看不到，看起來就是點兩下沒反應。pm2 驗收 desktop-double-click-tray 時用 `Start-Process` 模擬，父行程是 pwsh，沒觸發，所以漏抓；之後又誤判成 SmartScreen。

## 解決方法

main 0d021e0：`main.go` 的 `init` 清空 `cobra.MousetrapHelpText`。驗收時以 `explorer.exe` 啟動正式環境：父行程是 explorer.exe、uptime 超過 5 秒、mode=running。擁有者在空的測試機點兩下 0d021e0 的 exe，系統匣圖示正常出現，確認修好。

## 避免方法

- 從檔案總管開啟的驗收一律用 explorer.exe 啟動。
- 偶發或環境相關的「沒反應」，先比對父行程與啟動方式，再推測安全軟體。

## 相關檔案

- `main.go`、`main_test.go`、`cmd/server/tray_windows.go`
