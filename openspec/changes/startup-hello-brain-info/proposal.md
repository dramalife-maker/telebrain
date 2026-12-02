## Why

擁有者 2026-12-02 回報：大腦改成 Codex 之後，啟動時傳到 Telegram 的訊息還是寫 claude-code。`services/supervisor/supervisor.go` 的 `greet()` 送的是 `👋 Hi, I'm back。我目前使用：<config.Brain.Agent>`，有兩個問題：

- 只寫 agent 名稱，沒有 Provider。agent 的 Provider 換成 Codex 後，訊息看不出來。
- 讀的是設定，不是主對話實際在用的 agent。主對話的 session 記錄會釘住 agent，`GetBrainInfo`（`/api/brain`）的判斷是「session 優先，沒有才用設定」，`greet()` 沒有照這個邏輯。

`operator-salutation` 規格原本就要求訊息帶模型和稱呼，程式沒做。這次一起補上。擁有者已同意這個方向（經 pm2 轉達）。

## What Changes

- 啟動訊息改成跟 `GetBrainInfo` 同一套判斷，取得 agent 和模型，再加上該 agent 的 Provider 名稱。
- 訊息格式：`👋 <稱呼>，我回來了。大腦：<Provider>（agent：<agent>，模型：<model>）`
  - 沒有稱呼：開頭改成 `👋 我回來了。`
  - 沒有模型：省略「，模型：…」。
  - 找不到 Provider（agent 不在設定裡，或 Provider 已被刪除）：改成 `大腦：<agent>`，模型照上面的規則。
- Provider 名稱由啟動訊息自己用設定查出（agent 的 `provider_id` → Provider 名稱），`/api/brain` 的回應不變。

## Non-Goals

- 不改送出的目標（`chat.group_id` 與 home thread）。
- 不改 session 記錄的釘選規則。

## Impact

- 影響規格：`operator-salutation`（MODIFIED 一條）。
- 影響程式：
  - `application/brain/query/info.go`
  - `services/supervisor/supervisor.go`（`greet()` 改用 query）
  - wire
  - 單元測試與契約測試
