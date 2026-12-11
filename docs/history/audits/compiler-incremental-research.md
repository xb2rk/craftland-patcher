> **Historical snapshot** — tài liệu tại thời điểm ghi, không còn được cập nhật. Đường dẫn trong nội dung có thể đã cũ; xem docs/README.md để tới tài liệu hiện hành.

# Compiler incremental research — remaining full-compile causes and "rebuild only what changed" v2

Date: 2026-12-11. Scope: research/analysis only — no code changes, no live swaps.
Repo: `D:\Craftland Projects\_patch-sources`.
Data sources (all read live during this analysis):

- Wrapper shadow log: `%LOCALAPPDATA%\craftland-fccompile-cache\shadow-log.jsonl` — **70 records, 9,042 bytes** at analysis time (file is append-only and live; counts below are that snapshot).
- Wrapper Go source: `wrapper/serve.go` (`tryMergeServe` gates ll.373-587, `mergeFromIso` ll.703-1414), `stubshadow.go` (`stageAndCompileStub`/`tryStubServeAttempt`), `main.go` (`run()` HIT/merge gate reasons ll.1073-1240, `regFingerprint`/`regInputOK`/`egenFingerprint`/`symbolBad`), `merge.go` (`interfaceSetsEqual` l.839, `collectPairs`, `transformGraph`), `verdict.go` (verdict-string contract), `stubgen.go` (`makeStubGen`).
- `docs/measurements/PHASE1-2-MEASUREMENT.md` §§1-47 (sandbox matrices used where live n is tiny).
- `docs/audits/ghidra-findings.md` — compiler is single-threaded (0 `newproc` from project code), 3 repeated lex/parse phases, map-iteration nondeterminism is structural (`GenPreCompileAssembly` 3× `mapiterinit`, `BuildIdentifierCache` 2×, `_TopologicalSort` 2× + sort). Consequence used throughout: **byte-equality across generations is unattainable by design; any incremental verification must be canonical/name-space based, never byte based.**
- `docs/audits/reghash-finer.md` + `compiler-deep-dive.md` (GOMAXPROCS=1 is +57% slower; no env tuning helps — §23 of measurements).
- FE editor logs `%APPDATA%\FE\logs\2026_12_11*.log` — 19 files, **162 `fccompile_external.exe` spawn lines, 154 exit lines** on 2026-12-11.

Snapshot meta corroboration: 4 snapshot dirs present (`4509814c…` PVZ key, `65e88b0c…` DigAPet, `f90ac59e…` PVZ older key, `d56791e0…` PVZ oldest, lacking `RegHash`/`CompilerHash` — itself a §25/§27 cold cause). Cache `stats.json`: `FullEmaSec=30.65`, `PerGraphEmaSec=0.11` (default, `IsoSamples=0` — the adaptive-cap EMA was retired in §18 v9.9-nocap but the file remains).

> Caveat on live-sample bias (load-bearing for every frequency below): the 70 shadow records span **15 wrapper versions** (v9.7 → 1.0.15) on a single day dominated by UI saves on DigAPet and no-change Runs on PVZ. Only **50/70 records carry `ms`** (added in 1.0.7, §31), only **5/70 carry `changed`/`closureGraphs`/`stubSec`** (all PASS-path records from v9.9/1.0.5 era). Script-edit PASS behaviour is therefore measured live at n=4; sandbox matrices (§§13-19 of measurements) are cited alongside wherever live n < 10.

---

## 1. Quantification — remaining full-compile causes

### 1.1 Verdict distribution (shadow-log, n=70)

| Verdict | n | % | Outcome |
|---|---:|---:|---|
| HIT | 39 | 55.7% | served snapshot, no compile |
| PASS | 4 | 5.7% | incremental merge served (stub-iso) |
| baseline-stored | 10 | 14.3% | full compile, snapshot stored |
| full-nostore | 10 | 14.3% | full compile, **nothing stored** (reason=`bad-symbol` ×10) |
| gate-blocked | 5 | 7.1% | full compile after HIT+merge gates refused |
| fallback-interface-changed | 1 | 1.4% | merge refused → full compile |
| full-stored | 1 | 1.4% | full compile, stored despite bad symbol (1.0.14+ mechanism, §46) |
| **All other `fallback-*` verdicts in `verdict.go`** | **0** | 0% | defined (33 strings) but **never observed live** in this log |

Warm (HIT+PASS) = 43/70 (61.4%). **Cold (full compile ran) = 27/70 (38.6%)**: baseline-stored 10 + full-nostore 10 + gate-blocked 5 + full-stored 1 + fallback-interface-changed 1.

By project key:

| Key (project) | Records | HIT | PASS | baseline | full-nostore | gate-blocked | full-stored / fallback |
|---|---:|---:|---:|---:|---:|---:|---|
| `4509814c` (PlantsVsZombiesFCC-ui-sync-qa) | 38 | 28 | 2 | 0 | 1 | 5 | 1 / 1 |
| `65e88b0c` (DigAPet) | 24 | 6 | 0 | 9 | 9 | 0 | 0 / 0 |
| `f90ac59e` (PVZ, older key) | 5 | 4 | 1 | 0 | 0 | 0 | 0 / 0 |
| `e78620ba` | 2 | 1 | 0 | 1 | 0 | 0 | 0 / 0 |
| `d56791e0` (PVZ, oldest key) | 1 | 0 | 1 | 0 | 0 | 0 | 0 / 0 |

