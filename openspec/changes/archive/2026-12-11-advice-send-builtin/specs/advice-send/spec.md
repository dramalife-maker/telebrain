## REMOVED Requirements

### Requirement: Advice sending is an opt-in experiment

**Reason**: 擁有者 2026-12-10 決定一鍵代發改為內建功能，不再提供開關。

**Migration**: 移除 `features.advice_send` 設定與 app_settings 殘留列；按鈕與送出 API 不再受開關限制。

## ADDED Requirements

### Requirement: Advice sending is always available

Advice sending SHALL be a built-in feature with no setting to turn it off. The console and Mini App SHALL show the send and ask buttons whenever their other conditions hold, and `POST /api/inbox/advice/{id}/send` SHALL NOT refuse a request because of a feature switch. The settings page SHALL NOT offer an advice-sending switch, and the settings API SHALL neither return nor store `features.advice_send`.

#### Scenario: Buttons shown without any switch

- **GIVEN** fresh settings
- **WHEN** the owner opens an Advice detail with a reply draft and questions
- **THEN** the `送出` and `代問` buttons are shown

#### Scenario: No switch in settings

- **WHEN** the owner opens the settings page
- **THEN** the experimental section has no advice-sending switch

#### Scenario: Stale setting row is removed

- **GIVEN** a database whose app_settings holds `features.advice_send`
- **WHEN** telebrain starts and applies migrations
- **THEN** that row no longer exists