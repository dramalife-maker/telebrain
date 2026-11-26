## Why

擁有者回報：設定頁「模型」區，除了 claude-code 之外，每個 profile 都要按一下「刷新目錄」才會顯示模型。規格 `settings-web-ui` 的「Model catalog view in Models section」要求非 claude-code 的 profile 在按刷新前不發任何請求，原意是避免每次切分頁都去跑 CLI。但 Go 版 `GET /api/models` 不論有沒有帶 `refresh` 都只讀 `agent_models` 的快取（`application/modelcatalog/modelcatalog.go`），CLI 讀取根本沒有實作。所以這層限制只讓快取藏起來，沒有省掉任何成本。

## What Changes

- 每個 profile 分頁在第一次顯示時，自動讀取快取清單（`GET /api/models?profile=<name>`，不帶 `refresh`），與 claude-code 相同。
- 「刷新目錄」照舊帶 `refresh=1`。
- 快取為空時顯示「目前沒有模型」；後端回的 notice 照舊顯示。
- 不實作 CLI 讀取（另案）。

## Impact

- 影響規格：`settings-web-ui`。
- 影響程式：`views/js/settings/models.js`、`views/js/settings/chat.js`（或切換分頁的地方）、`scripts/test-views.cjs` 相關情境。後端不改。
