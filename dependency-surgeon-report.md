# Dependency report

Date: 2026-12-29. Mode: remove dependencies (Go modules), limited to the MCP SDK. Skill version: 0.4.0.

## Result
Third-party modules: 36 -> 26
Third-party lines, desktop build: 1,221,037 -> 1,165,567 (whole modules, the way the tool counts)
Binary size, Windows amd64, Go 1.27.5, unstripped, version 0.1.1 with and without the change:
- `stars`: 36,639,744 -> 33,883,648 bytes. The audit measured 26.6 MB with the whole agent feature taken out; the feature needs the rest.
- `starsmcp`: 14,783,488 -> 9,588,736 bytes, now without any third-party module
- `starshost`: had none before

## Dependencies
| Module | Version | Verdict | Rung | Reason |
|---|---|---|---|---|
| `github.com/modelcontextprotocol/go-sdk` | v1.9.1 | removed | 3, reimplemented in `internal/mcp` | 541 lines on the standard library cover what the app used |
| `github.com/google/jsonschema-go`, `github.com/segmentio/encoding`, `github.com/segmentio/asm`, `github.com/yosida95/uritemplate/v3`, `golang.org/x/oauth2`, `golang.org/x/time` | | removed | left with the SDK | |
| `github.com/hajimehoshi/ebiten/v2` | v2.10.7 | kept | 5 | Window, graphics, input and text on five systems |

## Dependencies that remain
- `github.com/hajimehoshi/ebiten/v2`, with `purego`, `hideconsole`, `gomobile`, `typesetting`, `rasterx`, `x/image`, `x/text`, `x/sync` and `x/sys`:
  window, graphics, input and text on Windows, Linux, macOS and Android; replacing it would mean writing a graphics engine. Decided by the developer on 2026-12-29.

## How the replacement was made and compared
- Written from the MCP specification of 2026-07-28, the documentation of the SDK, and recordings of what the SDK answers. Its source was not read, except the
  comments of one options struct (`StreamableHTTPOptions`) during the audit.
- The client of the SDK used the old and the new server side by side in a scratch copy: 9,018 calls over standard input and output and over HTTP, with the
  protocol versions 2026-07-28, 2025-11-25 and 2025-06-18. Tool lists, schemas, answers and which calls are refused were the same.
- Different on purpose: the wording of refused arguments; no `logging` and `listChanged` capability, which did nothing here; HTTP requests are not refused for
  their `Accept` header; an unknown method of the older versions gets a JSON-RPC error with status 200 over HTTP.
- Left out: batches (only the version 2025-03-26 has them), event streams, notifications of the server, and stopping a tool that was cancelled over standard input.

## Security findings
Lines of derived code read: 541, and the call sites in `agent`, `cmd/starsmcp` and `ui/agent.go`.
| Severity | File:line | Summary | Resolution |
|---|---|---|---|
| info | internal/mcp/mcp.go:4 | Batches, event streams and stopping a cancelled tool are not supported | left out on purpose |

Rules that are kept and tested: messages are limited to 4 MB; names in messages count exactly as written; a name that comes twice cannot mix two values;
unknown, missing and wrongly typed arguments are refused; numbers are never rounded or cut; headers must match the message.
The token, `Origin` and `Host` checks are the app's own code, are unchanged, and run before the new code.
Tools: `go vet` and `go test -race` pass; `FuzzServe` ran 3.2 million inputs without a failure.
Advisories: `govulncheck` with the permission of the developer, before and after: no vulnerabilities found.

## Lock-down of the dependencies that stay
- `go.sum` is committed, `go mod verify`, `go build -mod=readonly`, checksum verification, no automatic merging: pass
- CI runs the checks: `go mod verify` and `govulncheck` (Windows, Linux, macOS) were added to `ci.yml`. `surgeon check` is not in CI.

## Tests added
- `internal/mcp/mcp_test.go`: every method, both kinds of versions, schemas, argument rules, stream, HTTP statuses and headers, and a fuzz test
- `internal/mcp/mcptest`: a small client, which the tests of `agent`, `cmd/starsmcp` and `ui` use in place of that of the SDK

Baseline, with the original program and the reference data: 1,367 passed, 25 skipped, 1 failed. `TestGoldenOrders` failed before, too: the reference game
`tiny45` was never committed.

## Questions and answers
- Replace the MCP SDK? -> yes
- Send module names and versions to the vulnerability databases? -> yes
- Keep Ebitengine, and record the reason? -> yes

## For review
The code is in the merge commit 40b1a68. This report, the manifest and two lines of the docs came after it.

## Not covered
One run covers one ecosystem. Not looked at: the npm packages of `netplay/worklet` (`hyperswarm` and `bare-pipe` ship), and the Android
app's `androidx.core` and Bare Kit. The Windows icon step runs `github.com/akavel/rsrc` from the network at build time.

## Limits
Protected against: later malicious or compromised releases, a hijacked maintainer account, new
transitive dependencies in an update.
Not protected against: code that was already malicious in the copied version.
Copied code receives no upstream fixes by itself; run the upstream fix check regularly.
This report is not legal advice.
