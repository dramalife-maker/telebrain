## 1. 後端：共用驗證、預覽與建立

- [x] 1.1 實作「Shared schedule creation validation」的共用部分：新增 `src/schedule_create.rs`，把 `schedule_add`（`src/mcp/tools.rs`）的全部驗證、錯誤文字、首次觸發計算與寫入抽成 `validate_new_schedule` 與 `create_schedule`，`schedule_add` 改呼叫它（MCP 專屬的 thread 補齊留在 `schedule_add`）。驗證：`cargo test` 中 `schedule_add` 既有測試不改期望值且通過，並為共用函式補單元測試（static 帶 agent 欄位、未知 agent、已過期一次性、壞 cron）。
- [x] 1.2 [after: 1.1] 實作「Schedule rule preview」與「Shared schedule creation validation」的網頁建立：新增 `POST /api/schedules/preview`（設計「預覽接口不經大腦」）與 `POST /api/schedules`（設計「共用建立驗證」）（`src/settings/handlers.rs` 註冊於設定 router，同 same-origin 保護），建立時另檢查 `chat_id` 在 `chat.allowed`、以請求的 `message_thread_id` 為準、回 201 與 `GET /api/schedules/{id}` 相同形狀。驗證：`src/settings/tests.rs` 涵蓋規格的 Create from the panel、Chat outside the allowlist、Expired one-time schedule、Weekly rule、Invalid rule。

## 2. 後端：大腦草稿

- [x] 2.1 [after: 1.1] 實作「Schedule draft from a sentence」的草稿產生（設計「草稿以大腦 agent 的短命 session 產生」「草稿 prompt 與輸出」）：新增 `src/schedule_draft.rs`，含 `DraftContext`、草稿 prompt 建構、輸出解析（取第一個完整 JSON 物件、`{"error"}`、缺欄位）、主場 thread 與 `agent_model` null 補齊、以共用驗證檢查並算 `next_run`；`ScheduleDrafter` trait 與比照 `AcpRequestClassifier` 的 `AcpScheduleDrafter`（大腦 agent／model、Bypass、無 MCP、拒絕權限、drop 時關閉 session）。驗證：解析與補齊的單元測試（前後夾雜文字的 JSON、error 物件、缺 title、非允許 chat、未指名聊天落到主場）。
- [x] 2.2 [after: 2.1, 1.2] 實作 `POST /api/schedules/draft`（設計「同步等待與取消」）：`SettingsState` 新增 `schedule_drafter`，`main` 在 store 就緒時注入、設定模式為 `None`；handler 120 秒逾時、同時間一個請求、回應碼依規格。驗證：以假 drafter 的接口測試涵蓋 Weekly reminder（且未建立排程）、Agent declines、Draft outside the allowlist、Second draft while one is running、逾時（測試注入極短逾時）回 504、未注入回 503。

## 3. 前端

- [x] 3.1 [after: 2.2] 實作「New schedule card」：排程頁右下 `＋ 新增排程` 與卡片（依 design 的 Design Source 數值），新增 `src/static/js/schedule/create.js` 並在 `index.html` 於 `detail.js` 之後、`settings/` 之前載入；`showTool` 只在排程頁顯示；送出、等待文案、AbortController 取消、錯誤保留句子、Esc／Ctrl+Enter。驗證：`scripts/test-control-panel.cjs` 涵蓋 Only on the Schedule tool、Cancel while waiting（斷言請求被中止）、Draft fails。
- [x] 3.2 [after: 3.1] 實作「Editable schedule confirmation」（設計「確認卡規則編輯器」）：確認區各欄位、執行方式切換時內容標籤與 Agent 下拉、規則編輯器 5 種形狀與進階 cron、多時間分鐘檢查、規則變動後呼叫 preview 更新下次執行或顯示錯誤並停用建立、重新描述保留句子。驗證：測試涵蓋 Change the time、Mixed minutes、Unsupported drafted rule，以及規格範例表每一列的 cron 對應。
- [x] 3.3 [after: 3.2] 實作「Create the confirmed schedule」：送出 body（提醒時不帶 agent 欄位、`agent_model` null、沿用草稿的 sphere／thread／project）、成功後 `openScheduleDetail(<id>)` 並以 `role="status"` 提示 `已建立`、失敗保留欄位。驗證：測試涵蓋 Create（斷言 POST body）、Create fails，並以 390 寬斷言卡片無文件層級水平溢位。

## 4. 文件與驗收

- [x] 4.1 [after: 3.3] `docs/design/frontend.md` 加入 `schedule/create.js` 與載入順序；`docs/design/implementation-gap.md` 排程節把「網頁新增」標為完成並註明詳情改時間仍待後續；`cargo test`、`cargo clippy --all-targets`、`cargo fmt --check` 與 `node scripts/test-control-panel.cjs` 通過；1440／1024／390 截圖（repo 外）檢查卡片三種狀態（輸入、等待、確認）。
