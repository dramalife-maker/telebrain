## MODIFIED Requirements

### Requirement: Gateway checks path, host, token, rate and size

The gateway SHALL answer only the paths `/mcp` and `/mcp/`, both handled directly without a redirect; any other path SHALL get 404. A request whose `Host` (case-insensitive) is not in `mcp_gateway.allowed_hosts` SHALL get 421. A request SHALL get 401 unless its `Authorization` header is `Bearer <token>` where the token starts with `telebrain-ext-` and its SHA-256 matches an enabled client; the lookup SHALL read the database on every request. A request with an allowed `Host` that carries an `Origin` header, whatever its value, SHALL get 403 before its token is checked. Each client SHALL be limited to 60 requests per rolling 60 seconds, the excess getting 429. Request bodies over 64 KiB SHALL be refused. The listener SHALL serve at most 256 concurrent connections; every refused response (404, 421, 403, 401, 429, 413) SHALL close its connection, and an idle connection SHALL be closed after 15 seconds. A successful authentication SHALL update the client's `last_used_at`. Authentication failures SHALL be written to the application log without the token and SHALL NOT be written to the call log. Warn lines for 421, 403 and 401 refusals SHALL total at most 20 per 60 seconds; refusals beyond that SHALL be counted and reported in one summary line.

#### Scenario: Gateway responses by request

- **WHEN** requests in the table reach the gateway with host `box.tail1.ts.net` allowed
- **THEN** each gets the listed status

##### Example: request outcomes

| Path | Host | Token | Status |
| ---- | ---- | ----- | ------ |
| `/` | allowed | valid | 404 |
| `/api/status` | allowed | valid | 404 |
| `/mcp` | `other.example` | valid | 421 |
| `/mcp` | allowed | valid, with `Origin: https://claude.ai` | 403 |
| `/mcp` | allowed | none, with `Origin` | 403 |
| `/mcp` | allowed | none | 401 |
| `/mcp` | allowed | wrong value | 401 |
| `/mcp` | allowed | the main `mcp.token` | 401 |
| `/mcp` | allowed | a `telebrain-run-…` token | 401 |
| `/mcp` | allowed | token of a disabled client | 401 |
| `/mcp` | allowed | valid, `initialize` | 200 |
| `/mcp/` | allowed | valid, `initialize` | 200, not a redirect |

#### Scenario: Request from a browser page is refused

- **WHEN** a request with a valid token and an allowed `Host` carries an `Origin` header
- **THEN** it gets 403, the response carries `Connection: close`, no tool runs and the client's `last_used_at` is not updated

#### Scenario: Refusal logging is capped

- **WHEN** 100 requests without a token arrive within 60 seconds
- **THEN** at most 20 refusal warn lines are written for that window and a later summary line reports the 80 that were not written

#### Scenario: Refused request closes its connection

- **WHEN** a request without a token gets 401
- **THEN** the response carries `Connection: close` and the server closes that connection

#### Scenario: Disabling takes effect on the next request

- **WHEN** a client's token succeeds once and the client is then disabled
- **THEN** the next request with the same token gets 401

#### Scenario: Rate limit per client

- **WHEN** one client sends its 61st request within 60 seconds
- **THEN** that request gets 429 and another client's request in the same window is served
