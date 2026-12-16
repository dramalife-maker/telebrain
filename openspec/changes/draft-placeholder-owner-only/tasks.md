## 1. 提示規則

- [ ] 1.1 落實「Explicit Advice language and evidence boundaries」：`draftPlaceholderRule` 補上「擁有者該提供的才寫空格；問對方的只寫問句」，三個提示共用。驗證：`Test_DraftPrompts_AskForPlaceholders` 加上新規則的斷言。
- [ ] 1.2 落實「Discussion note explains how to propose a draft」：`DiscussionNote` 的空格說明補同一條規則。驗證：同一測試的 discussion 案例。

## 2. 文件與驗證

- [ ] 2.1 [after: 1.2] `CHANGELOG.md` `[Unreleased]` 一句白話；`docs/subsystems/inbox-advice.md` 有寫到草稿空格規則的地方同步。
- [ ] 2.2 [after: 2.1] `make test`、`make linter` 全綠。
- [ ] 2.3 [after: 2.2] 擁有者實際使用：問對方的草稿不再多出空格。
