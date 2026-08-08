# dispatch-run-continuation Specification

## Purpose

TBD - created by archiving change 'dispatch-resume-run'. Update Purpose after archive.

## Rust 對應

這份 spec 沒有留下任何 Requirement 內容——Python 版「runs」（task 執行歷史）概念
後來被 `session-persistence` spec 取代，Rust 重寫從一開始就沒有 runs 表，schema
直接就是 sessions（見 `src/db/schema.sql`）。這份 spec 目前沒有對應的實作目標。

## Requirements

