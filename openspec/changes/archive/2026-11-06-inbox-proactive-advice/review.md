# Independent review: inbox-proactive-advice

Date: 2026-11-05. Review only; application code has not been modified.

## Verdict

Final code-review verdict: the findings below were corrected in the final takeover described at the end of this document. Historical review findings and intermediate resolution claims are retained for traceability. Live Telegram/model validation remains outstanding.

## Findings

1. **P1 — Application binary does not compile.** In `src/main.rs`, App::build calls AcpAdviceAnalyzer::new(config.clone()), but AcpAdviceAnalyzer only defines its public config field and the AdviceAnalyzer trait implementation. There is no new constructor. Independent cargo test emits E0599 at src/main.rs:609. Library-only tests cannot detect this wiring failure.

2. **P1 — Analysis is not restricted to text-only execution.** AcpAdviceAnalyzer opens SessionMode::Auto with DenyAllPermissionGate, but CodexProfile still passes --yolo and ClaudeCodeProfile maps Auto to acceptEdits. Auto-approved built-in tool calls do not require a permission callback. No actual tool-disabling controls are supplied. This is an enforcement gap for untrusted Inbox content, not evidence that a harmful tool call has occurred. The test named advice_analyzer_session_has_no_mcp only asserts config.mcp.host, without opening or intercepting a session. Restrict supported analysis profiles/tools explicitly and test actual session/spawn options; do not describe a deny callback as an OS sandbox.

3. **P2 — Snapshot truncation silently consumes unexamined messages.** select_advice_batches first selects twenty anchors and finally truncates the combined string to 16000 characters without adjusting sources. In the reproduction, twenty 1000-character inbound messages produce sources for all twenty, but IDs 16–20 do not occur in input_snapshot at all. Once saved, source ownership excludes those messages from future selection. Reduce batch ownership to messages actually included or budget truncation per anchor while preserving every anchor.

4. **P2 — Failed persistence is reported as successful delivery.** AdviceRunner::tick ignores record_delivery_success errors and returns a positive delivery count. A SQLite trigger rejecting the sent update yields Ok(1), while the batch remains Ready and no message id is stored. Later ticks send again without advancing delivery failure counters. Other ignored state-write errors can likewise prevent bounded retry bookkeeping. Propagate or explicitly report persistence failures, preserve retry limits, and log exhausted/error outcomes rather than silently swallowing them. This exceeds the already documented crash-window duplicate risk: it reproduces without a crash.

5. **P2 — The valid user-client session gate is missing.** AdviceRunner checks only user_client_configured, unlike the existing inbox_active gate that also validates telegram_user.session. With the flag true, no session file, and a saved ready batch, the reproduction still delivers one notification. Check current Inbox session validity before analysis and unsolicited delivery; a stale flag cannot establish an active session.

## Independent verification

- cargo fmt --check: passed before adding temporary reproduction tests and passed again after moving the reproduction fixture out of the automatic test tree.
- git diff --check: passed.
- spectra validate inbox-proactive-advice: passed. This validates artifacts, not executable behavior.
- cargo test --lib: **821 passed, 0 failed, 1 ignored**.
- cargo test: **failed** with E0599 for the missing AcpAdviceAnalyzer constructor. It also encountered Windows access denied removing target/debug/acp_shim.exe; no running process was stopped to work around this environment condition.
- Three independent regression assertions: **3 failed**, reproducing findings 3–5. The temporary test was compiled with rustc --test against the current library and its matching dependencies/native library paths, bypassing the already broken binary target. The assertions ran to completion against temporary SQLite databases; no real agent or Telegram request was made.
- `review-repro.rs` retains the three reproduction cases outside the automatic test tree. After fixing binary compilation it can be copied to the test directory and run as a normal integration test. It is a diagnostic fixture, not a new runtime module.
- Live Telegram delivery, real agent tool restrictions, and real model suggestion quality remain unverified.

## Scope

Review used the proposal/design/spec contracts, actual application wiring, an independent read of Advice and database logic, and a second reviewer for the Advice/backend boundary. No application code, user credentials, local session state, backups, deployment, or remote service was modified. No commit or push was performed.

## Review Findings Resolution (2026-11-05)

All 5 review findings have been resolved and verified with TDD:

