## Context

`SessionMode` 今日是 `Ask`／`Plan`：brain 日常與 rebuild 多半開 `Ask`，`extract_task` 開 `Plan`，scheduler／followup／inbox classifier 也開 `Ask`。移除全域 bypass 開關後，各 `AgentProfile::spawn_args` 一律附加該 CLI 的 skip-permission 旗標，呼叫點無法再區分「常駐互動」與「無人值守」。本 change 把枚舉收成 `Auto`／`Bypass`，並用固定呼叫點預設接回可區分的授權語意；delta specs 已寫在 `specs/acp-session-mode` 與 `specs/acp-agent-profiles`。

## Goals / Non-Goals

**Goals:**

- `SessionMode` 僅 `Auto`｜`Bypass`；編譯期消除 `Ask`／`Plan`
- 呼叫點固定：brain daily open／rebuild（及同檔案內其他 brain 擁有的短命 session，含今日的 `Plan` 路徑）→ `Auto`；scheduler agent、followup due agent、inbox classifier → `Bypass`
- Profile 擁有 Auto／Bypass 的 ACP mode id 與 spawn argv；`AcpBackend` 把 `opts.mode` 傳入 `spawn_args` 與既有 `apply_mode`
- 單元測試覆蓋枚舉、呼叫點預設、各 profile Bypass／Auto spawn（含無獨立 Auto 時等同 Bypass、旗標不重複）

**Non-Goals:**

- 不新增 settings UI、config 欄位、或 chat 指令覆寫 `SessionMode`
- 不恢復 `/bypass` 或 `permissions.bypass_default`
- 不改 telebrain `PermissionGate`／`permissions::decide` 的 Allow／Deny 護欄
- 不新增 Antigravity profile；不改 auth／resume／list_models 既有契約（僅 mode 對應與 spawn 依 mode 分支）
- 不實作互動式 Telegram 逐工具確認 UI（Auto 語意由 agent CLI／ACP mode 承擔）

## Decisions

### SessionMode 僅 Auto 與 Bypass

`src/agents/base.rs` 的 `SessionMode` 改為兩個變體：`Auto`（例行工具與編輯可 auto-allow，高風險仍可觸發權限提示）、`Bypass`（略過權限提示，對齊各 profile 完整 skip-permission CLI）。所有 match 臂與測試斷言同步改寫。

Alternatives：保留 `Ask`／`Plan` 並另加旗標（已拒，雙軸語意重疊）；保留 `Plan` 作唯讀抽取（已拒，本 change 明確只要兩變體，抽取改走 `Auto`）。

### 呼叫點固定預設，無執行期覆寫

| 呼叫點 | SessionMode |
| ------ | ----------- |
| Brain daily open／rebuild 與其他 brain 擁有的 `open_session`（含 `extract_task`） | `Auto` |
| Scheduler agent run | `Bypass` |
| Followup due agent | `Bypass` |
| Inbox classifier | `Bypass` |

不新增 config／指令／UI。測試改斷言上述預設（scheduler／followup 等既有 mock open 斷言從 `Ask` 改 `Bypass`；brain 相關改 `Auto`）。

### spawn_args 改依 SessionMode；各 profile Auto 政策

`AgentProfile::spawn_args` 增加 `mode: SessionMode`；`AcpBackend` 開 session 時傳入 `opts.mode`。

Bypass 旗標（與既有一律-skip 相同，且不重複附加）：

| Profile | Bypass argv |
| ------- | ----------- |
| Claude Code | `--permission-mode` + `bypassPermissions` |
| Cursor | `--force`（插在 base 前，既有順序） |
| Codex | `--yolo` |
| Kiro | `--trust-all-tools` |

Auto 政策：

| Profile | Auto 行為 |
| ------- | --------- |
| Claude Code | 有獨立 Auto：`--permission-mode` + `acceptEdits`（base 已有 `--permission-mode` 則不重複） |
| Cursor | 有獨立 Auto：不附加 `--force` |
| Codex | 無獨立 Auto：與 Bypass 相同（`--yolo`） |
| Kiro | 無獨立 Auto：與 Bypass 相同（`--trust-all-tools`） |

