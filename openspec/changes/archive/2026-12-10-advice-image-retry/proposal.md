## Why

2026-12-10 17:44 重啟時，建議步驟在收件匣帳號連上前就跑，A-267 的圖片因「帳號未連線」下載失敗，重新評估照樣不帶圖完成。五號已修：帳號未連上時建議步驟不跑；暫時性下載失敗先延後重試，用完重試次數才不帶圖分析。主規格「Account offline」情境仍寫「照樣分析」，需與實作一致。

## What Changes

- 修改「Photos of an advice batch are downloaded within bounds」：帳號未連線或暫時性下載失敗時延後該批到下一輪，第 3 次仍失敗才不帶圖分析並標示未載入；永久性失敗（過大、檔案不存在等）照舊不帶圖分析。
- 啟動後第一次建議步驟最多等 2 分鐘讓帳號連上，逾時照跑；之後斷線時沒圖的批次照常分析，帶圖批次遇暫時失敗延後。

## Non-Goals

- 回頭重跑已完成卡片（如 A-267）的圖片分析。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `inbox-advice-images`：修改「Photos of an advice batch are downloaded within bounds」。

## Impact

- Affected specs: inbox-advice-images
- Affected code: services/inbox（建議步驟啟動等待、圖片下載重試）——已由五號實作，交 pm2 驗收中