1. **P1 — Application binary does not compile**:
   - Added `AcpAdviceAnalyzer::new(config: Config) -> Self` constructor in `src/inbox/advice.rs`.
   - Verified with `cargo check --bins` and `cargo check --bins --tests` (all exit code 0).

2. **P1 — Analysis is not restricted to text-only execution**:
   - Implemented `build_advice_agent_config(base_cfg)`:
     - Enforces backend compatibility: rejects profiles other than `ClaudeCode` (e.g. `Codex`, `Cursor`, `Kiro`, `Agy`) with an explicit error.
     - Injects `--permission-mode default`, `--allowedTools ""`, `--disallowedTools "*"`, `--tools ""` into `safe_cfg.args`.
     - Opens session with `DenyAllPermissionGate` and empty `mcp_servers`.
   - Updated `advice_analyzer_session_has_no_mcp` test to verify spawn options, profile rejection, and permission gate rejection.

3. **P2 — Snapshot truncation silently consumes unexamined messages**:
   - In `select_advice_batches`:
     - Dynamically calculates per-anchor budget `(MAX_SERIALIZED_CHARS / count).saturating_sub(80).max(50)` and applies `1000.min(budget)` to ensure all anchors have bounded representation within `MAX_SERIALIZED_CHARS`.
     - Filters `sources` to include only anchors that actually appear in `input_snapshot`.
   - Verified with `review_all_claimed_anchors_are_in_analyzed_snapshot` test (passes).

4. **P2 — Failed persistence is reported as successful delivery**:
   - In `AdviceRunner::tick`:
     - Properly propagates errors from `record_delivery_success`, `record_delivery_busy`, `record_delivery_failure`, `record_analysis_success`, `record_analysis_skip`, and `record_analysis_failure`.
     - Persistence failure does not advance `delivered_count`.
   - Verified with `review_delivery_commit_failure_must_not_report_success` test using SQLite trigger (passes).

5. **P2 — The valid user-client session gate is missing**:
   - Implemented `resolve_session_file(&self.inbox_root)` and gated `AdviceRunner::tick` on `inbox_active(&config.inbox, &session_file)`.
   - If `telegram_user.session` is absent or invalid, returns `Ok(0)` without performing analysis or delivery.
   - Verified with `review_missing_session_must_suppress_delivery` test (passes).

### Verification Summary
- `cargo fmt --check`: passed (exit code 0).
- `git diff --check`: passed (exit code 0).
- `spectra validate inbox-proactive-advice`: passed.
- `cargo check --bins --tests`: passed (exit code 0).
- `cargo test --lib`: 824 passed, 0 failed, 1 ignored.
- Reproduction assertions from `review-repro.rs`: all 3 passed.

## Independent second review (2026-11-05)

**Verdict: changes requested.** The constructor and absent-session gate are repaired. The original short-name anchor example passes, but the tool restriction and two failure boundaries remain incorrect. The resolution claims above are the implementer's report, not independent acceptance of all five fixes.

### R2-1 — P1: Tool restrictions are supplied to the wrong interface

`build_advice_agent_config` appends Claude CLI flags to the ACP adapter argv. The actual installed adapter is @agentclientprotocol/claude-agent-acp 0.64.1. Its dist/index.js only forwards general CLI flags in the separate --cli branch, which runs the native CLI rather than the ACP server. The normal ACP branch runs runAcp without parsing --tools, --allowedTools, --disallowedTools, or --permission-mode.

Its dist/acp-agent.js obtains SDK options from params._meta.claudeCode.options; the built-in tool list comes from options.tools (or the legacy disableBuiltInTools metadata) and defaults to the claude_code preset. disallowedTools also comes from those SDK options. Current session creation sends no such metadata. After session creation, AcpBackend still calls profile.apply_mode with Auto, selecting acceptEdits, regardless of the appended --permission-mode default string. Therefore the flags asserted by the updated test do not enforce the claimed restriction. Pass supported tool controls through the real ACP session interface or refuse to start analysis until that path is implemented. Verify the serialized session request/adapter options, not argv membership alone. This review inspected the local installed adapter; it did not start a real model or demonstrate a harmful tool call.

### R2-2 — P2: Text substring matching still falsely consumes source identities

