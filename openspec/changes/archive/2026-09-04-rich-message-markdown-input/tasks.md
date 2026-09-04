## 1. 測試鎖定偵測與 body 形狀

- [x] 1.1 新增失敗中的單元測試，鎖定「偵測規則：trim 後 prefix `[` 決定路徑」：非 `[` 開頭的 Rich Markdown 字串序列化出 `rich_message.markdown` 且無 `blocks`；驗證：`cargo test` 對應測試先紅燈
- [x] 1.2 新增失敗中的單元測試，鎖定「硬失敗邊界」與 requirement「Rich message supports non-media structure and text blocks」：以 `[` 開頭的非法 JSON／非法 block 回傳錯誤且不產生 markdown body；驗證：`cargo test` 對應測試先紅燈
- [x] 1.3 保留／補強既有 blocks 路徑測試（合法 table／details 仍走 `blocks`），確認與 markdown 路徑並存；驗證：既有 `rich_message` 相關測試仍編譯可跑（實作前可紅於新 API）

## 2. 實作 send 路徑

- [x] 2.1 依「API 形狀：擴充 `send_rich_message` 內容參數」讓 `send_rich_message`（或同等入口）可送 `blocks` 或 `markdown`，且 `ChatAdapter.send` 在 `RichMessage` 時套用偵測規則；驗證：1.1／1.2 測試轉綠，`cargo test rich_message` 通過
- [x] 2.2 更新 `MessageFormat::RichMessage` 文件註解，使其符合 requirement「ChatAdapter delivers replies using the requested format」（Rich Markdown ≠ MarkdownV2）；驗證：註解與 `cargo test` 中 richMessage markdown scenario 一致

## 3. Agent 文件

- [x] 3.1 依「Agent 文件只引導 Rich Markdown」與 requirement「Agent-facing docs guide Rich Markdown for richMessage」更新 brain briefing、`send_message` 工具說明、scheduler prompt：只推 Rich Markdown／`<details>`、區分 `format=markdown`，不教 JSON blocks；驗證：briefing／相關單元測試斷言含 Rich Markdown 與 details，且不含 cells／`"type":"table"` 等 schema

## 4. 回歸

- [x] 4.1 跑完整測試確認送出失敗 Plain 降級維持現況（排程有、brain 無）且無回歸；驗證：`cargo test` 全綠，排程「格式被拒時降級 plain」類測試仍過
