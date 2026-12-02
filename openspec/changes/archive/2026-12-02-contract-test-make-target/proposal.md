## Why

`make contract-test` 用 target-specific `export GOWORK := off`，make 會把它套到前置目標 `build`，於是 `build` 不用 go.work 而失敗，整個目標跑不起來；工人與 pm2 目前都手動跑契約測試（2026-12-02 五號回報）。

## What Changes

- `GOWORK=off` 只套在跑契約測試的那一行，`build` 照常用 go.work。
- `TELEBRAIN_BIN` 照舊指向剛建好的執行檔。

## Impact

- 影響規格：`contract-tests`。
- 影響檔案：`Makefile`，必要時 `contract-tests/README.md`。
