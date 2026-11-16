## Code Comments

Comments state what the code is and the constraints it must satisfy — never why your change is good.

- **Write**: what this is, non-obvious constraints, invariants, sentinel meanings, and pointers to the ADR / issue that holds the reasoning.
- **Don't write**: justification of the current design, comparisons to the previous implementation ("舊版會⋯"), narration of what a change fixed, or restating a design goal the code already expresses ("「標籤短期凍結」的語意由此提供").
- Rationale, rejected alternatives and before/after behavior belong in the ADR or commit message, not in the source.
- Same rule in tests: say what the case verifies, not how the old implementation used to fail.

### Config / example YAML

`config.example.yaml`（與同類設定範本）的註解只寫「這個欄位／區塊是什麼」。每段通常一行就夠。

- **Write**: 欄位用途（例：`# 允許互動的 chat：key 為 chat_id…`）。
- **Don't write**: 預設值與例外矩陣、安全說教、操作教學（怎麼查 user id）、協定 quirk 清單、runtime 行為細節——那些放 README / openspec，不要堆在範本註解裡。

### Frontend Architecture

控制台前端檔案結構、載入順序與建置規則見 `docs/design/frontend.md`。

<!-- SPECTRA:START v1.3.0 -->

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
- Requirements change mid-work? Plan mode → `ingest` → resume `apply`

## Parked Changes

Changes can be parked（暫存）— temporarily moved out of `openspec/changes/`. Parked changes won't appear in `spectra list` but can be found with `spectra list --parked`. To restore: `spectra unpark <name>`. The `/spectra-apply` and `/spectra-ingest` skills disclose parking and restore when the named operation is already explicitly requested; respect a known refusal, otherwise ask for missing authorization.

<!-- SPECTRA:END -->
