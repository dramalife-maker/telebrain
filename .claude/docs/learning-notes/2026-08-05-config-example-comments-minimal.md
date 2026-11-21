# config.example.yaml 註解保持極簡

## Context

使用者多次把 `config.example.yaml` 裡過長的註解要求收斂（含 `allowed` / `require_mention` 那段）。行為細節、預設值、例外條件被寫進範本註解，讀起來雜，也容易和 README / openspec 重複或過期。

## Rule

設定範本註解**只說明這個欄位／區塊是什麼**；一段通常一行。

- 放進範本：用途一句話。
- 不要放進範本：預設與例外矩陣、安全理由、操作教學、協定 quirk、runtime 誰理誰不理。

行為與約束寫在 README 或 `openspec/specs/`，不要堆在 YAML 註解。

## Example

Bad:
```yaml
# 每個允許互動的 chat_id 各自的白名單使用者與 mention 規則。
# require_mention 未填預設 false（不用 @ 也理）；指令（/開頭）與任務 topic 裡的
# 接續對話一律不受 require_mention 影響。私聊照樣要列在這裡才會被理。
allowed:
```

Good:
```yaml
# 允許互動的 chat：key 為 chat_id，含白名單 user_ids 與 require_mention。
allowed:
```
