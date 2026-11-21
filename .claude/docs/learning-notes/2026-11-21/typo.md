<tl;dr>
**何時要想起這則：** pm2 驗收後 commit 新增的目錄／套件時，特別是名稱與 .gitignore 規則相同（logs、build、dist、tmp）。
**不要做：**
- 只在工作樹建置測試就認定 commit 完整。
- `.gitignore` 用不帶前導斜線的目錄規則（`logs/`）來排除根目錄的產物。
- 在 PowerShell 用 `[IO.File]` 搭相對路徑寫檔（它以行程目錄為準，不是 `Set-Location` 的目錄）。
**要做：**
- commit 後用 `git archive HEAD` 匯出到暫存目錄再 build／vet 一次。
- commit 前跑 `git ls-files --others --ignored --exclude-standard` 檢查是否有原始碼被忽略。
- 根目錄專用的忽略規則寫成 `/logs/`。
**意圖：** commit 進分支的內容本身必須能建置，不能依賴工作樹裡被忽略的檔案。
</tl;dr>

## 使用者為何希望這樣改（意圖）

驗收的目的是保證 commit 可用；其他工人會從分支 HEAD 建置，HEAD 建不起來就擋住所有人。

## 問題描述

go-desktop-shell 新增 `controllers/logs/`，但 `.gitignore` 有 `logs/`（本意是根目錄日誌），連這個原始碼目錄也被忽略。pm2 用 `git add -A` commit 7e3b41c 時漏掉它；驗收是在工作樹建置，檔案存在所以全綠。一號用 `git archive` 建置 HEAD 才發現無法編譯。修正時又用 `[IO.File]::WriteAllText('.gitignore', …)` 相對路徑，誤改到 main 工作目錄的 .gitignore（已還原）。

## 解決方法

`.gitignore` 改成 `/logs/`，補 commit `controllers/logs`（go-rewrite a11d257），再以 `git archive HEAD` 匯出建置與 vet 確認通過。

## 避免方法

- 驗收流程固定加「從乾淨匯出建置 HEAD」一步。
- PowerShell 寫檔一律用絕對路徑。

## 相關檔案

- go-rewrite：`.gitignore`、`controllers/logs/`