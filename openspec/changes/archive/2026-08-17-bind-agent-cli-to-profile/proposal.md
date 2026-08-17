## Why

桌面 Agent 設定同時要求填命令、參數與 Profile，一般使用者不知道 kiro 必須搭配 kiro-cli、cursor 必須搭配 `agent acp`。選錯就起不了 session。命令與參數本來就跟 CLI profile 綁死，不該當獨立欄位。

## What Changes

- 每個 agent profile 內建預設 command 與啟動 args；省略時用預設，YAML 若有寫則覆蓋
- 桌面 Agent 列拿掉「命令」「參數」；使用者只選 CLI profile（名稱、模型、Effort、啟用、擅長仍保留）
- 同一 profile 仍可建多個具名 agent
- 沒有對應 profile 的 CLI（例如 gemini）不能從桌面新增
- 文件與範本改成以 `profile` 為準，command／args 標成可省略

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `settings-web-ui`: Agent 目錄列不再編輯命令／參數；改選 CLI profile
- `acp-agent-profiles`: profile 擁有預設 command 與 base args
- `kiro-acp-worker`: 範例與設定改為以 `profile: kiro` 為準，command／args 可省略
- `cursor-acp-worker`: 範例與設定改為以 `profile: cursor` 為準，command／args 可省略

## Impact

- Affected specs: `settings-web-ui`, `acp-agent-profiles`, `kiro-acp-worker`, `cursor-acp-worker`
- Affected code:
  - New: （無）
  - Modified: `src/settings/page.html`, `src/settings/tests.rs`, `src/config.rs`, `src/agents/profile.rs`, `src/agents/profiles/claude_code.rs`, `src/agents/profiles/cursor.rs`, `src/agents/profiles/kiro.rs`, `src/agents/profiles/codex.rs`, `src/agents/profiles/mod.rs`, `src/main.rs`, `config.example.yaml`, `README.md`
  - Removed: （無）
