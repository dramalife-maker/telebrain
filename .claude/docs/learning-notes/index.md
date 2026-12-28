# Learning Notes

讀碼／改碼前掃一眼。細節在各篇；這裡只列標題與要點。

## 粗心疏忽 (Typo)

| 日期 | 檔案 | 摘要 |
|------|------|----------|
| 2026-08-20 | [typo: view-project panel missing CSS](./2026-08-20/typo.md) | `#view-project` 面板漏加共用 CSS 規則，視窗縮放時版面跑掉 |
| 2026-11-21 | [typo: ignored source directory left out of commit](./2026-11-21/typo.md) | `logs/` 忽略規則吃掉 `controllers/logs`；commit 後要從 `git archive HEAD` 建置驗證 |
| 2026-12-24 | [typo: stale commit message file](./2026-12-24/typo.md) | 前置步驟中止後沿用舊訊息檔 commit；寫訊息檔與 `git commit -F` 同一步，commit 後看 `git log -1` |

## 知識缺口 (Knowledge Gap)

| 日期 | 檔案 | 摘要 |
|------|------|----------|
| 2026-08-20 | [knowledge-gap: Windows process flags](./2026-08-20/knowledge-gap.md) | Windows 平台特性：GUI 應用 spawn 子行程的可見性問題 |
| 2026-09-03 | [knowledge-gap: viewport height chain for sticky header](./2026-09-03/knowledge-gap.md) | 置頂凍結需 shell 鎖高 + 僅 `.main-body` 捲動，不能只靠 DOM 順序或 `min-height: 100vh` |
| 2026-11-21 | [knowledge-gap: Go net/http error leaks token](./2026-11-21/knowledge-gap.md) | URL 含密鑰時，`*url.Error` 會把 token 帶進錯誤字串；回傳前必須去掉 URL 並遮罩 |
| 2026-11-21 | [knowledge-gap: Spectra in git worktree](./2026-11-21/knowledge-gap.md) | 在 worktree 執行 spectra 會讀寫 main 的 `openspec/`；契約測試需 `GOWORK=off` |
| 2026-11-21 | [knowledge-gap: kill process tree before closing stdin](./2026-11-21/knowledge-gap.md) | 關 agent 要先終止行程樹再關 stdin，否則子行程變孤兒無法被 taskkill /T 找到 |
| 2026-11-23 | [knowledge-gap: verify security tests by disabling the guard](./2026-11-23/knowledge-gap.md) | 安全測試要暫時讓防護函式直接回傳原值，確認測試會失敗；乾淨建置 go-rewrite 不可設 `GOWORK=off` |
| 2026-11-26 | [knowledge-gap: ACP upgrade changed permission titles](./2026-11-26/knowledge-gap.md) | 升級 ACP 轉接器後權限 title 格式會變；精確比對的閘門要補新格式並跑一次真排程 |
| 2026-11-30 | [knowledge-gap: double-click via Explorer and cobra mousetrap](./2026-11-30/knowledge-gap.md) | 驗收點兩下要用 explorer.exe 啟動；cobra 的 GUI 程式要清空 MousetrapHelpText |
| 2026-12-01 | [knowledge-gap: REMOVED delta placement](./2026-12-01/knowledge-gap.md) | 寫 REMOVED 前先 grep 主規格確認 requirement 所在的 capability |
| 2026-12-03 | [powershell-backtick-escapes-in-docs](./2026-12-03/powershell-backtick-escapes-in-docs.md) | PowerShell 雙引號字串會把 Markdown 反引號當跳脫（`b `t `r 變控制字元）；用 Write/Edit 或單引號 here-string，驗收掃控制字元 |
| 2026-12-14 | [knowledge-gap: new link table needs event topics](./2026-12-14/knowledge-gap.md) | 新增會同步寫入既有資料的表時，事件對應要涵蓋所有受影響畫面的主題；逐條拿掉主題跑測試 |
| 2026-12-16 | [knowledge-gap: safety-check default must be pinned by test](./2026-12-16/knowledge-gap.md) | 安全檢查的預設值（如釘住的公鑰）要有測試直接斷言；變異要含清空設定、預設來源不帶設定、忽略錯誤 |
| 2026-12-21 | [knowledge-gap: frontend first-load value and layered guards](./2026-12-21/knowledge-gap.md) | 假 API 畫面測試擋不到前後端參數不合（首次載入的 after=0）；多層條件每層都要有只靠它擋下的測試 |
| 2026-12-24 | [knowledge-gap: validate after normalising UNC paths](./2026-12-24/knowledge-gap.md) | 使用者路徑先正規化再驗證；Windows 正斜線 UNC 會連 SMB；呼叫端必須處理 ok=false |
| 2026-12-24 | [knowledge-gap: USERPROFILE for test home isolation](./2026-12-24/knowledge-gap.md) | Windows 測試隔離家目錄要同時設 USERPROFILE／HOMEDRIVE／HOMEPATH，harness 測試斷言之 |

## 架構缺陷 (Architecture Defect)

| 日期 | 檔案 | 摘要 |
|------|------|----------|
| 2026-08-20 | [architecture-defect: multiple sources of truth](./2026-08-20/architecture-defect.md) | 配置層與 API 層未耦合，導致命令路徑有多重事實來源 |
| 2026-12-08 | [advice-title-stable-field](./2026-12-08/advice-title-stable-field.md) | 卡片標題與 AI 每輪重寫的摘要分開存；沿用舊值寫在 SQL 寫入層；舊資料退回與指紋相容要有測試 |
| 2026-12-08 | [prompt-markers-not-forgeable](./2026-12-08/prompt-markers-not-forgeable.md) | 給模型的系統標記與行首格式，不受信任的寄件人／內文要剔除或轉換，只有系統寫得出；新增標記時檢查偽造與模仿行首 |
| 2026-12-08 | [tool-output-matches-checker](./2026-12-08/tool-output-matches-checker.md) | 給 AI 拿去呼叫別的工具的值（路徑、id）要用檢查端同一函式算出並以測試鎖住；清單工具回 JSON；驗收途中規格改掉先清暫存 |
| 2026-12-08 | [habit-learning-trust-boundaries](./2026-12-08/habit-learning-trust-boundaries.md) | 影響 prompt 的資料寫入路徑要收窄、不受信任來源一律拒絕；用 id 指舊資料要再比 created_at 防 SQLite 重用 id；實驗功能關閉時也不注入 prompt |
| 2026-12-09 | [coworker-session-isolation](./2026-12-09/coworker-session-isolation.md) | 不受信任者觸發的 AI 回合走獨立路由與最小唯讀 session＋專用閘門；分批上線第一批先完全擋住；每層隔離都要有變異抓得到的測試 |
| 2026-12-14 | [architecture-defect: untrusted candidate title](./2026-12-14/architecture-defect.md) | 不受信任來源的短標題只在 domain 單一函式清理一次，寫入與顯示都只信任它；上限要有測試綁定 |
| 2026-12-24 | [architecture-defect: status transitions as one table](./2026-12-24/architecture-defect.md) | 多寫入者的狀態欄位要把所有狀態 × 寫入動作列成單一轉換表，並用測試逐格對照；逐條 review 會漏組合 |
| 2026-12-21 | [architecture-defect: resolve by user-given name](./2026-12-21/architecture-defect.md) | 工作室以使用者自取的 agent 名稱解析，正式環境失效；改存 provider_id 依種類判斷；測試 agent 名稱不可與種類名稱相同 |
| 2026-12-28 | [architecture-defect: silence option without fallback](./2026-12-28/architecture-defect.md) | 通知提示詞給 AI「沉默」選項，但 PM 直接回答的路徑沒有後續報告；沉默路徑要有非 AI 的固定退回訊息 |

## 需求誤解 (Requirement Misunderstanding)

| 日期 | 檔案 | 摘要 |
|------|------|----------|
| 2026-08-20 | [requirement-misunderstanding: API ignores user config](./2026-08-20/requirement-misunderstanding.md) | `/api/models` 刷新時硬編預設命令，忽視使用者在 config.yaml 的實際設定 |
| 2026-09-03 | [requirement-misunderstanding: settings tab list actions](./2026-09-03/requirement-misunderstanding.md) | 改共用儲存 header ≠ 各 tab 列表「新增一列」已可及；要掃齊 sibling tab／panel |
| 2026-11-18 | [requirement-misunderstanding: sync stop between items](./2026-11-18/requirement-misunderstanding.md) | 背景批次的收工要在每一筆外部呼叫前檢查，只等進行中的那一次 |
| 2026-11-21 | [requirement-misunderstanding: private path in public docs](./2026-11-21/requirement-misunderstanding.md) | repo 文件不寫使用者私人本機路徑或專案名，改用泛稱 |
| 2026-12-07 | [home-thread-fallback-every-exit](./2026-12-07/home-thread-fallback-every-exit.md) | 家用群組無話題改送主場話題：domain 單一解析、執行開頭解析一次，followup 完成與通知路徑也要套用；0 與 NULL 同義 |
| 2026-12-15 | [requirement-misunderstanding: advice-dismiss-reason](./2026-12-15/requirement-misunderstanding.md) | 「略過」分「已處理／不需要」兩種原因；狀態由略過／復原／記憶最新一筆決定，只有最新是略過才回傳原因 |
| 2026-12-16 | [requirement-misunderstanding: first digest window skipped prior day](./2026-12-16/requirement-misunderstanding.md) | 首次執行的排程視窗遇時段外延後，會漏掉前一天的時刻；首次執行分支要測跨日，視窗測試要連續跑 |
| 2026-12-24 | [requirement-misunderstanding: per-instance setting without add flow](./2026-12-24/requirement-misunderstanding.md) | 每實例一組的設定要寫完整操作情境（建立第二個實例），驗收從 UI 端到端跑一次 |

## 競態條件 (Race Condition)

| 日期 | 檔案 | 摘要 |
|------|------|----------|
| 2026-11-21 | [race-condition: detail re-render clears DOM](./2026-11-21/race-condition.md) | 重繪同一筆前不可先清空容器，否則 Playwright 會偶發找不到按鈕 |
| 2026-11-21 | [race-condition: background prompt without turn lock](./2026-11-21/race-condition.md) | 背景送給進行中 session 的 prompt 要在回合鎖下以靜默回合送出，並在背景派送避免死鎖 |
| 2026-11-23 | [race-condition: reply before delivery is recorded](./2026-11-23/race-condition.md) | 先送後記的通知，回覆可能早於記錄；查回覆對象前要等送達記錄完成 |
| 2026-11-25 | [race-condition: rename over an open file on Windows](./2026-11-25/race-condition.md) | Windows 上 rename 覆寫被他行程開著的檔案會 Access is denied；要重試並以開著檔案的決定性測試驗證 |
| 2026-12-14 | [race-condition: AI rewrite vs owner edit](./2026-12-14/race-condition.md) | 動到 AI 會改寫、擁有者也可能編輯的欄位時，寫入要 compare-and-set 比對上次自動寫入值；競態測試注入點要在讀與寫之間 |
| 2026-12-24 | [race-condition: archive overwrites concurrent main-spec edit](./2026-12-24/race-condition.md) | 歸檔前逐字比對每個 MODIFIED 區塊與主規格現況；他人在變更開著時改過主規格，要併入後再歸檔 |
| 2026-12-21 | [race-condition: stop before session exists](./2026-12-21/race-condition.md) | 狀態 running 不代表 session 已開；停止前等可觀察事件，用固定延遲重現，不以重跑次數當證據 |
| 2026-12-27 | [race-condition: MODIFIED deletions vs stacked archive](./2026-12-27/race-condition.md) | MODIFIED 刪掉的文字要逐一判斷：proposal 宣告移除才算刻意，否則是覆寫要放回；堆疊變更依相依順序歸檔並重新模擬 |

## 遺留技術債 (Technical Debt)

| 日期 | 檔案 | 摘要 |
|------|------|----------|
| 2026-08-20 | [technical-debt: Windows GUI spawn console](./2026-08-20/technical-debt.md) | GUI app spawn 主控台程式需加 `CREATE_NO_WINDOW` flag |
| 2026-11-21 | [technical-debt: session.tmp not ignored](./2026-11-21/technical-debt.md) | `.gitignore` 需涵蓋 `*.session.tmp`，登入憑證暫存檔不可進 repo |
| 2026-11-23 | [technical-debt: harness writes one implementation's format](./2026-11-23/technical-debt.md) | 契約 harness 直接寫 DB 時要照該列現有格式寫入；不可為測試放寬 Go schema |
| 2026-12-02 | [shared-worktree-commit-and-build](./2026-12-02/shared-worktree-commit-and-build.md) | 共用工作樹：只 stage 完工回報清單；正式建置從 git archive HEAD 的乾淨副本做；commit 前腳本自動比對驗收時的 tree，不同就停 |
| 2026-12-15 | [technical-debt: external PR merge acceptance](./2026-12-15/technical-debt.md) | 外部 PR 合併前以 merge-tree 算合併後 tree，從乾淨副本補跑全套驗收並變異；合併後 HEAD tree 必須等於驗收過的 tree |

## 其他

| 日期 | 檔案 | 摘要 |
|------|------|----------|
| 2026-08-05 | [config-example-comments-minimal](./2026-08-05-config-example-comments-minimal.md) | `config.example.yaml` 註解只寫「是什麼」，不寫行為細節／預設／例外 |
| 2026-12-04 | [self-update-e2e-check](./2026-12-04/self-update-e2e-check.md) | 自動更新端到端驗證步驟（updatetest 建置＋假 GitHub）；Wails helper 只在新版裝不上或啟動不了時還原，成功後刪 .bak；根目錄勿跑 build-desktop |
| 2026-12-07 | [auto-send-from-owner-account](./2026-12-07/auto-send-from-owner-account.md) | 用擁有者帳號自動發訊：驗收只用假 client 與注入錯誤；模型輸出取最後一行再做確定性檢查；模型行為交擁有者實測 |
| 2026-12-08 | [drawer-editing-pattern](./2026-12-08/drawer-editing-pattern.md) | 右側抽屜編輯：未儲存先確認、失敗不關、讀取失敗不能存；按鈕圖示優先，驗收逐顆對 class／圖示；UI 變異失敗可能是 TimeoutError |
| 2026-12-13 | [external-gateway-hardening](./2026-12-13/external-gateway-hardening.md) | 對外入口要逐一看拒絕路徑：拒絕後關連線、拒絕 log 限量、未授權請求不先觸發較貴動作；Funnel 後 per-IP 無效；標記外部資料要 grep 所有輸出點 |
| 2026-12-13 | [defense-layer-needs-own-test](./2026-12-13/defense-layer-needs-own-test.md) | 同一個安全條件有兩層過濾時，每層都要有一個讓前一層放行、只靠它擋住的測試；變異挑最後一道防線改 |
