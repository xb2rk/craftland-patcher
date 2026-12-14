# fake-compiler — deterministic stand-in for `fccompile_external.real.exe`

A Go stub that mimics the real compiler CLI closely enough for wrapper v2
tests: it reads `.fcg` sources from `-i`, writes `compiled/` output
(`ScriptManifest.json` + per-script blobs) and `editorGen/`
(`EditorGenLib.fcc` + `EditorGenSymbol.json`), and fails/sleeps on cue via
env vars. No editor, no real compiler, no Temp fixtures needed. Design
background: `docs/history/audits/v2-test-infra.md` §2 (fake-compiler contract) and
`docs/history/audits/v2-wrapper-design.md` (testing sections). Note this stub uses
the shortened `FAKE_*` env prefix from its task spec; the design doc's
`FCC_FAKE_*` names are accepted as fallback aliases for every knob.

## Build & sibling layout

```powershell
cd D:\Craftland Projects\_patch-sources\v2\fake-compiler
go build -o fccompile_external.real.exe .
```

The wrapper locates the real compiler **only** as a sibling of its own exe
(`fccompile_external.real.exe`, fallback `fccompile.exe` — see
`wrapper/serve.go: realExePath`). Stage it like this:

```
<stage>\fccompile_external.exe        <- wrapper (renamed copy of fccompile_wrapper.exe)
<stage>\fccompile_external.real.exe   <- this stub
<stage>\cache\                         <- point FCC_CACHE_DIR here
```

Run the *wrapper* exe with the canonical editor args; `FAKE_*` env vars are
inherited by the stub through the wrapper. Staging scripts in
`wrapper/tests/run_sandbox_suite.py` already copy wrapper + real
exe (+ sibling `.fcc/.json/.bytes` files when present) into a stage dir —
point their real-exe source at this build.

## Scenario runner

```powershell
go test ./cmd/fakefc/ -run TestFakeScenarios -v            # builds sibling exe if missing
go test ./cmd/fakefc/ -run TestFakeScenarios -v --exe C:\path\to\fccompile_external.real.exe
go test ./cmd/fakefc/ -run TestFakeScenarios -v --keep     # keep temp workdir (path printed)
```

Stdlib only. Prints `PASS`/`FAIL` per scenario, exits nonzero on failure.
Scenarios: `plain_compile`, `compile_twice_byte_identical`,
`preserve_incoming_suffix`, `stream_error_retry` (direct-invocation
simulation of the wrapper `fullCompile` retry),
`missing_symbol`, `fail_mode`, `preview_warning`, `symbol_modes`
(truncated + empty-eres), `delegate_modes`, `slow_mode`, `id_drift`
(two seeded drift compiles: symbol bytes differ, name-skeleton identical;
a third fresh-seed compile checks the recorded-seed default),
`sc_poison` (`FAKE_SC_POISON=1` injects one sentinel literal into
`StringCollection.json` — the wrapper's I7/SC gates must observe the
iso-vs-prev mismatch).

Source layout: `main.go` (CLI contract + config + orchestration),
`symbol.go` (registration suffix, symbol synthesis/repair, ID drift),
`emit.go` (source discovery, blob/manifest/SC emission), `wire.go`
(codec copy — deliberately duplicated from the wrapper so the fake
stays an independent test double; do not merge them).

## CLI contract

Accepted flags: value flags `-i -o -e -s -bnd -agent -session -elog`
(`;`-separated `-i` dirs; `-flag=value` form also accepted), bool flags
`-d -g -k -m -beta -c`. Notes:

- `-c` is treated as a **bool** here. The current wrapper parses `-c` as a
  value flag internally, but passes the original args through untouched, so
  the stub receiving a bare `-c` must not consume the next flag as a value.
- `-ver` (also `-version`/`--version`) prints `1.13.1-fake`, exit 0.
  `-h`/`--help`/`-help` print usage to stderr, exit 1 (mirrors the documented
  real-compiler behaviour). Unknown flags / positionals / missing values:
  stderr message, exit 1. Missing `-i/-o/-e/-s`: exit 1 with usage.

