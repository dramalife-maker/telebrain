## Why

擁有者 2026-12-28 請協調者叫工作室查東西再回報，PM 查完直接在工作室對話回答，Telegram 卻沒有任何訊息，他是自己打開桌面版才看到。

原因是「轉交通知」的安靜規則：PM 有說話時，協調者只有在 PM 要問擁有者事情時才開口，其他一律回 `NOTHING_TO_TELL`。這條規則是為了不把「開了，排第一個」這類確認送給擁有者，但 PM 沒開任務、直接回答時，那段話就是唯一的結果，之後不會再有回報，也一起被安靜掉了。用假 agent 從 Telegram 訊息到 PM 回答整段跑一次可以重現。

另外，PM 如果在處理轉交之後的回合才回答，那段話完全不會送回協調者。

## What Changes

- 用 PM 做了什麼來分「答案」與「確認」，不靠協調者猜：只說話、沒開任務也沒轉話的轉交一定告訴擁有者，協調者沒轉述時送固定一行；開了任務或轉了話又說話的，照舊只在有事時才說，但「擁有者問的事 PM 已經回答」也算有事；只開任務或轉話的照舊不說。
- `studio_say` 多一個可省略的 `handover_id`：PM 在之後的回合才回答轉交的事時帶上，那段話立刻送回協調者並告訴擁有者。編號不是這個工作室的轉交就拒絕，什麼都不存。
- 轉交的提示詞要 PM 當回合回答或開任務；沒帶編號時 `studio_say` 的回覆會說主場收不到。
- PM 的話照舊只在不可信區塊裡給協調者。

## Non-Goals

- 改變工作室通知送到哪個主題：照舊送「工作室回報」。
- 把 PM 之後每個回合說的話都送給擁有者：任務的問題與回報已經各有通知。
- 資料庫 migration：不需要，`detail_json` 多一個可省略的 `later`。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `studios`：PM 直接回答的轉交一定告訴擁有者；PM 可以在之後的回合回答一次轉交。

## Impact

- Affected specs: studios
- Affected code: `domain/studio/handover.go`, `domain/studio/prompts.go`, `domain/studio/repository.go`, `database/repository/studio_task.go`, `services/studio/pm.go`, `services/mcp/studio.go`, `services/brain/studio.go`, `docs/subsystems/studios.md`
