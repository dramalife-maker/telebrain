---
name: package-release
description: >-
  Cuts a telebrain (Go) release build on Windows: moves CHANGELOG.md's
  Unreleased section under the new version, gets the user's approval for the
  version tag, builds the tray executable with `make build-desktop`, and
  verifies the version the running build reports through `/api/status`, then
  prepares the three files the self-updater needs (the executable, its
  `.sig` and `checksums.txt`) and, with the owner's consent, a draft GitHub Release. The Go
  build takes its version from the latest git tag (Makefile `git describe`),
  so a release is only correct when the tag exists before building. Use when
  the user asks to package/release telebrain or cut a build for testing. There
  is no installer yet; do not run the removed Tauri `scripts/package.ps1`.
---

# Package a telebrain release（Go）

Go 版的版本字串在建置時由 Makefile 注入：`VERSION` 取自 `git describe --tags --abbrev=0`（去掉開頭的 `v`），最後的格式是 `<tag版號>+<commit>`。所以版號只來自 git tag，沒有其他檔案要改；**沒先打新 tag 就建置，產物會帶舊版號**。

目前還沒有安裝程式（WebView2 檢查、版本號來源都另開規格處理），產物是 repo 根目錄的 `telebrain-desktop.exe`，以及發布用的三個檔（`dist/` 已在 .gitignore）：

- `dist/telebrain-desktop-v<version>-windows-amd64.exe`
- `dist/telebrain-desktop-v<version>-windows-amd64.exe.sig`
- `dist/checksums.txt`

系統匣版靠 GitHub Release 自我更新：它只認最新的**正式**版（草稿、預發布不算），資產要恰好有一個上面格式的執行檔（版號是三段數字、與 tag 相同），且 `checksums.txt` 裡有它的 SHA256；缺任一項，使用者端會顯示「這個發布缺少可驗證的執行檔」。

## 契約

| 項 | 值 |
|----|-----|
| 版本來源 | 最近的 git tag（`vX.Y.Z`） |
| Changelog | `CHANGELOG.md`，Keep a Changelog 格式 |
| 建置指令 | `make build-desktop`（repo 根目錄；產生 `telebrain-desktop.exe`，`-H windowsgui`） |
| 版本驗證 | 啟動後 `GET /api/status` 的 `version` |
| 發布資產 | `telebrain-desktop-v<version>-windows-amd64.exe` 、同名加 `.sig` 的簽章與 `checksums.txt`（`sha256sum` 格式） |
| 發布位置 | GitHub Release `v<version>`（先草稿） |

## 步驟

### 1. 讀目前版本與未發布的變更

- `git describe --tags --abbrev=0` 取得目前的 tag。
- 讀 `CHANGELOG.md` 的 `## [Unreleased]`。
  - 區塊是空的 → 停下來問使用者要補上變更項目，還是只是重新建置同一版。不要自己編版本說明。

### 2. 決定新版號

用 `git log --oneline <上一個 tag>..HEAD` 搭配 Unreleased 內容判斷 semver 量級：
- 只有 Fixed → patch
- 有 Added 或新能力 → minor
- 有 BREAKING → major（還在 0.y.z 時先跟使用者確認）

用 AskUserQuestion 請使用者確認建議版號，或讓使用者自己指定。

### 3. 更新 changelog

把 `## [Unreleased]` 底下的內容原封不動搬到新的 `## [<version>] - <今天日期，使用者本地時區>`。`## [Unreleased]` 標題保留，底下清空。

### 4. 打 tag（使用者決定）

版號只來自 tag，所以建置前必須先有 tag。詢問使用者：
- 要不要現在 commit changelog 的變更，並打 `git tag v<version>`。
- 推送 tag 是另一個決定，不要自動推。

使用者不想現在打 tag：說明建置出來的版本字串會是舊 tag，等使用者決定後再建置。

### 5. 建置

```powershell
make build-desktop
```

執行中的 `telebrain-desktop.exe` 會鎖檔，建置前要先停掉（見 `restart-telebrain`）。

### 6. 驗證版號

用 `restart-telebrain` 的步驟以新的執行檔啟動，然後：