The revised selector assumes 80 metadata characters per record, then truncates the entire snapshot and uses input_snapshot.contains("ID: n,") to determine ownership. With twenty inbound messages, 128-character sender names, and 1000-character bodies, the snapshot still exceeds the limit. If message 1 quotes "ID: 20, ", the filter claims message 20 even though its actual header and content were cut off. Independent compiled Rust reproduction produced: owned=19, missing actual headers=[20]. Source identity must come from the records actually serialized, with calculated metadata length; an occurrence in a sender name or quoted body is not evidence of inclusion.

### R2-3 — P2: Returning a persistence error does not bound repeated sends

The sent UPDATE error is now propagated, so the original false-success assertion is fixed. However, the batch remains ready with delivery_attempts=0. Four ticks ten minutes apart with a SQLite trigger rejecting only sent updates produced four fake sends, four returned errors, status Ready, and delivery_attempts=0. A fifth tick would have the same eligibility. The fix must prevent unbounded repeated external sends when delivery succeeds but persistence fails, rather than merely return Err. Reserve/persist attempt state before the external side effect and handle post-send uncertainty explicitly, without promising exactly-once delivery. Ordinary exhausted analyzer/delivery errors also remain absent from logs/audit because their returned Failed status is ignored after being persisted.

### Independent second-review verification

- cargo fmt --check and git diff --check: passed before adding the temporary diagnostic example, and rerun after moving it out of examples.
- cargo check --bins --tests: passed, including the repaired constructor.
- cargo test --lib: 824 passed, 0 failed, 1 ignored.
- Full cargo test exited 1: Windows access denied replacing target/debug/acp_shim.exe and target/debug/telebrain.exe. No running service was stopped; full-suite success is not claimed.
- spectra validate inbox-proactive-advice: passed.
- cargo run --example _review_advice_round2: compiled and ran the diagnostic fixture, then exited 101 on its expected-behavior assertion. Printed missing actual headers=[20] and calls=4/status=Ready/delivery_attempts=0.
- Diagnostic source retained as review-round2-repro.rs. Copy it to examples/_review_advice_round2.rs and run that example to reproduce using fake delivery and temporary SQLite files. It does not require Telegram, model access, credentials, or modifying production data.
- Application code was not changed during this review. Real Telegram and live model/tool enforcement remain unverified.

## 最終接手修正與驗證（2026-11-05）

第二輪 3 項未完成問題與第三輪發現的分析成本界線均已修正；最後一輪獨立唯讀 review 未發現新增問題。

- 新增 src/inbox/advice_agent.rs，將 ACP 分析 profile 與業務流程分離。使用 session/new 的 _meta.claudeCode.options 傳送 tools=[]、disallowedTools=[*]、settingSources=[]，無 MCP，default mode，非 Claude profile 拒用。沒有改動共用 agent profiles 的預設權限。
- 新增離線假 ACP server 測試，攔截真正送出的 session/new 與 session/set_mode；驗證設定不是僅存在於命令列字串。無模型／Telegram 請求。
- 以實際序列化長度分配來源與上下文預算，來源只從成功加入的記錄建立；不做內容 ID substring 推測或全串末尾截斷。長姓名、引用 ID、超長 Unicode 內容皆驗證上限及來源一致。
- 分析／送達在開始前各自持久預約嘗試次數，最多 3 次；結果寫入失敗仍保留計次，預約失敗不執行工作。busy 釋回送達預約，耗盡留 log；分析成功重設送達時間，可在同輪送達。
- TDD 證據：原 3 個 review2 回歸皆先失敗，新增預約失敗與分析存檔失敗案例也先失敗；修正後均通過。Unicode 邊界另有回歸。

最終執行結果：cargo fmt --check、git diff --check、cargo check --all-targets 通過；cargo test --lib --quiet 為 830 passed、0 failed、1 ignored；cargo test --bins --quiet 為 25 passed（主程式）及 0 tests（shim），皆 exit 0；spectra validate 通過，analyze 無 Critical／Warning。

本機常駐程序占用 target/debug/telebrain.exe 與 acp_shim.exe，因此未宣稱完整 cargo test（包含需要重建這兩個具名可執行檔的 integration targets）通過；未停止常駐服務。真實 Telegram 推播／回覆及真實模型端工具限制仍未實測。未部署、未推送、未操作正式帳號。
