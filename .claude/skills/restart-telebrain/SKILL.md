---
name: restart-telebrain
description: >-
  Restarts the long-running telebrain (Go) on Windows as the system-tray app
  `telebrain-desktop.exe` (no flag needed: the tray build starts in tray mode and
  uses the `telebrain.db` beside the executable, i.e. the repo's): stop the
  running instance, rebuild with `make build-desktop` when code changed, start
  again, and verify readiness through `/api/status` and the daily log. Use when
  the user asks to restart telebrain, reload code into the running bot, or after
  local changes that need a process restart. Do not use for Telegram slash
  `/restart` design work.
---

# Restart telebrain（Go 系統匣）

在 **Windows** 上停掉、再拉起本機 telebrain。這是外層監護，不是進程內 `/restart`。

telebrain 是**單一 Go 執行檔**；MCP、主控台、排程、收件匣都在同一個行程裡，agent 子行程由 Job Object 管理，主行程結束時會一起結束。

## 共用契約

| 項 | 值 |
|----|-----|
| Repo cwd | `E:\workspace\github\telebrain` |
| 執行檔 | repo 根目錄 `telebrain-desktop.exe`（`make build-desktop` 產生，`-H windowsgui`，沒有主控台視窗） |
| 啟動指令 | `.\telebrain-desktop.exe`（系統匣版不帶旗標就進系統匣模式；點兩下也一樣） |
| 資料庫 | 不帶路徑時用 exe 同目錄的 `telebrain.db`（exe 在 repo 根目錄，所以就是 repo 內那顆）；要指定別顆才帶位置參數，位置參數優先。exe 所在資料夾不可寫入時會跳錯誤視窗後結束 |
| 狀態探針 | `GET http://127.0.0.1:<port>/api/status`，`mode` 為 `running` 即就緒 |
| Log | 系統匣模式寫到資料庫旁的 `logs/`（每日一檔） |
| 單一實例 | 已有實例在跑時再啟動，只會叫回既有視窗後結束 |

**禁止 Read／cat／Get-Content `telebrain.db`**（含 token 等）。不要為了 port 開 DB。

### 怎麼知道 port（禁止讀 DB）

1. `telebrain-desktop.exe` 的 PID → `Get-NetTCPConnection -OwningProcess <pid> -State Listen`
2. 當日 log 中的 listen 位址
3. 使用者這次對話明確說的 port
4. 以上皆無：先試 8766，回報時註明是假設

### Log 遮敏（必做）

Log 可能含 `bot<token>`。寫進回報前把 `bot\d+:[A-Za-z0-9_-]+` 換成 `bot***:REDACTED`，只摘關鍵一行。

## 執行者約束

1. 從 telebrain 外面執行；正在跑的 bot 不得自己關自己。
2. 只在使用者明確要求重啟、吃新碼時才做。
3. 單一實例：舊行程與 port 沒清乾淨就不要啟動，否則新行程只會叫回舊視窗。
4. 執行中的 `telebrain-desktop.exe` 會鎖檔，`make build-desktop` 必須在停止之後才能做。

## 步驟

### 1. 確認狀態

```powershell
Get-Process telebrain-desktop -ErrorAction SilentlyContinue | Select-Object Id, StartTime, Path
```

同時有 `telebrain.exe`（`go run` 或前景模式）在跑時，停下來問使用者要保留哪一個，不要並行兩隻。

### 2. 停止

不要等使用者從系統匣選「結束」（使用者不一定能配合）。直接停止（不需手動備份資料庫；有待執行的 migration 時程式會自己留 `telebrain.db.bak-<version>`）：

```powershell
Stop-Process -Id <pid>
```

系統匣行程沒有主控台，無法從外部送 Ctrl+C，所以這是強制結束。Job Object 會一起結束 agent 子行程；SQLite 使用 WAL，強制結束可接受（使用者 2026-11-25 同意，不必再問）。

工作樹有未 commit 的工人改動時，不要直接 `make build-desktop`：用 `git archive -o <tmp>.tar HEAD` 解到暫存目錄建置，並以 `make build-desktop VERSION=<tag去v> GIT_COMMIT=<short HEAD>` 帶入版號（暫存目錄沒有 .git），再把執行檔複製回 repo 根目錄。

輪詢最多約 30 秒，直到 `Get-Process telebrain-desktop` 沒有結果、port 沒有 Listen。

### 3. 有改程式碼時重建

```powershell
make build-desktop
```

只有使用者要吃新碼時才需要這步。建置失敗就停下來回報，不要用舊的執行檔啟動卻假裝已更新。

### 4. 啟動

```powershell
Start-Process -FilePath .\telebrain-desktop.exe -WorkingDirectory E:\workspace\github\telebrain
```

### 5. 驗證就緒

輪詢最多約 45 秒：

```powershell
Invoke-RestMethod http://127.0.0.1:<port>/api/status
```

- **成功**：`mode` 為 `running`，回報版本字串。
- **setup 模式**：`mode` 為 `setup` 時會自動開到設定頁；回報 `reason`（例如 port 被占用、設定缺漏）。
- **失敗**：行程立刻結束、port 無 Listen → 讀當日 log 尾端（遮敏後）找原因，不要盲目重試。

### 6. 回報

是否已停、已建置、已啟動，實際 port、`/api/status` 的 mode 與版本，失敗時卡在哪一步。

## 不要做

- 不要讀 `telebrain.db` 內容。
- 不要把含 bot token 的 log 原文貼進回覆。
- 不要在舊實例還在時啟動新實例。
- 不要用 `cargo`、PM2 `telebrain-dev` 或 psmux 的 `cargo run`：Rust 版已移除。
- 不要改 `git config`，不要為了重啟去 commit。

## 範例觸發

- 「重啟 telebrain」
- 「讓 bot 吃到剛改的 code」
