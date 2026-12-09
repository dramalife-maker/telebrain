# 同事群組的 Bot：不受信任的對話要用另一條路由與最小 session

- 日期：2026-12-09
- 類型：security

## 發生什麼

coworker-bot 讓同事在群組裡 @Bot 問事情。發問的人不是擁有者，所以整條路都當成不受信任的來源處理。這個功能分三批上線：

1. 第一批只加設定與資料表，同事群組完全不進 allowlist，訊息與按鈕都到不了大腦，所以上線也安全。
2. 第二批：同事群組的訊息只走 `services/coworker`，不碰大腦、指令與附件下載。session 只用 claude-code，不載入設定檔、記憶、claude.ai 連接器、使用者 MCP 與內建工具（`strictMcpConfig`），只有 7 個唯讀工具加上專用閘門；不 resume，也不留 session 紀錄。另外設 `CLAUDE_CODE_SESSION_ORIGIN`，訂閱登入時帳號 email 才不會進 context。答不出來就轉問擁有者。排程、追蹤、`send_message`、`send_file` 都不能指向同事群組。
3. 第三批：排程下拉不列同事群組；「記下來」的標題和發問者名字用同一套清理（括號、控制字元、零寬與雙向字元）。

驗收的變異全部會被抓到：

- `strictMcpConfig`、session origin → `Test_Backend_MCPToolsOnlySession`
- 記憶標籤篩選 → `Test_Coworker_ReadsOnlyAllowedMemories`
- 閘門工具名 → `Test_Gate_AllowsOnlyTheCoworkerTools`
- 功能開關 → `Test_Service_IgnoresWhatItMustNotAnswer`
- allowlist 排除 → `Test_Allowlist_CoworkerGroupsAreNotTrusted`
- 排程下拉
- 標題清理

已知、刻意接受的殘留：bot 的工作目錄路徑、作業系統、模型名稱，仍可能被同事套出。claude-agent-acp 升級後，email 是否還擋得住要重測。

## 規則

- 不受信任的人能觸發的 AI 回合，要走獨立路由：不共用大腦的 session、工具與記憶，只給完成任務需要的最小唯讀工具，並配專用閘門。
- 大功能分批上線時，第一批先「完全擋住」，只放設定與資料結構，讓每一批單獨上線都安全。
- 每一層隔離（設定檔、MCP、工具名、記憶篩選、功能開關、發訊目標）都要有一個變異能抓到的測試。外部 CLI 升級後，靠它的環境變數擋住的資訊要重新實測。
- 共用工作樹時，工人可能在你驗收期間開始下一批：先 stage 回報清單、記下 tree；pre-commit 的 gofmt 會掃到工人進行中的檔案，請他格式化（不要 stage），不要用 `--no-verify`。
