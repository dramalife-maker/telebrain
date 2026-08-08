# telebrain（Rust 版）

telebrain 的 Rust 重寫，跟根目錄的 Python 版是同一支產品的兩份實作：
`config.yaml` 格式、Telegram 指令語法、DB schema、權限模型全部相同，
1:1 對照 Python 版行為（唯一刻意重設計的部分是 agent profile 的內部實作，
用 trait 多型取代原本的 if/switch 分支，對外行為不變）。

差別只在**怎麼裝、怎麼跑**：Python 版要裝 Python/uv/venv，Rust 版編出一支
單一執行檔，丟到機器上就能跑，不用另外裝任何 runtime。

現況：M0–M7 已完成——設定載入、Telegram、ACP agent backend、DB、Brain／
指令集／權限、Scheduler、MCP server + 工具集全部跑得起來，164 個單元測試。
**整套還沒有在真實環境從頭跑到尾過**，跟根目錄 README「現況」一節講的
Python 版是同一個提醒：第一次啟動大概還會撞到東西。

## 需要準備什麼

| | |
|---|---|
| Rust | 2024 edition 可用的 stable toolchain（`rustup show` 確認） |
| Node.js | 用來裝 agent CLI（跟 Python 版一樣） |
| Claude Code | 已登入，訂閱還有額度 |
| Telegram | 一個 bot、一個開了 Topics 的 supergroup |

```bash
npm i -g @agentclientprotocol/claude-agent-acp
```

## 編譯

```bash
cd rust
cargo build --release
```

編出 `target/release/telebrain`（Windows 是 `telebrain.exe`）——單一執行檔，
不依賴系統裝的 Python/uv，也不需要另外裝 SQLite（`libsqlite3-sys` 用 vendored
source 靜態編進去了）。release profile 開了 LTO + 單 codegen unit + strip，
在這台機器上編出來大約 20MB。

開發期間用 `cargo build`（debug，編譯快很多）；`cargo test` 跑全部 164 個
單元測試。

## 開發期間快速啟動

不要每次都 `cargo build --release`——LTO + 單 codegen unit 編得慢，是給正式
發布用的。開發時直接用 debug build：

```bash
cargo run -- config.yaml
```

`--` 是必要的：沒加的話 `config.yaml` 會被 `cargo` 自己吃掉當參數，不會傳給
telebrain。`cargo run` 只重編改過的檔案，比 release 快很多。

要看細節日誌就加 `RUST_LOG`（`tracing-subscriber` 的 `EnvFilter` 語法）：

```bash
RUST_LOG=debug cargo run -- config.yaml
```

只想看 telebrain 自己的 log、把第三方 crate 的雜訊關掉：

```bash
RUST_LOG=telebrain=debug cargo run -- config.yaml
```

只想快速確認型別／編譯沒改壞、不用真的啟動連 Telegram，`cargo check` 比
`cargo build` 更快（不產生執行檔，只做型別檢查）：

```bash
cargo check
```

## Telegram 設定與 config.yaml

Telegram bot／群組 Topics／`group_id` 的取得方式，以及 `config.yaml` 完整欄位
說明，請看根目錄的 [`README.md`](../README.md#telegram-這邊要做的事) 跟
[`config.example.yaml`](../config.example.yaml)——兩邊共用同一份格式，
Rust 版原封不動地讀同一支 `config.yaml`，不需要另外準備一份。

```bash
cp ../config.example.yaml config.yaml
# 填 token / allowed / group_id / admin_id / mcp.token 等欄位
```

## 啟動

```bash
./target/release/telebrain config.yaml
```

MCP server 是同一個執行檔裡的背景 task（不是 Python 版那種獨立子行程），
啟動時會自己等它開始接受連線，不用另外開一個行程。

用 `RUST_LOG` 環境變數調日誌等級（`tracing-subscriber` 的 `EnvFilter`
語法），例如：

```bash
RUST_LOG=debug ./target/release/telebrain config.yaml
```

`Ctrl+C` 收工。

## 專案註冊

跟 Python 版一樣，agent 只碰得到註冊過的專案，註冊本身只能人手做——
不過目前**只有 Telegram 對話裡的 `/project` 指令**：

```
/project list
/project add <名稱> <路徑> [--writable]
/project writable <名稱> on|off
/project system <名稱> <文字>
/project remove <名稱>
/project switch <名稱>|none
```

Python 版另外有一個獨立的 `python -m telebrain project add ...` 命令列子
指令（不用先啟動整個服務），Rust 版目前**還沒有對應的 CLI 子指令**——
只能連上跑起來的服務用 `/project` 完成同樣的操作。這是已知落差，之後有需要
再補。

## 已知落差（相對 Python 版）

- 沒有獨立的 `telebrain project ...` CLI 子指令（見上）。
- `notion_reporter` 對應的外部 Notion MCP 整合還沒實作；`brain` 的
  `notion_mcp` 欄位固定 `None`。
- `approvals.py`（`project_propose` 送出後的確認 UI／輪詢流程）還沒實作；
  `project_propose` 這個 MCP 工具本身能用、會把提議寫進 DB，但目前沒有
  對應的 Telegram 確認按鈕把它撈出來讓你按「允許」。
- 沒有跨平台編譯設定；目前只驗證過 Windows。

詳細的里程碑規劃與設計決策記錄在
[`docs/rust-rewrite-design.md`](../docs/rust-rewrite-design.md)。
