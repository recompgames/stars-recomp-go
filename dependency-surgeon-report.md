# Dependency report

Date: 2026-12-29. Mode: audit only (Go modules). Skill version: 0.4.0.

All verdicts are proposals. No dependency was changed. At the developer's request the Go version was raised from 1.25.0
to 1.27.5 in the same session; that is separate from this audit.

## Result
Third-party modules: 36 -> 26 with the MCP SDK replaced (measured in a scratch copy). 17 of the 36 are compiled into something the
app ships (16 on the desktop, and `gomobile` on Android); the other 19 are only named by dependencies.
Third-party lines, desktop build: 1,221,037 -> 1,165,567 (whole modules, the way the tool counts)
Binary size, Windows amd64, Go 1.27.5, unstripped:
- `stars`: 36,485,632 -> 26,585,600 bytes with the AI agent feature taken out. A replacement adds some of that back.
- `starsmcp`: 14,782,464 -> not measured, because its replacement does not exist yet
- `starshost`: 5,607,936, no third-party modules already

## Dependencies
Reachable lines are for Windows amd64. Linux and macOS were scanned too and lead to the same verdicts. On Android the scan found
the modules but not the reachable lines.

| Module | Version | Reachable / total lines | License | Verdict | Rung | Reason |
|---|---|---|---|---|---|---|
| `github.com/modelcontextprotocol/go-sdk` (**large**) | v1.9.1 | 17,684 / 28,059; with the modules that leave 28,779 / 55,470 | Apache-2.0 and MIT, in transition | Recommend removing; developer decides | 3, reimplement | A small part of it is used |
| `github.com/hajimehoshi/ebiten/v2` (**large**) | v2.10.7 | 67,118 / 142,282; with the modules that leave 150,956 / 929,291 | Apache-2.0 | Recommend keeping; developer decides | 5, keep | Window, graphics and input on five systems |

Leaving with the MCP SDK: `google/jsonschema-go`, `segmentio/encoding`, `segmentio/asm`, `yosida95/uritemplate`,
`golang.org/x/oauth2`, `golang.org/x/time`.

Leaving only with Ebitengine: `ebitengine/purego`, `ebitengine/hideconsole`, `ebitengine/gomobile`, `go-text/typesetting`,
`srwiley/rasterx`, `golang.org/x/image`, `golang.org/x/text`. Used by both: `golang.org/x/sync`, `golang.org/x/sys`.

### MCP SDK
- Used by `agent`, `cmd/starsmcp` and `ui/agent.go`: a server with typed tools, over standard input and output and over stateless
  HTTP with JSON answers. OAuth, resources, prompts and resumable streams are not used, but are compiled in.
- A replacement needs: JSON-RPC, the start of a session, `ping`, listing and calling tools, the two transports, JSON schemas made from Go
  types, and validation of arguments. Estimate: 400 to 600 lines of own code, on the standard library.
- The tests use the client of the SDK too, in the test files of 3 packages (`agent`, `cmd/starsmcp`, `ui`), so they need a small test client.
- Risk: the server reads input from outside, and the MCP specification still changes. Following it would be this project's job.
  The token and origin checks of the HTTP server are the app's own code and stay. The SDK's own protection against DNS rebinding goes;
  the app's `Host` check covers the same case.
- Copying is not proposed: above the 1,500 line limit, assembly in `segmentio/asm`, and two licenses in one module.

### Ebitengine
- Replacing it means writing window, graphics, input and Android support for each system. Copying is ruled out by size and by its
  assembly, cgo and `linkname` code.
- Possible later step: its package `text/v2` alone brings `typesetting`, `rasterx`, `x/image` and `x/text` (83,460 reachable lines).
  An own drawer for the four Liberation Sans files would remove these 4 modules. It would have to match the present widths and
  sharpness, so it is not recommended now.

## Dependencies that remain
- `github.com/hajimehoshi/ebiten/v2`: undecided, keeping is recommended
- `github.com/modelcontextprotocol/go-sdk`: undecided, reimplementing is recommended

## Security findings
Lines of derived code read: none, nothing was copied or written.
Advisories: not checked, because permission to send module names and versions to `api.osv.dev` and `vuln.go.dev` was not given yet.

## Lock-down of the dependencies that stay
- `go.sum` is committed: pass
- `go mod verify`: pass
- `go build -mod=readonly`: pass
- Checksum verification is on, and nothing in the project turns it off: pass
- No automatic merging of updates: pass
- CI runs the checks: **finding**. It runs none of `go mod verify`, `govulncheck ./...` and `surgeon check`. Proposed: add them.
  `surgeon check` needs a manifest first, which a removal run writes.

## Tests added
None (audit). Call sites without coverage:
- MCP SDK: none
- Ebitengine: `cmd/stars/main.go` 63-68 (the start of the window); `ui/app.go` 178 (scale of the monitor); `ui/input.go` 95, 97, 98, 109,
  110, 125, 128, 131, 174 (modifier keys, touch and key repeat)

Baseline: build and vet pass. Tests without the original program pass in CI. With the original program and the reference data: 1,344 passed, 25 skipped, 1 failed.
`TestGoldenOrders` fails because the reference game `tiny45` was never committed. A removal run needs the developer's word that this is
an accepted baseline.

## Questions and answers
- Ownership: not asked again; the developer publishes this repository's releases.
- Platforms: not asked; taken from the release and CI files (Windows, Linux, macOS, Android).
- Open: may module names and versions be sent to the vulnerability databases?
- Open: replace the MCP SDK, keep it, or skip it?
- Open: keep Ebitengine, and record the reason?

## For review
Nothing is staged. This report is the only file the audit wrote.

## Outside this audit
One run covers one ecosystem. Not audited: the npm packages of `netplay/worklet` (`hyperswarm` and `bare-pipe` ship), and the Android
app's `androidx.core` and Bare Kit. The Windows icon step runs `github.com/akavel/rsrc` from the network at build time.

## Limits
Protected against: later malicious or compromised releases, a hijacked maintainer account, new
transitive dependencies in an update.
Not protected against: code that was already malicious in the copied version.
Copied code receives no upstream fixes by itself; run the upstream fix check regularly.
This report is not legal advice.
