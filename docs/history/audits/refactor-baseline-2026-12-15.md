# Refactor baseline — P0 (2026-12-15)

Base commit `45c7e09`. Measured on Windows dev machine, Go per `go.mod`,
no `FC_TEST_*` / `FC_GRAPH_*` env set (env-gated genuine-compiler tests
skip, exactly as in CI).

- `go vet ./...` — clean.
- `go test ./...` — all packages pass. Slowest: `internal/wrapper`
  68.9s, `internal/cli` 27.7s, `cmd/fakefc` 7.6s, `internal/spawn` 7.4s.

Statement coverage per package (only each package's own test binary is
instrumented by `go test -coverprofile`; this is the same aggregation
`crafttool verify` enforces):

| Package | % | Package | % |
|---|---|---|---|
| internal/wrapper | 71.8 | internal/loader | 80.0 |
| internal/merge | 40.6 | internal/asarbuild | 63.3 |
| internal/generation | 0.0 (no in-package tests) | internal/gen | 87.7 |
| internal/compwire | 72.0 | internal/accept | 69.6 |
| internal/store | 50.0 | internal/analyze | 64.6 |
| internal/cli | 18.9 | internal/audit | 42.1 |
| internal/scunion | 86.7 | internal/ops | 56.0 |
| internal/asar | 78.8 | internal/release | 85.5 |
| internal/specs | 77.3 | internal/publish | 71.6 |
| internal/pathutil | 63.3 | internal/install | 75.7 |
| internal/strutil | 66.7 | internal/fixture | 77.3 |
| internal/runtimecfg | 71.0 | internal/spawn | 56.0 |

New coverage floors added in P0 (ratchets, ~2–3 points below measured):
`wrapper` 69, `merge` 38, `compwire` 70, `store` 47.
`generation` floor deferred to P2 (when tests move into the package);
`cli` floor deferred to the verify split.

Frozen contracts (must not change in any refactor phase): verdict
strings, shadow-log v1/v2 JSON schema, on-disk snapshot layout and
`meta.r17.json`, cache-key derivation, `FCC_*` env spellings,
manifest fail-closed unknown-field handling, stub line padding.