Paths are resolved relative to the process cwd (canonical editor
invocation). Before writing, an existing `-o` dir named `compiled` that
already contains `ScriptManifest.json` is cleared (same guard as the
wrapper's `clearCompiledDir`), so deleted sources do not leak stale blobs.

## Output contract

Given sources under `-i` (recursive, `.fcg` case-insensitive):

- **GIDs / blob names**: `blobToken(display)` = StdEncoding-base64 of
  `FK<NNNN…>` + `./<relpath>`, prefix chosen so the token contains no `/`
  (NTFS-unsafe). wrapper `findBlobKind` decodes the filename and anchors on
  `./`, so this round-trips. The same token is the graph's GID.
- **`ScriptManifest.json`**: `GraphID2Path` (gid → `./rel`), `ScriptDepend`
  (gid → `{Scripts: [import gids], ComponentItems: [], EnumItems: [],
  EventItems: [], PartialPropItems: {}, FullPropItems: {}}` from
  `import "..."` lines resolved relative to the importer), plus empty
  `ModuleDepend` / `ForceExportScripts` / `ElementEnumValueIDs`.
- **Graph blobs** (one per `.fcg`, token-named): `wrapBlob(encodeMsg(Graph))`
  using the copied schema encoder in `wire.go` — field 1 = `./rel`, field 5 =
  graph name parsed from `graph <Name>`, one Rule whose FuncCaller carries
  the registration ID as a `VarValue.StringValue` param, one VarDef (stable
  ID `fakevar_regID`, stable TypeID 5) whose value embeds the registration
  ID plus a source-content hash int so edits change the blob. No unknown
  fields (the wrapper's `hasUnknownFields` gate would trip).
- **Assembly blobs** (one `token + .fccb` per `.fcc/.fcgt` contract found,
  else one for `./FakeAssembly`): `CustomTypeMap` (component `FakeComp`
  100001 with prop `Arg0` 100008 whose default embeds the registration ID),
  `CustomEnumData` (`FakeEnum` 100002, valued items), `CustomEventData`
  (`OnFake` 100003), `CustomAPIData` (`FakeAPI` 100004),
  `OriginalScriptPath`. All custom IDs are stable constants, so iso/full
  generations pair by identity.
- **`StringCollection.json`**: sorted unique double-quoted literals from
  **contracts only** — deliberately not from graphs, so subset (iso/stub)
  compiles produce bytes identical to a full compile (the wrapper's
  `fallback-stringcollection` gate compares iso vs prev generation).
- **`editorGen/EditorGenLib.fcc`**: deterministic placeholder stream
  (`FAKE-EDITORGENLIB` + sha256 of regID + sorted source/contract hashes).
  The wrapper fingerprints/copies this file (`prepRoot`); the stub ignores
  copies placed at the project root.
- **`editorGen/EditorGenSymbol.json`** (also written to the `-s` path when
  it differs): the incoming symbol re-marshalled with sorted keys
  ("compiler order"), registration-suffix handling per `FAKE_SYMBOL_MODE`
  below. Good mode preserves incoming names/content (wrapper skeleton
  hashes stay stable) and repairs an all-empty ERes group to a valued one.

Determinism: with a fixed resolution of the registration suffix, two
compiles of identical inputs are byte-identical (compiled/ + editorGen/,
stdout included), unless `FAKE_ID_DRIFT=1` is set. Under drift only the
symbol's numeric IDs permute (see env matrix); GIDs are a pure function of
path/content and — stub finding — compiled blob bytes stay byte-identical
under drift, because drift rewrites only `EditorGenSymbol.json` while the
blob builders embed fixed numeric constants (100001…, TypeID 5) plus the
registration ID, never the symbol entry/member IDs. Do not assume this of
the real compiler; the `id_drift` scenario therefore asserts only symbol
skeleton equality + invocation-log counts and merely reports blob equality.

## Env matrix (`FAKE_*`, `FCC_FAKE_*` alias fallback)

| Env | Values (default) | Effect |
|---|---|---|
| `FAKE_MODE` | `ok` (def) · `stream-error-once` · `fail` · `slow` · aliases `stream-error`, `syntax-error` | `stream-error-once`: first invocation per state file exits 1 with `new file stream error: …` on stderr (exact substring the wrapper `fullCompile` retry keys on), writes nothing; later invocations behave as `ok`. `fail`: exit 1 (`FAKE_EXIT` overrides the code), `syntax-error` variant prints `error: ./<file>: fake syntax error`; writes nothing. `slow`: sleep, then `ok`. Unknown mode: exit 2, nothing written. |
| `FAKE_SLEEP_MS` | int ms (unset) | Pre-write sleep in any mode. With `FAKE_MODE=slow` and no `FAKE_SLEEP_MS`, falls back to `FAKE_SLOW_MS`, then 2000 ms. |
| `FAKE_SYMBOL_DELAY_MS` | int ms (0) | Sleep after blobs/manifest/lib are written, before the symbol file is written/removed — races wrapper `waitGoodSymbol`. |
| `FAKE_SYMBOL_MODE` | `good` (def) · `missing` · `truncated` · `empty-eres` | `missing`: delete symbol at `-s` and in editorGen. `truncated`: write first half of the good JSON. `empty-eres`: every ERes item `Value=""` (wrapper `symbolBad` → true via the ERes path). Unknown: exit 2. |
| `FAKE_ID_DRIFT` | `1` (def off; `true`/`yes`/`on` also accepted) | Permute numeric IDs in `EditorGenSymbol.json` only: every numeric `ID` on `Components`/`Events`/`Enums`/`Graphs` entries and their members (recursively) is reassigned from the sorted pool of existing values, shuffled by a seeded RNG and dealt back in fixed section/entry traversal order. String IDs (registration graph ID, prop string IDs) and `NameSpace` are untouched; names/members/order are unchanged, so the name skeleton is stable while symbol bytes move. The value multiset is preserved and the result is a pure function of (`FAKE_DRIFT_SEED`, slot order, ID multiset) — same seed + same semantics reproduces the same assignment regardless of incoming IDs. Compiled blobs are *not* drifted (fixed constants; see Determinism). Fewer than 2 numeric IDs: no visible change. Combine freely with `FAKE_SYMBOL_MODE` (drift applies to the repaired/emptied symbol before any truncation). |
| `FAKE_DRIFT_SEED` | int · any string · unset (def fresh random per invocation) | Seed for the `FAKE_ID_DRIFT` shuffle. Integer values used directly (negatives allowed); non-numeric strings are sha256-hashed to an int64. Unset: a fresh random non-negative int64 is minted per invocation. The effective seed is recorded in every invocation-log line as `driftSeed` (with `idDrift: true`) whenever drift is on, so a drifted run is always attributable after the fact. |
| `FAKE_SESSION_SUFFIX` | string · `random` · unset | Registration suffix after `EDITOR_GEN_RESOURCE_REGISTERATION_ID`. Set: used verbatim (replaces any incoming suffix in symbol + blobs). `random`: fresh mint this invocation. Unset: **preserve** the suffix from the incoming symbol (real-compiler behaviour); mint a random 9-char `[0-9a-z]` base36 suffix only when the incoming symbol has none (editor JS mints `Math.random().toString(36).substr(2,9)` per session; the compiler preserves). |
| `FAKE_WARN_FILES` | `;`/`,`-separated tokens | Preview-state warnings on stdout. Token `<match>[=<label>]`: match is a rel path, `./rel`, basename, or substring of a source path. Label defaults to the parsed graph name for file matches, or the token itself when nothing matches. Line format: `Warning: The content of the preview state is not stable: <label>, please use it with caution`. |
| `FAKE_LOG` | path | Append one JSON line per invocation (best-effort, never fails a compile): `{ts, args, argsHash, cwd, mode, symbolMode, sessionSuffix, idDrift, exit}` plus `driftSeed` iff `FAKE_ID_DRIFT` is on (the effective seed, explicit or freshly minted). `argsHash` = sha256 hex of args joined with `\x00`. Drivers snapshot the line count before a wrapper run and assert on the delta (HIT ⇒ 0 new lines). |
| `FAKE_STATE` | path | JSON state `{streamErrorsSeen, invocations}` for `stream-error-once`. Default `<exeDir>/fakecompiler-state.json` (staged dir is per-scenario, so the default is isolated). Concurrent invocations race read-modify-write — acceptable for tests. |
| `FAKE_EXIT` | int | Exit-code override for `FAKE_MODE=fail`. |
| `FAKE_LOGIC_TYPES` | int (def 0) | Emit N unnamed logic types per graph blob: extra VarDefs whose `TypeID` is `100000 + per-invocation random offset + i` with no TypeMap entry — the genuine compiler's generation-local allocation. Stub and shard invocations therefore produce different numeric IDs for the same declarations, exercising the wrapper's pair-map canon translation. |
| `FAKE_SHUFFLE` | `1` (def off) | Shuffle VarDef order within each graph blob (per-invocation RNG), standing in for map-iteration write-order nondeterminism. Pairing in the wrapper is by member key, so order must not matter. |

Invalid numeric env values are treated as unset. All knobs are read by the
stub only — the wrapper invocation stays byte-identical to production.

## How wrapper v2 tests will use it

Stage wrapper + this stub as above, set
`FCC_CACHE_DIR=<stage>/cache`, `FCC_WRAPPER_DEBUG=1`, and per-scenario
`FAKE_*` vars; assert on (a) shadow-log verdicts in
`<cache>/shadow-log.jsonl`, (b) `FAKE_LOG` invocation deltas, (c) exit
codes and stdout/stderr replay. Mapped to `docs/history/audits/v2-test-infra.md`
§2.8 scenarios (F1…): baseline/HIT (delta 0 — verified), cross-session
remap (rewrite incoming symbol, or change `FAKE_SESSION_SUFFIX`
same-length; different-length blocks remap), comment edit ⇒ merge `PASS`
(stable IDs + contract-only StringCollection make stub/iso pairing work —
verified end-to-end against the current wrapper), prefab touch ⇒ reg-gate
full compile, `FAKE_MODE=stream-error-once` ⇒ `fullCompile` backoff retry
(1 s/2.5 s — budget ≥4 s), `FAKE_SYMBOL_MODE=missing|truncated|empty-eres`
⇒ `symbolBad` gate paths, `FAKE_SLEEP_MS` + `FAKE_SYMBOL_DELAY_MS` ⇒
lock-contention and `waitGoodSymbol` races, `-ver`/`-h`/unknown args ⇒
delegate-direct passthrough (no cache interaction). Warm stdout lines
capture/replay on HIT comes from `FAKE_WARN_FILES`. `FAKE_ID_DRIFT=1`
(optionally pinned via `FAKE_DRIFT_SEED`) simulates a compiler that
reassigns symbol numeric IDs per generation while keeping the name
skeleton stable — the wrapper must treat that as unchanged semantics,
not as a symbol change.

## Limitations

- `wire.go` is encoder-only (decoder omitted); the `Schemas` table is a
  manual copy of `wrapper/wire.go` — if the wrapper's schema
  changes, mirror it here (attribution comment in `wire.go`).
- ID drift (`FAKE_ID_DRIFT`) covers `EditorGenSymbol.json` numeric IDs
  only; compiled blobs keep their fixed numeric constants and stay
  byte-identical under drift (unlike a real compiler whose blobs embed
  the same IDs). `FAKE_MODE=stream-error-once` is the only cross-invocation
  state; drift itself is stateless (seeded shuffle of the sorted pool).
- No real FCG semantics: any `.fcg` text compiles; syntax errors only via
  `FAKE_MODE=fail`. Imports strip `//` comments naively (no block-comment
  or string-aware handling); string-literal extraction is a simple regex.
- Blob filenames are base64 of the path: very long paths can exceed NTFS
  name limits, and for pathological paths where every alignment encodes a
  `/`, the token falls back to `/`→`_` sanitisation (blob still written and
  scanned by assembly readers, but `findBlobKind` will not match it).
- `-i` dirs are expected under the cwd; files outside it fall back to
  basename display paths.
- Contract files produce one identical-shaped assembly each (only
  `OriginalScriptPath` differs); contracts are not semantically parsed.