<tl;dr>
**何時要想起這則：** 新增會寫出密鑰、憑證或登入狀態的檔案時（session、token、暫存檔），或 commit 前檢查 untracked 檔案時。
**不要做：**
- 不要只忽略主要副檔名就視為安全，暫存（`.tmp`）與備份副檔名也要檢查。
- 不要用 `git add -A` 整包加入 staged 變更。
**要做：**
- 在 `.gitignore` 補上暫存副檔名（例如 `*.session.tmp`）。
- 用 `git check-ignore -v <檔名>` 確認忽略規則生效。
- commit 前逐檔檢查 staged 清單。
**意圖：** 登入憑證與 token 絕不能進入 repo。
**自問：** 這個程式寫出的暫存或備份檔，會不會落在現有 ignore 規則之外？
</tl;dr>

## 使用者為何希望這樣改（意圖）

登入憑證與 token 絕不能進入 repo。

## 問題描述

`.gitignore` 只包含 `*.session`。正式 bot 運作時會產生 `telegram_user.session.tmp`（個人帳號登入的暫存檔，屬敏感資料）。該檔案出現在 main 的 untracked 檔案中，存在被誤 commit 的風險。

## 錯誤原因

忽略規則只涵蓋最終副檔名 `*.session`，未涵蓋程式寫入過程中產生的暫存副檔名 `*.session.tmp`。

## 解決方法

- `.gitignore` 新增 `*.session.tmp`。
- 以 `git check-ignore -v telegram_user.session.tmp` 確認規則生效。
- commit：`20e8d48`。

## 避免方法

- 新增會寫出密鑰或登入狀態的檔案時，同時檢查其暫存與備份副檔名是否被忽略。
- commit 前逐檔檢查 staged 清單，不使用 `git add -A` 整包加入。

## 相關檔案

- `.gitignore`
