<!--
Each task: behavior/contract + verification. File paths are locators only.
tdd: true — 先寫失敗測試再實作。
-->

## 1. SQLite 設定與 schema

- [x] 1.1 依 Decision「Digest 為內建 job，時刻存 SQLite」與 Requirement「SQLite stores inbox secretary and user-client settings」：開庫後 digest 時刻／保留天數／DM‧群組白名單 schema 存在，未設定時載入預設 `12:30` 與 `20:00`；驗證：對應單元測試（Schema present after connect、Default digest times when unset、Round-trip digest times and whitelists）
- [x] 1.2 依 Requirement「User-client session material is not stored inside app_settings plaintext columns casually」：settings 只持久化「已設定／路徑或旗標」，API 不回傳 raw session；驗證：Save records session configured without UI secret echo 測試

## 2. User client 登入與生命週期

- [x] 2.1 依 Decision「MTProto 函式庫採 Rust `grammers`（或同等純 Rust MTProto client）」與 Requirement「User client is optional and gates the inbox secretary」：無有效 session 時擷取與 digest 皆 no-op，有 session 才啟用；驗證：No session keeps inbox off、Valid session enables inbox 測試
- [x] 2.2 依 Requirement「Desktop settings can complete user-client login」與 Decision「User client 與 bot 並行；inbox 以 session 有無為總開關」：設定 API 完成 api_id／api_hash／手機碼／2FA 流程並落地 session 檔；驗證：Successful login persists session、2FA required 測試（可對 auth 狀態機 mock）
- [x] 2.3 依 Requirement「Session failure disables inbox after retries and alerts」：超過重試預算後停用 inbox、主場告警、設定頁需重登；驗證：Transient failure recovers without alert、Exhausted retries disable and alert 測試

## 3. Inbox 擷取（JSONL）

- [x] 3.1 依 Decision「擷取寫 per-chat JSONL；狀態標記可同檔或旁路 index」與 Requirement「Inbox listen lists are separate DM and group whitelists」：空白名單不聽、DM／群組名單獨立；驗證：Empty DM whitelist listens to nothing、Whitelisted DM is captured、Group whitelist is independent of DM whitelist 測試
- [x] 3.2 依 Requirement「Group messages require mention of or reply to the operator」：群組僅 @本人或 reply-to 本人才寫入；驗證：Group @mention is captured、Group reply-to-operator is captured、Group message without mention or reply is ignored 測試
- [x] 3.3 依 Requirement「Per-chat JSONL records inbound and operator outbound traffic」「Capture stores chat and topic display names when available」與「Media without downloadable understanding stores metadata only」：in／out 行含 `thread_id` 與可取得的 `chat_title`／`thread_title`，媒體只記 metadata；驗證：Inbound text line shape、Forum topic message stores thread_id、DM or General uses null thread_id、Operator reply is recorded as outbound、Group title written on capture、Missing title still captures the message、Photo without caption stores metadata、Caption is stored as text when present 測試
- [x] 3.4 依 Decision「保留策略：天數上限 + 已處理可提早清」與 Requirement「Captured raw rows expire by retention policy」：raw 逾齡刪除、captured／dismissed 可提早清；驗證：Old raw row is pruned、Processed row can prune earlier 測試

## 4. Digest 分析、summary、確認與 mytodo

- [x] 4.1 依 Decision「Digest 為內建 job，時刻存 SQLite」與 Requirement「Built-in digest runs at configured local times」：依 `scheduler_timezone` 在設定時刻觸發，無 session 則 no-op，不寫入 `schedules` 表；驗證：Default times fire in scheduler timezone、Updated times are used without redeploying code、No session makes digest a no-op 測試
- [x] 4.1b 依 Decision「群組／頻道／topic 顯示名稱：收訊優先，digest 補齊」與 Requirement「Digest resolves missing chat and topic display names」：缺名 peer／topic 每輪至多解析一次，失敗 fallback id，結果用於 summary／確認／mytodo 並可快取；驗證：Missing group title resolved once per digest、Title resolution failure falls back to id 測試
- [x] 4.2 依 Decision「分析在內建 job 內完成，不注入日常 brain session」與 Requirement「Digest selects unreplied request-like candidates」：同一 `chat_id`+`thread_id` 未回覆 + 模型判定才成候選，已 captured／dismissed 不再提出，跨 topic 回覆不抑制；驗證：Unreplied task becomes a candidate、Operator reply suppresses candidacy、Reply in another topic does not suppress、Previously dismissed item is not proposed again 測試
- [x] 4.3 依 Decision「Summary 與候選顯示／mytodo 字串格式」與 Requirement「Digest writes per-thread period summaries for later retrieval」「Summary retention outlives or matches raw retention configuration」：寫出 `inbox/summaries/<chat_id>/<thread_key>/<period_id>.md`（null thread 用 `_`），同群多 topic 各一檔不覆蓋；MCP 以 chat+thread+period 可讀；summary 保留天數規則成立；驗證：Summary file created for a DM or General thread、Two forum topics get separate summary files、Summary body has required sections、MCP can read a summary、Summary kept longer than raw by default 測試
- [x] 4.4 依 Decision「Summary 與候選顯示／mytodo 字串格式」「確認通道用 bot 主場 + callback」與 Requirement「Digest asks confirmation via bot home before mytodo」：確認訊息前綴與 `candidate_label` 規則、多行 `[inbox]` todo content、captured／dismissed、不呼叫 Notion、callback 冪等；驗證：Confirm list is delivered on bot home、Candidate label uses title and excerpt、Add writes structured mytodo and marks captured、Dismiss marks dismissed without mytodo、Duplicate callback is idempotent 測試
- [x] 4.5 依 Requirement「Analysis failure does not corrupt capture logs」：模型失敗不寫 mytodo、JSONL 完好、主場通知失敗；驗證：Model error skips mytodo writes 測試

## 5. 設定頁與 MCP

- [x] 5.1 依 Decision「白名單維護：設定頁手填 + 從最近對話挑選」與 Requirement「Settings page exposes user-client login and status」「Settings page manages inbox whitelist, digest times, and retention」「Settings can edit whitelists manually and from recent chats」：設定頁可登入／看狀態、編時刻與保留、手填白名單、連線後從最近對話挑選；驗證：Login section visible、Connected status without session echo、Digest times editable in UI、Manual whitelist edit persists、Recent-dialog picker requires connected client、Pick from recent dialogs 相關頁面／API 測試
- [x] 5.2 依 Requirement「Operators can read and change digest schedule through MCP and settings」：MCP `inbox_schedule_get`／`inbox_schedule_set` 與設定頁讀同一 SQLite 真相；驗證：MCP get returns configured times、MCP set updates times 測試

## 6. 接線與回歸

- [x] 6.1 在應用啟動路徑掛上 user client（可選）與 inbox 擷取／digest／retention／callback，與既有 bot 並行；驗證：無 session 時既有 `cargo test` 與手動 bot 路徑不受影響；有 session 時手動煙測「收訊→調時刻→確認→mytodo」
- [x] 6.2 全庫測試通過；驗證：`cargo test`





