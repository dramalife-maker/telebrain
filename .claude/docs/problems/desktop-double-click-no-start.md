# 系統匣版點兩下沒反應（Explorer 啟動）

- 狀態：已解決（main 0d021e0，封存 d20ccc3）。pm2 用 `explorer.exe` 啟動正式環境驗收：父行程是 explorer，存活超過 19 秒，mode=running。待擁有者在測試機重測。
- 先不排的觀察（五號）：
  - 主控台版 `telebrain.exe` 點兩下現在會直接跑前景伺服器。
  - 系統匣模式在 Lifecycle 之前的組裝（開 DB、migration）途中結束，不在「乾淨結束」的範圍內。
  - 關機時排程器可能把被取消的讀取記成 ERROR，只是 log 雜訊。
- 症狀：擁有者在 Windows 11 25H2 的空電腦上，點兩下 `telebrain-desktop.exe`（d118510），程序在工作管理員出現約 5 秒就消失，旁邊沒有 `logs`、`telebrain.db`，系統匣也沒有圖示。從 PowerShell 用 `.\telebrain-desktop.exe` 或 `Start-Process` 啟動都正常；WebView2 已安裝（158）。
- 根因：spf13/cobra 的 mousetrap。在 Windows 上，若程序的父行程是 Explorer，cobra 會印出 `MousetrapHelpText`（"This is a command line tool…"），sleep `MousetrapDisplayDuration`（5 秒）後結束（`command_win.go`）。系統匣版以 `-H windowsgui` 建置，沒有主控台，所以這段訊息看不到。
- 排除過的假設：SmartScreen／智慧型應用程式控制（保護歷程記錄沒有紀錄）、缺 WebView2、背景已有實例（工作管理員沒有）。
- 為何之前驗收沒抓到：pm2 模擬「點兩下」時用 Start-Process 從 PowerShell 啟動，父行程不是 Explorer，不會觸發 mousetrap。
- 修法：`main.go` 設 `cobra.MousetrapHelpText = ""`；並讓系統匣模式在 log 開啟前的錯誤一律跳錯誤視窗。
- 教訓：模擬使用者點兩下要用 `explorer.exe <exe>`，讓父行程真的是 Explorer；`Start-Process` 不等於點兩下。
- 驗證：暫存快照裡的探針版（開完 log 就結束，不碰正式實例）用 `explorer.exe` 啟動：拿掉修正時，父行程是 explorer、程序約 4.5 秒後消失、沒有 `logs`；有修正時產生 `logs` 並走到系統匣模式。1.4：原本缺的是 cobra 自己回傳的錯誤（不認得的旗標、參數太多）只寫到看不見的 stderr；解析啟動參數與開 log 失敗本來就有錯誤視窗。
