# switch-project Specification

## Purpose

TBD - created by archiving change 'switch-project'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/brain.rs`（`switch_project`，保留 agent 綁定、
`none` 清除專案、重建 session 後依序送兩層 system prompt）、`src/commands.rs`
（`take_project_switch`／`/project switch` 用法說明）。

## Requirements

