# 共用工作樹：commit 與正式建置會帶到工人進行中的檔

- 日期：2026-12-02
- 類型：process

## 發生什麼

1. pm2 驗收 connector-param-options 時，`git add` 用的是 commit 當下 `git status` 算出的清單，而不是五號完工回報的清單。比對檔案和 commit 之間隔了幾分鐘（跑契約測試）；這段時間五號已經開始第 2 份 connector-editor-redesign，所以 a42507d2 多帶了 `domain/todosync/suggest.go`、`suggest_test.go`、`views/index.html`、`views/css/pages.css`、`views/js/app.js`。那個 commit 單獨跑時，連接器對話框是壞的：HTML 是新版，`todo-sync.js` 還是舊版。
2. 在工作樹裡跑 `make build-desktop`，建出來的是「HEAD＋所有未 commit 改動」，版本字串卻是 `<version>+<HEAD>`。正式環境 0.12.0+a42507d2 實際上含有第 2 份做到一半的前端。

## 規則

- commit 時一律用完工回報的檔案清單做 `git add -- <清單>`，不要用 `git status` 重算的清單。commit 前再跑一次 `git status`，只是用來確認沒有漏掉檔案，不是用來決定要 stage 哪些檔。
- 工作樹裡有別人的未 commit 改動時，正式建置要從乾淨副本做：
  1. `git archive -o x.tar HEAD`，再 `tar -xf`。
  2. 在副本裡跑 `make build-desktop VERSION=<v> GIT_COMMIT=<hash>`。副本沒有 .git，所以這兩個值要明確傳入。
  3. 停掉正式實例，把 exe 複製回 repo 根目錄，再用 `explorer.exe` 啟動。