```powershell
(Invoke-RestMethod http://127.0.0.1:<port>/api/status).version
```

版本字串必須以新版號開頭（`<version>+<commit>`）。不符就回報實際值，檢查 tag 是否在建置前就已建立、HEAD 是否正確。

### 7. 產生發布資產

版號驗證通過、且工作樹沒有未提交的改動（`git status --short` 只剩 changelog 相關以外的項目時要先問）才做。只在本機產生檔案：

```powershell
New-Item -ItemType Directory -Force dist | Out-Null
$name = "telebrain-desktop-v<version>-windows-amd64.exe"
Copy-Item telebrain-desktop.exe "dist/$name"
$hash = (Get-FileHash "dist/$name" -Algorithm SHA256).Hash.ToLower()
[IO.File]::WriteAllText("$PWD/dist/checksums.txt", "$hash  $name`n")
```

同名檔已存在時先問使用者要不要覆寫。

**自我核對**（不通過就停下回報）：

```powershell
$line = (Get-Content dist/checksums.txt -Raw).TrimEnd("`n") -split '  '
$line[1] -eq $name -and $line[0] -eq (Get-FileHash "dist/$name" -Algorithm SHA256).Hash.ToLower()
```

簽章：程式釘住發布公鑰（`services/desktop/selfupdate/release_key.go`）後，缺 `.sig` 或簽錯的發布會被已安裝的版本拒絕（`signature_invalid`）。執行檔定案後才簽，重新建置就要重簽；檔名必須是上面的正式檔名，因為簽章包含檔名。

```powershell
go run . release sign --key E:\workspace\github\keys\telebrain-release.pem "dist/$name"
if ($LASTEXITCODE -ne 0 -or -not (Test-Path "dist/$name.sig")) { throw '簽章失敗，停止發布' }
```

私鑰和釘住的公鑰不同時指令會拒簽。不要讀出、複製或顯示私鑰內容；私鑰不在該路徑時停下來問擁有者，不要重新產生金鑰（換金鑰會讓已安裝的版本無法自動更新）。

再把 `CHANGELOG.md` 中 `## [<version>]` 那一段（不含標題）存成 `dist/release-notes.md`。它會原樣顯示在使用者的控制台。

### 8. 建 GitHub Release 草稿（**對外動作，需擁有者同意**）

先問擁有者要不要上傳草稿。同意後才執行：

```powershell
gh release create v<version> --draft --title v<version> --notes-file dist/release-notes.md "dist/$name" "dist/$name.sig" dist/checksums.txt
```

把草稿網址給擁有者過目。

### 9. 發布（**對外動作，需擁有者看過草稿後同意**）

依序做，每一步都要擁有者同意：

1. 推 commit 與 tag：`git push origin <branch>`、`git push origin v<version>`。
2. 確認遠端 tag 指到建置的那個 commit：`git ls-remote --tags origin v<version>`。tag 沒推上去就轉正式，GitHub 會把 tag 建在預設分支的最新 commit。
3. 草稿轉正式：`gh release edit v<version> --draft=false --latest`。轉正式後，已安裝的系統匣版會在 6 小時內看到新版。

發現問題時把 Release 改回草稿（`gh release edit v<version> --draft=true`，同樣先問）；已更新的使用者要手動換回舊 exe。

### 10. 回報

舊版號 → 新版號、changelog 搬了哪些項目、產物路徑與大小、`checksums.txt` 內容、`/api/status` 回報的版本字串、Release 停在草稿還是已發布。

## 不要做

- 不要在 Unreleased 是空的時候自己編變更項目。
- 不要跳過版號確認。
- 不要沒打 tag 就宣稱建置的是新版。
- 不要自動 `git commit`、`git tag`、`git push`、`gh release create`、`gh release edit`，都要等擁有者同意。
- 不要在版號驗證失敗時產生發布資產，也不要把資料庫、日誌放進 Release。
- 不要用預發布版號（例如 `-rc1`）發給使用者：更新器不認。
- 不要執行已移除的 `scripts/package.ps1`、`cargo`、`tauri`。

## 範例觸發

- 「幫我打包一個新版本」
- 「cut 一個 release」