### ACP mode_id 對應 Auto／Bypass

| Profile | Auto mode id | Bypass mode id |
| ------- | ------------ | -------------- |
| Claude Code | `acceptEdits` | `bypassPermissions` |
| Cursor | `agent` | `agent`（無獨立 Bypass mode id；跳過授權靠 `--force`） |
| Codex | `default`（`collaboration_mode`） | `default` |
| Kiro | `kiro_default` | `kiro_default` |

移除對 `plan`／`kiro_planner` 的對應。Codex 仍經 `apply_mode` → `session/set_config_option`；其餘預設 `session/set_mode`。

Alternatives：Claude Auto 沿用舊 Ask 的 `default` mode id（已拒，與 `acceptEdits` spawn／「例行 auto-allow」語意不一致）。

## Implementation Contract

**Behavior**

1. 編譯後不存在 `SessionMode::Ask`／`SessionMode::Plan`。
2. Brain daily／rebuild／`extract_task` 等 brain `open_session` 的 `mode` 為 `Auto`。
3. Scheduler、followup due、inbox classifier 的 `mode` 為 `Bypass`。
4. Bypass spawn：Claude／Cursor／Codex／Kiro 分別帶上表列 skip 旗標且不重複。
5. Auto spawn：Claude 帶 `acceptEdits`；Cursor 不帶 `--force`；Codex／Kiro 與 Bypass 相同。
6. `apply_mode`／`mode_id` 使用上表 mode id；未知 profile 名稱仍在建構／載入時 fail-fast（既有契約不變）。

**Interface / data shape**

- `SessionMode { Auto, Bypass }`
- `OpenSessionOptions.mode: SessionMode`（欄位保留，合法值變更）
- `AgentProfile::spawn_args(&self, base, model, effort, mode) -> Vec<String>`（或同等把 `SessionMode` 納入參數的簽章）
- 各 profile `mode_id(SessionMode) -> SessionModeId` 僅匹配 Auto／Bypass

**Failure modes**

- 未知 profile 名稱：既有 fail-fast 錯誤（點名未知與已知 profile）不變
- base args 已含 skip 旗標：不重複附加；不因此錯誤
- 本 change 不引入新的使用者可見錯誤字串

**Acceptance criteria**

- `cargo test` 通過；涵蓋 `SessionMode` 兩變體、四呼叫點預設、各 profile Bypass／Auto spawn 與不重複旗標、Claude／Cursor／Codex／Kiro 的 mode_id 對照
- 全庫無殘留 `SessionMode::Ask`／`SessionMode::Plan` 編譯引用

**Scope boundaries**

- 範圍內：上列型別、profile、AcpBackend 傳 mode、brain／scheduler／followup／classifier 呼叫點與對應測試
- 範圍外：PermissionGate／decide、bypass 指令／設定、Antigravity、settings UI、執行期覆寫 SessionMode

## Risks / Trade-offs

- [風險] Brain 改 `Auto` 後 Claude／Cursor 不再一律完整 skip，高風險動作可能再出現 agent 端提示 → 緩解：此為預期語意；無人值守路徑固定 `Bypass`
- [風險] Cursor／Codex／Kiro 的 Auto 與 Bypass 在 ACP mode id 上相同，差異只在 spawn → 緩解：契約寫明；測試分別斷言 spawn 差異（Cursor）或相同（Codex／Kiro）
- [風險] Claude `acceptEdits`／`bypassPermissions` 與特定 CLI 版本綁定 → 緩解：集中在 Claude profile；版本不支援時失敗會在開 session 路徑浮現，不靜默降級成錯誤 mode

## Migration Plan

- 純程式變更，無 DB／設定遷移
- 部署後新開的 session 立即使用新 mode；已在跑的 process 需重啟
- 回滾：回復本 change 的 commit；無資料回填
