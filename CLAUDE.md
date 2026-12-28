## Code Comments

Comments state what the code is and the constraints it must satisfy — never why your change is good.

- **Write**: what this is, non-obvious constraints, invariants, sentinel meanings, and pointers to the ADR / issue that holds the reasoning.
- **Don't write**: justification of the current design, comparisons to the previous implementation ("舊版會⋯"), narration of what a change fixed, or restating a design goal the code already expresses ("「標籤短期凍結」的語意由此提供").
- Rationale, rejected alternatives and before/after behavior belong in the ADR or commit message, not in the source.
- Same rule in tests: say what the case verifies, not how the old implementation used to fail.

## Project

telebrain 是 Go 實作（Rust 版已移除）。專案慣例寫在 `AGENTS.md`；各子系統的現況在 `docs/subsystems/`，索引在 `AGENTS.md`。

- 執行：`go run . telebrain.db`；系統匣模式 `make build-desktop` 後點兩下 `telebrain-desktop.exe`（資料庫預設在 exe 旁）或 `telebrain-desktop.exe telebrain.db`。
- 建置與檢查：`make build`、`make test`、`make linter`、`make wire`；推上去前要跑 `make linter-new`。`make test-race` 需要 cgo，這台 Windows 跑不起來，以 CI 的 race job 為準：它只在推上 main 後跑，分成幾組同時跑，發版前要確認 main 最近一次的每一組 race 都成功。建置用 go.work；只有跑 `contract-tests/` 時才設 `GOWORK=off`。
- `telebrain.db` 是真實資料，不可讀取內容；測試一律使用暫存資料庫。
- 修 bug 或開規格處理既有問題前，先查 `.claude/docs/problems/index.md`；有對應紀錄就先讀完再動手。

### Design Docs

- 系統架構：`docs/design/architecture.md`
- Go 資料夾結構與分層規則：`docs/design/go-structure.md`
- 控制台前端檔案結構、載入順序與建置規則：`docs/design/frontend.md`。寫或改控制台、Mini App 前端前，先看它開頭的「可直接用的共用元件」總表：有現成的就用，不要另寫一份；加了共用函式要同步更新那張表。
- 收件匣資料庫設計：`docs/design/go-inbox-db.md`

<!-- SPECTRA:START v1.5.0 -->

# Spectra Instructions

This project uses Spectra for Spec-Driven Development(SDD). Specs live in `openspec/specs/`, change proposals in `openspec/changes/`.

## Skills

Each `/spectra-*` skill carries its own trigger description; these are the groups:

- Shape and plan → `/spectra-discuss`, `/spectra-propose`
- Continue tasks for an identified change → `/spectra-apply`
- Update requirements or plans for an identified change → `/spectra-ingest`
- Quality gate → `/spectra-verify`, `/spectra-review`, `/spectra-analyze`, `/spectra-audit`, `/spectra-drift`, `/spectra-debug`
- Finish → `/spectra-archive`, `/spectra-commit`

Explicit skill invocation takes precedence. Apply existing authorization within its unchanged scope.

## Workflow

discuss? → propose → apply ⇄ ingest → verify / review → archive

- `discuss` is optional — skip if requirements are clear
- Requirements change mid-work? `ingest` → resume `apply`. When the user drafted the change in plan mode, that plan is the `ingest` source.

## Parked Changes

Changes can be parked（暫存）— temporarily moved out of `openspec/changes/`. Parked changes won't appear in `spectra list` but can be found with `spectra list --parked`. To restore: `spectra unpark <name>`. The `/spectra-apply` and `/spectra-ingest` skills disclose parking and restore when the named operation is already explicitly requested; respect a known refusal, otherwise ask for missing authorization.

<!-- SPECTRA:END -->
