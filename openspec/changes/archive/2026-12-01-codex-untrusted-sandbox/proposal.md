## Why

Codex 目前每個回合都以 `--dangerously-bypass-approvals-and-sandbox` 執行，不送權限請求，所以收件匣的不可信回合不能用 Codex。

原方案是「改用 Codex 唯讀沙盒」，2026-11-30 五號實測（codex-cli 0.166.0、Windows）推翻了它的安全前提：
- `exec resume` 不接受 `--sandbox`。
- `unelevated` 沙盒不擋本機網路，也能執行指令。
- shell 讀得到 MCP token，也讀得到 `telebrain.db`。
- 使用者 `config.toml` 裡的其他 MCP server 會一起掛進來。
- 討論回合跑在大腦的對話裡，不可信內容會留給之後完全放行的回合。

擁有者 2026-11-30 改選 A'：只讓 Codex 做「分類器」和「主動建議分析／重新評估」，而且這些回合完全拿掉 shell 與其他內建工具。「建議討論」仍不支援 Codex，等「每則建議獨立 session」另案完成後再談。

2026-12-01 五號補驗證（1.1）發現：只靠旗標拿不掉工具。用真實模型名時 `--disable` 之後仍有 exec，exec 裡能叫 apply_patch；唯讀沙盒擋掉所有新增與修改，但 apply_patch 會先讀檔比對，所以模型能探測任一路徑的檔案是否存在、某一行是否為猜測的內容（不直接回吐內容）。另外 `CODEX_HOME/AGENTS.md` 與使用者的技能清單（名稱與路徑）仍會送進模型。唯一能砍掉工具的方法是用 codex 內部格式換掉模型目錄並鎖版本。

擁有者 2026-12-01 決定接受這個殘留風險、只用旗標（不換模型目錄、不鎖版本）：有些使用者只有 Codex 沒有 claude-code，收件匣聊天室也是使用者自己加入偵測的。之後再考慮 telebrain 自行做 sandbox。

## What Changes

- Codex 的分類器、主動建議分析、重新評估、群組重新評估回合：
  - 每次都開新的 thread，不 resume，也不被其他回合接續。
  - 參數：唯讀沙盒與 `approval_policy="never"`，不帶 bypass。
  - 停用 shell 等內建工具：`--disable` shell_tool、unified_exec、multi_agent、apps、plugins、hooks、goals、image_generation、view_image；`-c web_search="disabled"`。
  - 使用 `--ignore-user-config`，不載入使用者的 `config.toml`，其他 MCP server 不會掛進來。
  - 不掛 telebrain MCP（這些回合不需要任何工具，與 claude-code 相同）。
- 建議討論回合遇到 Codex 照舊拒絕；kiro 照舊拒絕。
- 一般 Codex 回合不變。
- 限制說明改成：「可做收件匣分類與主動建議分析（注意聊天中的提示注入），不能用於建議討論與 AI 建議外部同步設定」。
- 取捨：殘留風險如上（探測檔案存在與行內容、AGENTS.md 與技能清單進入模型）；使用者 `config.toml` 裡的模型與服務商設定在這些回合不生效，改用 telebrain 指定的模型。

## Non-Goals

- 換掉 codex 模型目錄、鎖定 codex 版本。
- telebrain 自行實作 sandbox（之後另案）。

## Impact

- 影響規格：`go-inbox-advice`、`setup-wizard`（限制說明）。
- 影響程式：`services/agent/codex`、`domain/agent`（閘門宣告依回合種類判斷）、`services/inbox`、`services/mcp`（run token 工具清單）、`views/`、契約測試。
