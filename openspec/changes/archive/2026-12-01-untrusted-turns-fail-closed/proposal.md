## Why

`untrusted-turn-gate-hardening` 的「每個工具都要徵詢」（`AskBeforeEveryTool`）目前 fail-open：cursor、agy 這類 profile 做不到 ask-every-tool，只會記一行 warning，照樣跑不可信回合，而且 ACP 預設宣告 gated=true。所以大腦如果是 cursor 或 agy，討論回合裡「不徵詢就讀檔、執行」的缺口仍然存在（自動安全審查 MEDIUM）。擁有者 2026-11-30 決定 cursor、agy 先不驗證，所以應該把它們當成未驗證的 backend，不讓它們處理不可信內容。

## What Changes

- 不可信回合（分類器、主動建議分析與重新評估、建議討論）要求 backend 同時宣告 `EnforcesPermissionGate` 與「支援每個工具都徵詢」，兩個都成立才放行；其他一律以 `ErrUngatedAgent` 拒絕，比照 codex、kiro。
- 目前只有 claude-code 符合。cursor、agy 改成不支援收件匣的分類、分析與討論。
- `GET /settings/api/setup/agents` 的 inbox 支援旗標、精靈與 AI Provider 分頁的限制說明同步更新：cursor、agy 也標示收件匣功能受限。
- codex 的隔離分析回合由 `codex-untrusted-sandbox` 另行處理，本份不改。

## Impact

- 影響規格：`go-inbox-advice`、`setup-wizard`。
- 影響程式：`domain/agent`（閘門宣告）、`services/agent/acp`（profile 宣告是否支援 ask-every-tool）、`services/brain`、`services/inbox`、`views/` 限制說明、測試。
