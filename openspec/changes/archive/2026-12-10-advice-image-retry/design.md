## Context

五號已實作（未 commit，交 pm2）：建議步驟在 user client 未連上時不跑；圖片暫時性下載失敗（帳號未連線等）延後該批到下一輪，沿用既有重試上限，第 3 次仍失敗才不帶圖分析；永久性失敗維持現行。

## Decisions

- 規格改寫「Account offline」情境並新增「Offline on the last attempt」情境，其餘條文原樣保留。

## Implementation Contract

- 行為以五號實作為準；驗收以既有 services/inbox 測試覆蓋下列情境。