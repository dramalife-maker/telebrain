## ADDED Requirements

### Requirement: Static frontend assets

The system SHALL expose `GET /static/{*path}` on the settings router, guarded by the same same-origin check as the settings API. An existing asset SHALL return HTTP 200 with a `Content-Type` matching its file extension. An unknown path SHALL return HTTP 404 and SHALL NOT expose any file outside `src/static/`. Every asset response and the `GET /` and `GET /settings` responses SHALL include `Cache-Control: no-cache`.

#### Scenario: Existing asset

- **WHEN** the browser requests `GET /static/css/tokens.css`
- **THEN** the status is 200
- **AND** `Content-Type` is `text/css`
- **AND** `Cache-Control` is `no-cache`

#### Scenario: Cross-origin request

- **WHEN** a request for `GET /static/js/app.js` carries an `Origin` that differs from `Host`
- **THEN** the status is 403

##### Example: unknown paths

| Path | Status |
| ---- | ------ |
| `/static/nope.js` | 404 |
| `/static/../Cargo.toml` | 404 |
| `/static/%2e%2e/Cargo.toml` | 404 |

### Requirement: Frontend script loading

`index.html` SHALL load every script as a classic script from an absolute `/static/js/` path, in dependency order, with scripts under `js/core/` first and `js/app.js` last. No script tag SHALL use `async`, `defer` or `type="module"`. Script files SHALL NOT contain `import` or `export` statements. Every file under `src/static/js/` SHALL be referenced by `index.html`.

#### Scenario: Page loads without script errors

- **WHEN** the page loads on any tool
- **THEN** no uncaught error is raised

#### Scenario: Load order

- **WHEN** `index.html` is parsed
- **THEN** the first script is under `/static/js/core/`
- **AND** the last script is `/static/js/app.js`

## MODIFIED Requirements

### Requirement: Built-in settings page

The system SHALL serve a single-page desktop UI from the built-in HTTP server, embedded in the binary without any frontend build step. When the full runtime is healthy, the UI and its APIs SHALL be mounted on the same axum instance as the MCP server. `GET /` and `GET /settings` SHALL return that page. The page SHALL consist of `index.html` plus stylesheets and scripts stored under `src/static/`; a debug build SHALL read them from disk and a release build SHALL embed them in the binary. Settings JSON APIs SHALL remain under `/settings/api/*`. All listeners for this UI SHALL bind to 127.0.0.1 only. Opening `/settings` SHALL show the Settings tool.

#### Scenario: Settings page available in normal mode

- **GIVEN** the application started normally with a valid config
- **WHEN** the user opens `/settings` on the configured MCP host and port in a browser
- **THEN** the settings tool loads and can call the settings API on the same origin

#### Scenario: App shell available at root

- **GIVEN** the application started normally with a valid config
- **WHEN** the user opens `/` on the configured MCP host and port
- **THEN** the same embedded page loads

#### Scenario: Settings listener never binds externally

- **WHEN** any settings listener starts (normal or setup mode)
- **THEN** it is bound to 127.0.0.1 regardless of the configured MCP host value