The two projects have opposite cold profiles: PVZ cold = `reggate` gate-blocked (4 of 5 gate records are `hit:reggate,merge:reggate` at 17:03-17:14, §47 lock-incident window; the 5th is the §28 `egen-fingerprint` record at 14:01, since fixed by 1.0.5). DigAPet cold = bad-symbol triple-spawn (§46): 9× full-nostore + 9× baseline-stored, i.e. **9 UI-save episodes each costing nostore→baseline→(HIT)**; detected nostore→baseline-within-2-records episodes = **8** (one episode's pair straddles a HIT).

### 1.2 Time distributions (`ms` present on 50/70; `fullSec` on 21/70)

| Verdict | n(ms) | min | p25 | median | p75 | max | mean | Σ ms |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| HIT | 26 | 451 | 766 | **818** | 1,009 | 2,621 | 953 | 24.8 s |
| PASS | 0 | — | — | — (pre-`ms` era; sandbox stubSec 0.6-5.1 s, wall 3-10 s) | — | — | — | — |
| baseline-stored | 9 | 24,786 | 28,280 | **28,986** | 33,809 | 90,989 | 36,363 | 327.3 s |
| full-nostore | 10 | 25,000 | 32,408 | **60,589** | 66,426 | 75,664 | 52,412 | 524.1 s |
| gate-blocked | 4 | 27,231 | 31,919 | **58,482** | 78,035 | 78,035 | 48,917 | 195.7 s |
| full-stored | 1 | 42,868 | — | 42,868 | — | — | — | 42.9 s |
| fallback-interface-changed | 0 | — (stubSec 5.3 s wasted, then full) | — | — | — | — | — | — |

`fullSec` (compiler-only seconds, excludes wrapper waits): baseline-stored median **28.8 s** (n=10, range 24.6-37.4); full-nostore median **54.4 s** (n=10, range 24.7-60.8 — inflated by symbol-wait/lock waits inside `ms`, and by machine load during the 16:53-17:02 DigAPet sequence). Sandbox full-compile reference: 30.9-33.9 s (§2), deep-dive bench median 35.9 s with 27% spread (§23).

**Time concentration:** records with `ms`: cold 24, warm 26. Cold Σ = **1,089.9 s of 1,114.7 s total = 97.8% of measured wrapper time**, from 24/50 records. Median cold record costs ~35-70× a HIT. Any v2 mechanism that converts cold→warm verdicts attacks this 97.8%; mechanisms that only speed the PASS path attack at most the stubSec slice (§13: 0.4-3.4 s).

HIT sub-split (registration remap, §29): remapped HITs 20/26, median **847 ms**, median 188 files remapped; non-remapped HITs 6/26, median **621 ms**. Cross-session remap costs ~+0.2-0.4 s — acceptable, not a target.

PASS live detail (n=4, all `PlantStats.fcg`, closure=14): stubSec 0.6 / 0.8 / 0.7 / 0.7 s. The single live `fallback-interface-changed` (record 3, PVZ, closure 229, stubSec 5.3 s wasted) is the only live observation of the interface gate; sandbox probes (§17 B2/B4) show it is the standard outcome for member add/remove.

### 1.3 Gate-reason frequencies (live)

| Reason string | n records | Source gate |
|---|---:|---|
| `reason=bad-symbol` (full-nostore) | 10 | `symbolBad(egenAbs)` true at entry and after 2 s post-compile recheck (§§41-43,46) |
| `hit:reggate,merge:reggate` | 4 | `regInputOK` false: RegHash (path set + normalized symbol hash, reg3 §45) mismatch |
| `hit:egen-fingerprint,merge:egen-fingerprint` | 1 | editorGen `.fcc` set hash mismatch (§28; fixed 1.0.5) |
| (no reason recorded — pre-1.0.4 silent gates) | ≥0, unobservable | §27: gates before `tryMergeServe` wrote no shadow record until 1.0.4 |

**Undercount warning:** FE logs show **162 spawns** on 2026-12-11 vs **70 shadow records total** (all days/versions in file). ≥92 spawns produced no shadow record: silent full compiles (§§40-42: hash-incomplete, symbolBad-nostore pre-1.0.9), `delegateDirect` shapes, and sessions before wrapper installs. Live frequencies above are therefore **lower bounds for cold paths**, especially early-day ones. FE spawn→exit durations (median 28.6 s, 92/152 paired spawns in the 25-40 s bucket, 36 <2 s) are **not** wrapper durations — the editor buffers compiler stdout while its thread is blocked (§§37,39,40) — they are usable only as spawn-count/clustering evidence (§2.2), never as compile time.

### 1.4 Top remaining cold paths (ranked by observed count × cost)

| # | Cold path | Live n | Sandbox n (measurements §§13-19) | Median cost each |
|---|---|---:|---:|---:|
| 1 | **Bad-symbol UI-save spawn → full-nostore, then next spawn full→baseline** (triple-spawn A+B, §46) | 10 nostore + 9 baseline (DigAPet) | §42/43 episodes ×4 narrated | nostore ms median 60.6 s + baseline 29.0 s ≈ **89 s per UI save** |
| 2 | **reggate full** after registrable/symbol change | 4 gate-blocked (+1 egen-fp) | §19 R2/R4 full×2 | ms median 58.5 s (lock-inflated, §47); fullSec ~29-36 s |
| 3 | **First-compile-per-key baseline** (incl. B-spawns of #1 and reg3/CompilerHash transitions §§25,44,45) | 10 baseline-stored total | every matrix starts here | fullSec median 28.8 s |
| 4 | **Interface-changed** (member add/remove in existing graph) | 1 live | §17 B2/B4 ×2, §15 K1 ×1 | stubSec wasted 2.9-5.3 s + full ~35 s |
| 5 | **Contract semantic edit** (`fallback-assembly-changed`) | 0 live | §16 ×1 (MaxInventoryCapacity default) | full ~35 s, no iso wasted |
| 6 | **Add/delete/rename file** (`fallback-added-deleted`) | 0 live | §17 N3/N7b ×2 | full 36.8 s |
| 7 | Everything else in `verdict.go` (pair-*, conflicts, unmapped, manifest-*, enum-*, stringcollection, isolated-failed, special-mode, compiler-changed, registration-id-length, lock-timeout, hash-incomplete…) | 0 live | isolated probes: pair-unstable §17 B3, conflicts §17 C3 | — |

Sandbox PASS evidence for contrast (§§13,14,17,18): stub-serve PASS at closures 1-227 (stubSec 0.4-3.4 s regardless of closure), 15-file simultaneous edit PASS (stubSec 5.1 s), new-file PASS, comment/whitespace contract PASS. I.e. **the merge machinery itself is not the bottleneck — the gates around it are.**

---

## 2. Classification of every remaining full-compile trigger

Legend: **(a)** genuinely required — semantics changed, full compile is correct; **(b)** conservative-by-design — incremental is possible with more proof/work (proof obligation stated); **(c)** editor-flow artifact — cost created by spawn pattern/timing, not by source semantics.

### 2.1 Gate-by-gate table (code order: `run()` HIT gates → merge gates → `tryMergeServe` → `mergeFromIso`)

| Trigger (verdict/reason) | Class | Live n | Rationale / proof needed to relax |
|---|---|---:|---|
| `hit:no-snapshot-for-key` → baseline (first compile for a key) | (a), inflated by (c) | part of 10 baselines | Required once per distinct input set. Inflated because key changes on any hashed-input change incl. `.meta` (see below) and because triple-spawn B is a "first compile" for the post-save key (§46). |
| `hit:symbol-bad` / `merge:symbol-bad-current` after 6 s `waitGoodSymbol` (§§41-43) | **(c)** primary, (b) residual | 10 nostore (`bad-symbol`) | Editor deletes/rewrites `EditorGenSymbol.json` around UI-save spawns and writes it **after** compile exit (its thread is blocked on us, §41/46) — waiting cannot succeed by construction. 1.0.14 already half-fixes: store bad-symbol snapshot flagged `SymbolBad`, allow later HIT via `snapSymbolServeOK` (same-session, egen-fp match, no remap). Merge still blocked. Full fix = M1 (§3.1): split RegHash so path-set+egen-fp (computable symbol-free) can gate a serve while symbol content is pending, with post-hoc invalidation. Proof: symbol absence is transient editor state, never a content change that path-set/egen-fp would miss — needs shadow-mode "would-have-served" logging first. |
| `hit:reggate`/`merge:reggate` — registrable **path set** changed | (a) if new file registers resources; **(b)** if it registers nothing | 4 gate-blocked (bundled with symbol part, not separable in log) | reg3 (§45) = sorted registrable paths + sha256(normalized symbol). Adding a `.ui` that contributes no component/event/resource registration still changes path set → full. Proof to relax: symbol-hash-only gate + path-set as advisory; i.e. drop path set from RegHash once symbol content (which is generated from registrations) is the ground truth per `reghash-finer.md` evidence (symbol byte-identical modulo suffix across UI text/structure edits). |
| `hit:reggate`/`merge:reggate` — **symbol content** changed | (a) | (same 4, inseparable) | Registration identity genuinely changed (component/event/resource added/removed). Prefab-registration breakage §19 is the failure mode if served stale. Keep full. |
| `merge:symbol-bad-prev` (prev snapshot symbol bad) | (c) | 0 logged | Unflagged bad snapshots pre-1.0.14 poison merge eligibility. M1 + `SymbolBad` flagging already mitigates HIT side. |
| `hit/merge:egen-fingerprint` (editorGen `.fcc` set hash) | (a) mostly | 1 (§28, fixed) | Real library-generation change → required. Residual (b): hash is whole-set; a regeneration differing only in files irrelevant to this project still blocks. Proof to scope: per-`.fcc` hashes already computed inside `egenFingerprint` — persist them and gate only on files actually linked (prepRoot copies). |
| `hit:compiler-hash` / `fallback-compiler-changed` | (a) | 0 live (transitions §§25,27) | Compiler binary changed → ID-space invariants (§17 small-registry stability) unproven for new binary. Keep full once; cost is one baseline. |
| `hit:regid-length` / `fallback-registration-id-length` | (b) | 0 live | Suffix minted `Math.random().toString(36).substr(2,9)` (§29) is nominally 9 chars but base-36 trailing-zero truncation can shorten it; length mismatch blocks byte-remap. Proof to relax (M7, §3.5): decode/re-encode blobs through the Msg codec instead of byte-replace, gated by `hasUnknownFields` + canonical equality. Rare but converts cross-session HIT (20/26 live HITs are remapped) back from full (~29 s) to ~1 s. |
| `fallback-added-deleted` (any deletion; rename = delete+add) | deletion: (a)/(b); rename: **(b)** | 0 live; sandbox §17 N3/N7b ×2 (36.8 s each) | Deletion changes graph set + manifest + every inbound reference. Relaxation (M6 tombstone, §3.4) needs reverse-reference index proving no surviving graph references the deleted graph's types/events/props, plus manifest pruning symmetric to the existing added-graph rewrite (`serve.go` ll.1272-1273). Rename is the common sub-case and is delete+add of identical content — content-hash pairing makes it cheaper to prove. |
| `fallback-added-contract` (added file not `.fcg`, i.e. new `.fcc`/`.fcgt`) | (b) | 0 | A new contract alone is referenced by nobody yet; danger is only same-save consumer edits embedding new defaults. Proof: contract-diff empty for all pre-existing contracts + no modified consumer references new types (same reference index as M3). |
| `fallback-nochange` (.meta-only diff) | **(c)/(b) — cheapest fix in this doc** | 0 live; mechanism proven in code | `.meta` sidecars **are** hashed into the cache key (`main.go` l.192 `fileHashes`) but stripped from the merge diff (`serve.go` `keepNonMeta` ll.378-390, comment: ".meta sidecars do not affect compiler output"). Result: meta-only touch → new key → HIT miss → merge sees zero diff → `fallback-nochange` → full compile. Proof already exists in code comments + §17; fix = exclude `.meta` from key (or HIT on prev snapshot when meta-stripped diff is empty). Risk ≈ 0. |
| `fallback-contract-or-delete` (modified non-script file) | (a)/(b) by ext | 0 | Depends on extension (config vs asset). Keep conservative; enumerate exts if ever observed. |
| `fallback-assembly-changed` (contract normalized-text changed) | (a) for referenced members; **(b)** for unreferenced ones | 0 live; sandbox §16 ×1 | Contract defaults/types are embedded into consumer graphs at compile time (comment ll.418-422), so a changed default genuinely invalidates its consumers — but only its consumers. Current gate is file-level: any semantic contract edit blocks all merge. Relaxation (M3, §3.3): member-level contract diff + persisted consumer-reference index; stub-iso exactly the referencing consumers. Proof obligation is index completeness (a missed consumer serves a stale embedded default — silent wrong output, the worst failure class here). |
| `fallback-special-mode` (`-m/-k/-beta/-c`) | (a) | 0 | Different compile modes; keep full. |
| `fallback-manifest-load`, `fallback-changed-not-in-prev-manifest` | (b) | 0 | "Changed file absent from prev manifest" is semantically an add (or rename target). Treat via added-`.fcg` path (already implemented for true adds, §17) instead of full. Proof: same as added-file handling + manifest entry creation (exists ll.1272+). |
| `fallback-isolated-failed` (iso/stub exit≠0) | (a) if error in changed file; (b) if stub-generator artifact | 0 live as final verdict | If the changed file has a real syntax error, full compile fails identically (correct propagation, §15 K2) — the waste is isoSec spent before failure. If error is in a stubbed dependency (generator weakness: async/out-param/enum-return cases probed §13/§17), full-iso fallback already retries. Keep; improve stubgen coverage opportunistically. |
| `fallback-enum-index` (duplicate enum names) | (b) | 0 | Name-index ambiguity → pairing by ordinal+item-set instead of name alone. Proof: enum item sets equal as sets. |
| `fallback-blob-missing` | (a) investigate | 0 | Structural anomaly; keep full until reproduced. |
| `fallback-interface-changed` (member add/remove/rename in existing graph; `interfaceSetsEqual` exact-set equality, `merge.go` l.839) | **(b) — main conservative bucket** | 1 live; sandbox B2/B4, §15 K1 | Member IDs are `path:line:col`-normalised to `path` (`normMemberID`), i.e. name/path-addressed, not ordinal — adding a member does **not** shift existing member IDs (contrast ordinal ID spaces). Existing paired-walk already compares members individually. Relaxation (M2, §3.2): superset check (prev ⊆ iso) + append-allocate prev-space IDs for new members only + assembly TypeMap entries, mirroring added-graph seeding ll.958-1068. Proof: new-member ID collision-freedom in prev space; unchanged members canonically equal; no other graph references the new member (true by definition of "new", but must be checked against the reference index for the **removal** direction — removal is (a) unless unreferenced). |
| `fallback-unknown-field` | (a) | 0 | Schema-less fields = compiler protocol drift; serving transformed blobs risks silent corruption. Keep full. |
| `fallback-conflicts` / `fallback-pair-unstable` / `fallback-pair-name-mismatch` | (b) | 0 live; sandbox §17 B3 (new call → pair-unstable), C3 (new local var → conflicts) | Paired walks match `SubCallerData`/`Params` **positionally**; inserting a call/local shifts positions → spurious conflict. Relaxation (M8 alignment pairing, §3.6): align iso/prev member/call sequences by canonical-form LCS (name+type+defparams already rendered by `canonFuncStr` in `stubshadow.go`) instead of position. Proof: alignment must be perfect-matching on the unchanged subsequence; any ambiguous alignment → keep fallback. |
| `fallback-enum-missing` / `fallback-enum-pair-mismatch` | (b) | 0 | Enum member add breaks name-pairing similarly; member-level enum diff (item-name pairing already used for added graphs ll.1038-1055) extends naturally. |
| `fallback-unmapped` (transform cannot map an ID) | (a) for genuinely new type with no prev counterpart **and** no name match; (b) when name match exists but space not seeded | 0 live final (seen in dev history §17 rtype −2 sentinel fix) | New declared types name-resolve (added-graph path proves it); compiler-generated logic types (both-unknown group, Phase 1: RollRarity/GetActivePrimary/GetActiveModal drift across generations) have no assembly definition and no stable name — genuinely append-unprovable today. Keep fallback for that subclass; seed-by-name for the rest. |
| `fallback-manifest-*` family (shape/entry-missing/scripts/items-changed/marshal/write) | mixed (b)/(a); write/marshal = (c) IO | 0 live | Added-graph manifest rewrite exists (ll.1272-1397); remaining strictness is mostly "unchanged graph's manifest entry changed" — investigate per-sub-verdict if observed. Marshal/write failures are transient IO (AV locks, §25 store-retry analogue) — retry-once pattern applies. |
| `fallback-stringcollection` (iso StringCollection ≠ prev) | (b) | 0 live; gate noted dormant in sandbox project (Phase 1) | Any new string literal in a changed file changes the pool → full. If the pool is a deduplicated set (append/mergeable), union+remap is provable. Needs a format probe on a project that emits the file; do not relax blind. |
| `fallback-egen-restore` / `merge-copy-out` / `merge-copy` / `write-blob` / `manifest-copy` | (c) | 0 final live | Transient IO/AV, cf. §25 store retry. Retry-once already pattern exists for store; extend to copy-out if observed. |
| `verdictLockTimeoutFallback` (240 s) | (c), fixed | 0 in current log era (lock waits inside ms pre-1.0.15, §47: 58-91 s spans) | 1.0.15 per-project locks + heartbeat + 60 s stale reclaim (§47) bounds this to same-project ≤60 s. Live `lockMs` on last 3 records: 1,1,2 ms. Closed. |
| `verdictHashIncomplete` (retry 3×700 ms then full, §40) | (c) | 0 (silent pre-1.0.8) | Editor writing Assets at open. Retry budget is the only lever; longer waits tax every cold open. Keep. |
| `store-failed` | (c) | 0 | AV-locked files; one 500 ms retry exists (§25). Closed enough. |

### 2.2 Editor-flow artifacts — the triple spawn (quantified)

Per §46, one UI save spawns the compiler **three times**: A = save-trigger, B = build-game, C = start-clients. FE log lines do not label the trigger (searched: no `build-game`/`start-clients`/`save-trigger` strings adjacent to spawns), so trigger attribution comes from §46's narrated episodes cross-checked against shadow timestamps, plus spawn clustering in FE logs:

- Shadow (DigAPet key `65e88b0c`, 24 records): the A/B/C pattern is **9 nostore (A) + 9 baseline (B) + 6 HIT (C)**. Episodes detected nostore→baseline-adjacent = 8. Every DigAPet baseline in the log is a §46 B-spawn, not a first-ever compile. Wrapper cost per UI save ≈ nostore median 60.6 s (incl. waits) + baseline median 29.0 s ≈ **89 s**, vs ~1 s if A could serve and B/C HIT. Observed-sample waste vs ideal-HIT: Σ nostore ms 524 s + ~8×29 s ≈ **~750 s in this log alone** (DigAPet portion).
- FE logs 2026-12-11 (all projects/sessions): 162 spawns. Clustering spawns by ≤90 s inter-spawn gap (one user action: save and/or Run): 88 clusters, **18 clusters with ≥3 spawns covering 70 spawns (52 spawns beyond the first in each such cluster)**; at ≤60 s: 11 clusters ≥3 (45 spawns). Chains by exit→next-spawn <10 s: only 4 triples + 23 doubles — because B/C follow editor packaging work, not just compile exit (§40: build-game packaging blocks editorview 16:16:37-16:17:05). Clustering thresholds are heuristics, stated honestly: they bound the artifact at **~32-43% of all spawns are follow-up spawns within one user action**.
- Why A cannot currently serve: at A-entry the editor has deleted/rewritten `EditorGenSymbol.json` (it is compiler **output** via `-s`, regenerated after our exit), so `symbolBad=true` blocks HIT (`hit:symbol-bad`) and merge (`merge:symbol-bad-current`) before any content comparison. Post-compile waits fail by construction (§46: symbol completes ~1 s **after** our exit, because the editor thread that writes it was blocked on us). This is the textbook (c): the producer of the gated file is serialized behind the consumer.
- 1.0.14 mitigation status: A now **stores** its full-compile snapshot flagged bad (record 68: `full-stored`, `symbolBadAtStore=true`, 17:13:24, PVZ) so B can HIT same-session via `snapSymbolServeOK`. Expected steady state (§46): UI save = 1 full (~25-40 s) + HIT + HIT. Still 1 full per UI save where reg3-HIT would need 0 — the residual is exactly M1 below. Note records 69-70 (17:13:53, 17:14:57, PVZ) are still `gate-blocked` reggate fulls after a stored snapshot — reggate, not bad-symbol, so M1 must also address the path-set half of RegHash (§2.1) to reach HIT-on-A.

---

## 3. v2 design — "rebuild only what changed"

Design constraint from Ghidra/Phase-1: the compiler cannot be made deterministic or parallel internally (single-threaded; map-iteration ID allocation varies per generation; 68-75% of output files byte-differ between identical-source generations). **All v2 verification is therefore canonical** (name-space graph equality via `canonGraphStr`, manifest structural fields that Phase 1 proved generation-stable: `ElementEnumValueIDs`, `ForceExportScripts`, `GraphID2Path`, `ModuleDepend`) **never byte equality.** Existing assets to reuse: `canonGraphStr`/`canonFuncStr` (stubshadow.go, already the shadow oracle §13), paired-walk gates, added-graph seeding (serve.go ll.958-1068), name-based remap spaces (sigtype/vartype/defparam/rtype/event/prop/enum).

### 3.1 M1 — Symbol-free serve path for spawn A (split RegHash, missing-symbol tolerance) [targets cold path #1]

**Mechanism.** Decompose reg3 into two independently-computable hashes stored in snapshot meta: `RegPathHash` (sorted registrable path set — always computable, no editorGen read) and `RegSymbolHash` (sha256 of suffix-normalized `EditorGenSymbol.json` — may be missing). Gate logic:

- HIT/merge allowed when `RegPathHash` matches **and** (symbol present with matching hash **or** symbol absent/bad **and** `egenFingerprint` (`.fcc` set) matches **and** path set unchanged). The `.fcc` fingerprint is exactly "same library generation", which is the part the symbol file's absence cannot fake.
- When serving symbol-free, log `symbolAbsentServe=true` (new shadow field) and remember the served snapshot key in a sidecar pending-validation file. The **next** spawn (B), by which time the editor has written the symbol, recomputes `RegSymbolHash`; if it differs from the snapshot's stored hash, the A-served snapshot is invalidated (deleted/flagged) so B full-compiles and re-baselines — worst case one stale serve is detected and self-heals next spawn, never persists.
- Rollout: shadow-mode first (log would-have-served + compare computed symbol hash when it lands), ≥1 week of DigAPet UI saves, zero would-have-served mismatches before enabling serve.

**Also drop the path-set half from the hard gate** once symbol present: per `reghash-finer.md` evidence the symbol is generated from registrations, so symbol-hash equality already implies registration equality; path-set mismatch with symbol-hash equality means "added a registrable file that registers nothing" → serve. Keep path-set in the symbol-absent branch only. This directly addresses records 69-70 (reggate fulls on PVZ after a stored snapshot).

**Proof obligations:** (i) editor regeneration of the symbol after spawn A produces content whose normalized hash equals the snapshot's whenever registrations didn't change — already evidenced (§44/45: 225,505-byte symbols identical modulo suffix across two UI saves); shadow-mode must re-prove it across ≥20 UI-save episodes incl. structural edits. (ii) No editor flow changes registrations **and** deletes the symbol in the same window without also changing path set or egen `.fcc` set — the two computable gates cover the add/remove-file and library cases; a pure in-place registration-content edit (component added to existing `.ui`) during A… — that edit **is** the §44 evidence case (symbol unchanged). Residual risk accepted only in shadow-validated form.

### 3.2 M2 — Member-append interface superset (targets cold path #4)

**Mechanism.** Replace `interfaceSetsEqual` exact-set equality with asymmetric checks:

- **Addition direction (prev ⊆ iso):** every prev member (by `normMemberID|name`) present in iso with canonically equal definition → unchanged members keep paired transforms; new members seeded like added-graph content (identity for small registry spaces per Phase-1 100% stability; name-based for rtype/event/prop/enum per serve.go ll.987-1055); assembly (`.fccb` TypeMap) gains entries for new members with **appended** prev-space IDs (max+1 per space, collision-checked against prev index); manifest/assembly rewrite reuses existing added-graph code paths.
- **Removal direction (iso ⊂ prev):** allowed only if the reference index (M5) proves zero references to the removed member from surviving graphs; otherwise keep `fallback-interface-changed`. Rename = remove+add: allowed only under same proof + name-change is recorded (callers referencing old name would have failed iso compile anyway if they reference it — the iso compile succeeding is itself evidence no surviving changed-graph references it; unchanged graphs are the risk, hence the index).

**Index-shift analysis (why append, specifically, is feasible here):**

| ID space | Phase-1 stability across generations (same source) | Append implication |
|---|---|---|
| VarDef.TypeID (1..379 small registry) | 8124/8124 (100%) | Existing IDs never shift; new member's types identity-seed. |
| DefParam Type/OutType, Func.Type (call sites) | 12606/12606 (100%) | Same. |
| ReturnType small (<100000) | 6783/6783 (100%) | Same. |
| ReturnType custom (≥100000) | 5805/5823 (99.69%) — drifts only for 6 functions / 3 compiler-generated logic types with no assembly definition | Name-resolvable for declared types; the 3 logic types are the known hard subclass → keep fallback when a new member's signature touches an unresolved ≥100000 type. |
| Rule.EventType at custom events | 729/840 graphs (86.79%) | Event IDs name-resolve via `eventIndexByID`; seeded by name for adds (existing code ll.1016-1026). |
| Member IDs (`path:line:col` → normalised) | path-addressed, not ordinal | **Insertion does not renumber existing members** — this is what makes superset-append sound where ordinal systems would shift everything. Line/col churn from editing the file is stripped by `normMemberID`. |
| GraphIDs / manifest `GraphID2Path` | generation-stable set (Phase 1) | Added graphs already handled; member-append does not touch graph set. |

**Proof obligations:** append-ID allocation must be recorded in snapshot meta (next-free per space) so successive appends don't collide; canonical equality of every unchanged member (paired walk already enforces per-member); assembly entry format validated by the same manifest-shape gates that already guard added graphs.

### 3.3 M3 — Finer contract-change scoping (member-level vs graph-level) [targets cold path #5]

Current contract gate (§16/§2.1): normalized-text hash per `.fcc/.fcgt` file — any semantic edit (even to an unreferenced member) → `fallback-assembly-changed` → full. v2:

1. **Contract diff at member granularity:** parse old/new `.fcc` (stubgen already parses signatures: `parseOutParams`, `returnTypeOf`, member enumeration in `makeStubGen`) → changed-member set ΔC (signature changes, default-value changes, added/removed members each classified).
2. **Consumer discovery via persisted reference index (M5):** for each contract member, the set of graphs whose compiled blob embeds/references it. Two independent index sources, unioned for safety: (a) source-text reference scan (member name in consumer `.fcg` outside comments — stubgen's `stripComments` exists), (b) compiled-blob evidence (type/default values present in consumer graph protobuf).
3. **Scoped recompile:** if ΔC references = ∅ → serve merge with snapshot contract assembly kept (contract file itself is not part of compiled output served to game; only its embedded effects are). If references non-empty → stub-iso exactly those consumer graphs (+ changed `.fcg`s) and transform; the contract assembly blob is regenerated by the iso compile and adopted wholesale (new contract assembly is a single `.fccb`, replace like an added graph).
4. Any ΔC element the parser cannot classify (macros, conditional members) → keep current file-level fallback. Fail-closed per member.

**Proof obligation (the hard one):** index completeness. A missed consumer serves a stale embedded default — silent semantic corruption, worse than a full compile. Mitigations: dual-source index (above); shadow-mode validation — for one release, when ΔC non-empty, also stub-iso **all** direct consumers and compare canonical forms against the index-selected subset; log divergences; enable scoped serve only after zero-divergence runs. Note the stub-iso of a consumer already proves its canonical form against stubs of its dependencies, which is exactly the oracle needed.

### 3.4 M4 — Parallel isolated compiles for disjoint graph sets [speeds PASS path; converts no verdict by itself]

**Mechanism.** Partition the changed+closure set into connected components over the dep index (M5); run one stub-iso per component concurrently (bounded workers, e.g. 4; each compiler process ~1.4 GB peak WS per deep-dive bench, machine has ~32 GB), then merge each partition through existing `mergeFromIso` gates with a **shared** global ID-pair cross-check afterwards (conflicts across partitions must still be detected — today `globalPairs` in one walk catches them).

**Determinism verification (the crux).** Each partition iso is its own generation with its own map-iteration ID allocation — byte equality between partitions' outputs is meaningless. Verification per partition, reusing proven-stable invariants:

- `GraphID2Path`, `ModuleDepend`, `ElementEnumValueIDs`, `ForceExportScripts` equal between partition iso manifest (restricted to its graphs) and prev manifest — Phase-1 proved these generation-stable.
- Canonical graph equality for every changed graph: stub-iso canonical form == full-iso canonical form (the §13 shadow oracle `stubCanon`, already implemented in `runStubShadow`). For v2, run the §13 shadow check **once per partition in shadow mode for a release**, then drop to spot checks.
- Cross-partition space consistency: union of per-partition flat maps must be functional (no iso ID mapping to two prev IDs) — checked before any blob is written; conflict → whole merge falls back (existing behaviour).

**Honest gain bound:** stubSec is already 0.4-3.4 s at any closure (§13) and 5.1 s for a 15-file edit (§18). Parallel partitions save at most (sum − max) of partition stubSecs ≈ **2-4 s on multi-file edits, ~0 s on single-file edits**. It does **not** convert any cold verdict. It only earns its complexity if M2/M3 raise multi-file/member-edit PASS rates enough that merge wall-time dominates again. Defer until then (see §5 sequencing).

### 3.5 M5 — Per-graph dependency/reference index persisted in snapshot [foundation for M2/M3/M6; enables M4]

**Schema (new snapshot file `dep-index.json`, versioned):**

- Per graph (by prev-graph-ID): forward deps (already in manifest `ScriptDepend` — copy, don't recompute), **reverse dependents** (inverted at store time), per-member reference edges: contract-member → consumer graphs (M3), graph-member → referencing graphs (M2 removal proof), interface summary hash per graph (member set hash for fast superset checks).
- Store-time construction is free: at `storeSnapshot` we have the full compiled generation in hand; `genMaps`/`propNameIndex`/`eventIndexByID` already walk it. Index build cost is bounded by one pass over ~280 graphs / 290 files (~20 MB snapshot) — measure, expect <1 s; if more, build lazily on first v2 merge and cache.
- Version field; any schema/version mismatch → ignore index, current gates behave exactly as today (fail-closed).
- Size estimate: edges are sparse (Phase 2 closures: median small, hubs 188-227); JSON a few hundred KB worst case vs 19.7 MB snapshot (§26) — acceptable under existing 3-snapshot pruning.

**What it buys beyond M2/M3:** deletion tombstoning (below), added-contract safety (M3 ΔC=∅ check for new contracts), and closure computation without manifest re-parse (minor; closureBFS over 280 nodes is already trivial — do not oversell this).

### 3.6 Additional mechanisms (smaller, independent)

- **M6 — `.meta`-free cache key** (§2.1): exclude `.meta` from `fileHashes`/key, or HIT-prev when meta-stripped diff is empty. Converts `fallback-nochange` full (~29 s) → HIT (~0.9 s). Live n=0, sandbox-documented. Risk ≈ 0 (code comment + §17 already assert meta non-semantics for compiler output). **Do first — trivial.**
- **M7 (deletion tombstone, renumbered here as M6b in §4 table as "Deletion"):** on `fallback-added-deleted`, if dep-index proves zero references to deleted graph(s) from survivors and manifest pruning passes existing shape gates, serve with entries removed. Rename fast-path: delete+add with identical content hash → treat as add. Proof via M5 reverse index. Live n=0; sandbox cost 36.8 s/occurrence.
- **M8 — Alignment-based pairing** for `pair-unstable`/`pair-name-mismatch`/`conflicts`: replace positional `SubCallerData`/`Params` walks with LCS alignment over canonical member strings (`canonFuncStr` output), requiring a unique perfect alignment on unchanged subsequence; ambiguity → keep fallback. Sandbox §17 B3/C3 are the repro cases. Gain ~30 s per converted occurrence; risk is wrong-pairing → wrong remap, mitigated by post-transform canonical re-check of transformed graph vs iso canonical form (transformed blob canonicalised in prev space must equal iso canonical form — a check worth adding for **all** paths, see §3.7).
- **M9 — Registration length-change remap via codec re-encode** (§2.1): replace byte-replace with decode→replace-ID→re-encode for the (rare) length-mismatch case. Both HIT and merge paths. Proof: `hasUnknownFields` gate + canonical equality post-re-encode. Converts a cross-session full (~29 s) to remapped HIT (~1 s). Frequency low (suffix is fixed-width `substr(2,9)` in practice) but blast radius if editor minting changes is total (all cross-session HITs die).

### 3.7 Cross-cutting safety upgrade (recommended with any of M1-M3/M8)

After `transformGraph`, **canonicalise the transformed (prev-space) graph and compare to the iso graph's canonical form** (name-space). Today correctness rests on gate conjunction; a direct output-vs-input canonical equality is a strictly stronger, cheap oracle (canonicalisation of one graph is already paid in `runStubShadow`). Any mismatch → existing fallback. This converts several "proof by construction" obligations above into "proof by check", and is the recommended precondition for enabling M2/M3 serves.

---

## 4. Estimated gains and risks per mechanism

Baseline costs from §1.2/§13: full compile fullSec median ≈29 s (DigAPet) to ~36 s (PVZ bench-like), HIT ≈0.85 s, stub-merge wall ≈3-10 s. "Saving/occurrence" = cold cost avoided minus incremental cost incurred.

| ID | Mechanism | Converts (verdict →) | Saving / occurrence | Observed frequency (live / sandbox) | Sample-observed total saving | Risk | Main risk mitigation |
|---|---|---|---:|---|---:|---|---|
| M1 | Symbol-free serve + split RegHash (path-set advisory when symbol present) | full-nostore + B-baseline + reggate-fulls → HIT/PASS | ~89 s per UI-save episode (60.6 nostore wait-inflated ms + 29.0 baseline; compiler-only ≈ 54+29) | 10+9 / §42-46 episodes ×4 narrated | **~750 s in this 70-record log**; recurrent daily for UI-heavy users | **Medium** — one stale serve = prefab-registration breakage class (§19) | Shadow-mode would-have-served ≥20 episodes; post-hoc symbol-hash invalidation of A-served snapshot; path-set+egen-fp gates remain |
| M2 | Member-append superset interface | fallback-interface-changed → PASS | ~28-32 s (full 35 s → stub wall ~3-7 s; also saves wasted stubSec 2.9-5.3 s on the failing attempt) | 1 live / B2,B4,K1 ×3 | ~30 s live-sample (n=1); real frequency is every member-add edit — unmeasured live because Dec-11 log is UI-save-heavy | Medium-high — prev-space ID allocation bugs corrupt assembly silently | Append-only allocation recorded in meta; §3.7 canonical output check; removal direction gated by M5 index |
| M3 | Member-level contract scoping + consumer index | fallback-assembly-changed → PASS (scoped) | ~25-30 s for unreferenced-member edits; less when many consumers (still stub-bounded ~3-7 s) | 0 live / §16 ×1 | n/a live; contract edits are routine in liveops-style work (§16 context) | **High if index incomplete** — stale embedded defaults are silent | Dual-source index; shadow-validate subset vs all-consumers canonical forms before enabling; fail-closed on unclassifiable ΔC |
| M4 | Parallel partition iso compiles | (speeds PASS only) | 0-4 s per multi-file merge (15-file: 5.1 s stubSec sequential → ~2 s parallel est.) | 0 / §18 ×1 pattern | ~3 s on the one observed multi-file case | Medium — cross-partition ID-space conflicts; determinism verification complexity | §3.4 manifest-stable-fields + canonical checks; shared global-pair cross-check; defer until M2/M3 land |
| M5 | Persisted dep/reference index | (enables M2/M3/deletion; no direct saving) | — | — | — | Low — versioned, fail-closed to current behaviour | Schema versioning; rebuild-on-mismatch; store-time build cost measured |
| M6 | `.meta`-free key / meta-only HIT | fallback-nochange → HIT | ~28 s | 0 / mechanism in code §17 | 0 observed; prevents a whole class of spurious baselines (every meta touch currently forces new key) | **≈0** | Existing code already asserts meta non-semantics for merge diff; extend same assertion to key |
| M6b | Deletion tombstone (+rename pairing) | fallback-added-deleted → PASS | ~33 s (36.8 full → ~3-7 s) | 0 / N3,N7b ×2 | 0 live-sample; renames are common in refactors | Medium — missed inbound reference = broken graph at load | M5 reverse-index proof + manifest shape gates (existing) + §3.7 check |
| M8 | Alignment-based pairing | pair-unstable/name-mismatch/conflicts → PASS | ~30 s | 0 live final / B3,C3 ×2 sandbox | 0 live-sample | Medium — mis-alignment mis-remaps | Unique-alignment requirement; §3.7 canonical output check |
| M9 | Length-changing registration remap (codec re-encode) | registration-id-length full → HIT/PASS | ~28 s | 0 / §29 same-length only | 0; insurance value across all cross-session HITs (20/26 live HITs remapped) | Low-medium — re-encode must preserve unknown fields | `hasUnknownFields` gate; canonical equality; keep byte-replace fast path for equal length |

**Aggregate framing:** in the observed log, cold time is 1,090 s of 1,115 s measured. M1 alone addresses ~750 s of the observed sample (and the pattern recurs every UI save, every day, for DigAPet-class projects). M2/M3/M8/M6b address zero observed-live seconds in this particular log (frequency 0-1) but target the **script-edit workflow the log barely samples** — sandbox matrices show each converting a ~35 s full into a ~3-7 s PASS, i.e. ~30 s per occurrence in normal development. M6 is free. M4 is a ≤4 s/pass optimisation that should not precede correctness mechanisms. M5/M9 are foundations/insurance.

**What not to do (evidence-backed):** parallelising inside the compiler (single-threaded by construction, Ghidra §4 + §23 GOMAXPROCS bench); env tuning GOGC/GOMAXPROCS (§23: noise or harmful); byte-identity determinism chasing (structural map iteration, Ghidra §2); closure caps (removed §18 — stubSec is closure-independent); `StringCollection` relaxation without a format probe on an emitting project (§2.1).

---

## 5. Risks, sequencing, and verification protocol

**Sequencing recommendation:**

1. **M6 (.meta-free key)** — trivial, zero-risk, do with next wrapper release.
2. **§3.7 canonical output check** — add in shadow-logging mode first (record would-be mismatches; expect zero), then enforce. This is the safety substrate for everything after.
3. **M1 shadow-mode** — log would-have-served decisions on every `symbolBad`/`reggate`-path spawn; collect ≥20 UI-save episodes; enable serve only with the post-hoc invalidation sidecar. Biggest observed saving (~750 s/sample-day on DigAPet pattern).
4. **M5 dep-index (shadow build, unused)** — build at store time, log size/build-ms, validate against manifest-derived closures for one release.
5. **M2 member-append** — sandbox matrix first (extend §17 probes: append member + caller in same edit, append enum-typed member, append to hub graph with closure ≥188), then shadow, then serve.
6. **M3 contract scoping** — after M5 shadow-validated; subset-vs-all-consumers canonical comparison in shadow.
7. **M8 alignment pairing, M6b deletion** — sandbox repros exist (§17 B3/C3/N3); land behind §3.7 check.
8. **M9 length remap** — implement when convenient; test by synth-transforming suffix length in sandbox (shorten suffix by 1 char in copied egen, expect remapped HIT).
9. **M4 parallel partitions** — last; only if post-M2/M3 profiles show multi-file stubSec dominating merge wall-time.

**Verification protocol per mechanism (common):** (i) sandbox matrix in the §13/§17 style with dedicated cache dir, dedicated project copy — never live first; (ii) shadow-mode on live for a fixed episode count with would-have-served logging; (iii) enable serve behind env flag (`FCC_<MECH>=0` kill-switch, following `FCC_STUB_SERVE` precedent); (iv) rollback is flag-off → current gates, no snapshot-format migration required except M5 (versioned, ignored if stale).

**Residual risks that remain even after all mechanisms:** compiler binary updates invalidating small-registry stability assumptions (Phase-1 invariants are per-binary measurements); compiler-generated logic types (the 6 drifting functions) stay fallback-bound by design; editor flows that mutate Assets **during** a spawn (hash-incomplete class) remain timing-bound; FE spawn→exit logging skew means editor-visible latency will always look worse than shadow `ms` — judge mechanisms by shadow `ms`/`fullSec`, not FE durations.

---

## Appendix A — Cold records in shadow-log (27 rows, for re-audit)

baseline-stored ×10 (keys: `65e88b0c` ×9 DigAPet B-spawns, `e78620ba` ×1 first-ever); full-nostore ×10 all `reason=bad-symbol` (`65e88b0c` ×9, `4509814c` ×1 at 17:02:24); gate-blocked ×5 (`hit:reggate,merge:reggate` ×4 PVZ 17:03:44/17:05:12/17:13:53/17:14:57 — note last two postdate the 1.0.14 bad-symbol fix, isolating reggate as their cause — plus `egen-fingerprint` ×1 PVZ 14:01:37 pre-1.0.5); fallback-interface-changed ×1 (PVZ 10:29:25, changed=`Server_DebugData.fcg`+`Server_UIDebugData.fcg`, closure 229, stubSec 5.3 s); full-stored ×1 (PVZ 17:13:24, `symbolBadAtStore=true`, the 1.0.14/1.0.15 mechanism working as designed).

## Appendix B — Method notes for reproduction

Shadow-log parsed as JSONL (70 lines at analysis; re-running the counts in §1 on the current file should reproduce them modulo records appended since). FE spawn clustering: spawn lines matched on `$ ` + `fccompile_external.exe`, timestamps `[2026-12-11 HH:MM:SS.mmm]` parsed to seconds; paired duration = spawn → next `fccompile exited` within 180 s (152/162 paired). Cluster windows stated per-table. Sandbox figures are quoted from `docs/measurements/PHASE1-2-MEASUREMENT.md` §§2,13-19,23 and `docs/audits/compiler-deep-dive.md` §2 (bench medians), not re-measured here (research-only task: no compilations were run).