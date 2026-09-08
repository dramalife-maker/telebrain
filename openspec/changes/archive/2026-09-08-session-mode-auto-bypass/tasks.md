## 1. SessionMode 型別

- [x] 1.1 依 Decision「SessionMode 僅 Auto 與 Bypass」與 Requirement「SessionMode is Auto or Bypass only」：先寫／改測試只接受 `Auto`｜`Bypass`，再把 `SessionMode` 改為兩變體並清掉 `Ask`／`Plan` 編譯引用。驗證：`cargo test` 相關測試通過；全庫 `rg "SessionMode::(Ask|Plan)"` 無匹配。

## 2. Profile mode 對應與 spawn

- [x] 2.1 依 Decision「ACP mode_id 對應 Auto／Bypass」與「spawn_args 改依 SessionMode；各 profile Auto 政策」、Requirement「Profile owns auth, resume, and mode mapping」與「Profile owns agent CLI skip-permission spawn args」：Claude Code — `mode_id(Auto)=acceptEdits`、`mode_id(Bypass)=bypassPermissions`；`spawn_args` 依 mode 附加 `acceptEdits`／`bypassPermissions`，不重複 `--permission-mode`。驗證：單元測試覆蓋 Auto／Bypass 的 mode_id 與 argv，以及 base 已含旗標不重複；auth／resume 行為不變。
- [x] 2.2 同上 Decisions／Requirements：Cursor — `mode_id` 對 Auto／Bypass 皆為 `agent`；Bypass spawn 附加 `--force`（base 前、不重複），Auto 不附加 `--force`。驗證：單元測試斷言 Auto／Bypass argv 與 mode_id；authenticate／load_session 契約不變。
- [x] 2.3 同上 Decisions／Requirements：Codex 與 Kiro — 無獨立 Auto：Auto／Bypass 共用 mode id（Codex `default` collaboration_mode；Kiro `kiro_default`）與 Bypass spawn 旗標（`--yolo`／`--trust-all-tools`，不重複）。驗證：單元測試斷言 Auto 與 Bypass 的 mode_id／argv 一致且旗標不重複；Kiro／Codex 不呼叫 authenticate、resume 走 load_session 的既有測試仍通過。

## 3. Backend 傳入 SessionMode

- [x] 3.1 依 Decision「spawn_args 改依 SessionMode；各 profile Auto 政策」與 Requirement「ACP backend applies a named agent profile」：`AgentProfile::spawn_args` 納入 `SessionMode`；`AcpBackend` 開 session 時把 `opts.mode` 傳入 spawn 與既有 `apply_mode`。驗證：既有／新增 acp 或 profile 測試在給定 mode 下產生對應 argv；未知 profile 仍 fail-fast。

## 4. 呼叫點固定預設

- [x] 4.1 依 Decision「呼叫點固定預設，無執行期覆寫」與 Requirement「Call sites open sessions with fixed SessionMode defaults」：brain daily open／rebuild 與其他 brain `open_session`（含 `extract_task`）使用 `SessionMode::Auto`。驗證：brain 相關單元測試斷言 `OpenSessionOptions.mode == Auto`。
- [x] 4.2 同上 Decision／Requirement：scheduler agent、followup due agent、inbox classifier 使用 `SessionMode::Bypass`。驗證：scheduler／followup／classifier 相關測試斷言 `mode == Bypass`；`cargo test` 全數通過。
