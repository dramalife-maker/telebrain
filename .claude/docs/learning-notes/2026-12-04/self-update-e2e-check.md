# 自動更新的端到端驗證方法與 Wails helper 的還原範圍

- 日期：2026-12-04
- 類型：process

## 發生什麼

auto-update（`services/desktop/selfupdate`）上線前，要確認「檢查 → 下載 → 重新啟動並更新」真的會換掉執行檔，而且新版壞掉時能回到舊版。單元測試和契約測試都碰不到 Wails helper 的換檔流程，只能實際跑一次。

實測時發現 Wails v3.1.0 `pkg/updater/helper.go` 的還原範圍比預期窄：

- 只有「新檔裝上去驗證失敗」或「新檔根本啟動不了」（`cmd.Start` 失敗）才會從 `.bak` 還原。新版能啟動、之後才當掉或自行退出，不會還原。
- 換檔成功後會刪掉 `.bak`。所以要手動退回舊版，得靠我們自己保留的 `<名>.prev.exe`（任務 2.3）。

另外，工人在 repo 根目錄跑 `make build-desktop` 驗證編譯，會直接覆蓋正在跑的正式 exe。

## 規則

- 驗證編譯用 `go build -o <暫存路徑>`，不在 repo 根目錄跑 `make build-desktop`。
- 端到端驗證步驟：
  1. 從 `git archive` 的乾淨副本，用 `GOFLAGS=-tags=updatetest` 建兩個版號（例如 `make build-desktop VERSION=0.15.0 GIT_COMMIT=e2e` 和 `VERSION=0.15.1`）。
  2. 寫一個假 GitHub（只綁 127.0.0.1），提供 `/repos/dramalife-maker/telebrain/releases/latest`、執行檔和 `checksums.txt`。資產檔名必須是 `telebrain-desktop-v<版號>-windows-amd64.exe`。
  3. 停掉正式版（同一台機器只能跑一個系統匣執行個體）。把舊版複製到暫存資料夾，設 `TELEBRAIN_UPDATE_TEST_API=http://127.0.0.1:<port>` 後啟動。資料庫會建在 exe 旁邊，port 是隨機的，用 `netstat -ano` 依 PID 找。
  4. 對 `/settings/api/update/check`、`/download`、`/restart` 送 POST（要帶 `Origin` header）。檢查換檔後 exe 的 hash、新程序的 `/api/status` 版號、`.prev.exe` 的 hash，以及 `.prev.exe` 能不能啟動。
  5. 壞檔情境：發布一個隨機位元組的檔案，checksum 照算，確認重新啟動後 exe 還原成舊版，並且自動重啟。
  6. 簽章（現在每個建置都要 `<exe>.sig`）：在暫存資料夾用 `telebrain release keygen <暫存>/test.key` 產生臨時金鑰，把印出的公鑰設成 `TELEBRAIN_UPDATE_TEST_KEY`，與 `TELEBRAIN_UPDATE_TEST_API` 同時給 updatetest 建置的程序與 `telebrain release sign --key <暫存>/test.key <exe>`（兩邊都要是 updatetest 建置，API 要是 127.0.0.1）；假 GitHub 另外提供 `<exe>.sig` 資產。再試：沒有 `.sig`、用另一把金鑰簽，檢查都應回 `signature_invalid`。不要用擁有者的發布私鑰，也不要動 `releasePublicKey`。
  7. 做完停掉測試程序與假伺服器，用 `explorer.exe` 啟動正式 exe，確認 `/api/status`，刪掉暫存資料夾。
- 退回舊版只會換掉執行檔，資料庫 migration 只往前跑。新版如果改過資料庫結構，要退回就得連 `telebrain.db.bak-<版本>` 一起還原。
