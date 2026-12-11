# 共用工作樹：commit 與正式建置會帶到工人進行中的檔

- 日期：2026-12-02
- 類型：process

## 發生什麼

1. pm2 驗收 connector-param-options 時，`git add` 用的是 commit 當下 `git status` 算出的清單，而不是五號完工回報的清單。比對檔案和 commit 之間隔了幾分鐘（跑契約測試）；這段時間五號已經開始第 2 份 connector-editor-redesign，所以 a42507d2 多帶了 `domain/todosync/suggest.go`、`suggest_test.go`、`views/index.html`、`views/css/pages.css`、`views/js/app.js`。那個 commit 單獨跑時，連接器對話框是壞的：HTML 是新版，`todo-sync.js` 還是舊版。
2. 在工作樹裡跑 `make build-desktop`，建出來的是「HEAD＋所有未 commit 改動」，版本字串卻是 `<version>+<HEAD>`。正式環境 0.12.0+a42507d2 實際上含有第 2 份做到一半的前端。

3. 同一天 connector-test-push-flow 又出事：照清單 stage 了，但 `routers/console.go`、`cmd/server/wire.go`、`cmd/server/wire_gen.go` 這三個檔同時被另一份工作（inbox-dialog-search）改到。驗收完到 stage 的這段時間，別人加的那幾行也被一起 stage 進去，可是對應的 controller 和 query 沒有一起進來，結果 e8bf2621 在乾淨副本裡編不過。後來用 `git update-index --cacheinfo` 只在 index 拿掉那幾行，補成 0b853a76、6ea92337，工作樹裡的版本沒動。

## 規則

- commit 時一律用完工回報的檔案清單做 `git add -- <清單>`，不要用 `git status` 重算的清單。commit 前再跑一次 `git status`，只是用來確認沒有漏掉檔案，不是用來決定要 stage 哪些檔。
- 工作樹裡有別人的未 commit 改動時，正式建置要從乾淨副本做：
  1. `git archive -o x.tar HEAD`，再 `tar -xf`。
  2. 在副本裡跑 `make build-desktop VERSION=<v> GIT_COMMIT=<hash>`。副本沒有 .git，所以這兩個值要明確傳入。
  3. 停掉正式實例，把 exe 複製回 repo 根目錄，再用 `explorer.exe` 啟動。
- commit 前要編譯「實際 stage 的內容」，因為清單上的檔可能也被別人改了：
  1. `git write-tree` 取得 stage 內容的 tree。
  2. `git archive` 那個 tree，在暫存資料夾解開。
  3. 跑 `go build ./...`，編過才 commit。
- commit 前再跑一次 `git write-tree`，和驗收時記下的 tree 比對；不同就停下，先 `git diff <驗收 tree> <目前 tree>` 查是誰改了什麼，不要 commit，更不要部署。2026-12-07 advice-auto-ask 驗收途中，有人把 migration 1796540000 的 CHECK 改掉並 `git add`。腳本雖然印出了 tree，卻沒有比對就直接 commit、停機、跑 migration，正式環境跑的是沒驗收過的版本（事後補測才確認沒問題）。比對要寫在腳本裡（不同就 `return`），不能靠人看輸出。
- 暫存區是共用的：pm2 驗收期間 index 裡放著工人的整批檔，其他 session commit 自己的檔必須用 `git commit -- <檔案>`，不可只下 `git commit`。2026-12-11 pm1 在 pm2 跑契約測試時用不帶路徑的 `git commit` 提交 problems 文件，a45be42d 因此連同 auto-ask-send-draft 的 56 個檔一起進去。tree 比對擋下了 pm2 的 commit；用 `git diff <驗收 tree> <HEAD 的 tree>` 確認多出的只有那份文件後，直接從 HEAD 部署，沒有改寫歷史。
- `git commit -- <路徑>` 取的是工作樹當下的內容，不是暫存區，也繞過 tree 比對。pm2 commit 工人的檔必須用不帶路徑的 `git commit`：先確認 `git diff --cached --name-only` 只有回報清單，tree 比對通過才 commit。2026-12-11 pm2 用 `git commit -- <3 檔>` 提交草稿檢查第二輪，期間五號誤把下一輪的 11 行測試寫進主工作樹，8eed7651 因此是紅的；後來用 `git update-index --cacheinfo` 換回驗收版的 blob，amend 成 ae09310e。
