"""Build a patched app.asar from specs/*.json -- v2 builder.

v2 = v1 builder (tools/build_asar.py) plus three safety nets that v1
cannot provide:

1. SEMANTIC-DUPLICATE SCAN (the point of v2).  v1 only asserts that each
   spec `find` occurs exactly `count` times in its target chunk.  The
   same source module is often shipped in several chunks under renamed
   locals (see docs/history/audits/v2-asar-loader.md section 2: e.g. module
   77677 `dc()` in common~GD vs editorview, packaging modules 14635 vs
   1370/21370), so an exact-string anchor can silently patch only one
   copy.  Before applying anything, this builder scans EVERY window JS
   leaf in stock (all `.js` leaves outside `node_modules/`) for
   additional candidate sites of each replacement and reports a
   per-replacement disposition:

     unique                      literals/exact anchor found only in the
                                 target chunk (or heuristic has no signal)
     patched-target              literals/exact anchor also occur in other
                                 chunk(s), but every such chunk is itself
                                 the target of a selected replacement that
                                 shares that literal / exact find string
     duplicate-found-unpatched   WARN: some other chunk contains a
                                 candidate site that no selected
                                 replacement covers (chunk list + context
                                 snippet printed)

   Heuristic (per replacement `find`):
     * Extract quoted string literals with length >= --min-lit-len
       (default 8).  Single/double-quoted literals contribute their raw
       inner text (escapes preserved, so the substring search matches
       the JS source representation).  Backtick template literals are
       split on `${...}` interpolations and each static segment of
       length >= min is a literal -- this is what catches the
       `image merge: invalid canvas size ${o}x${u}` (GD) vs `${o}x${d}`
       (editorview) renamed-local copy.
     * A literal is "distinctive" when it occurs in at most
       --dup-max-chunks (default 6) window chunks.  More frequent
       literals (`Material`, `packages`, `UpdateResourceByData`,
       `.~@FFFUB`) are generic vocabulary shared by unrelated code and
       are reported as generic-only, never sufficient alone.
     * A chunk is a candidate site when it contains >= 1 distinctive
       literal of the replacement and either the replacement has only
       one distinctive literal, or the chunk contains >= 2 of them.
     * Supplementary signal: chunks containing the exact `find` string
       verbatim are always candidates (catches replacements whose find
       has no usable literal, e.g. the HandleLogMsg pair).
     * Coverage = another selected replacement targets that chunk and
       shares a distinctive literal matched there, or targets it with
       the identical exact `find`.  Coverage is a literal-level notion,
       NOT proof of semantic equivalence -- candidate context snippets
       are printed so a human can disposition false positives.
   Known blind spots (by construction): copies whose find contains no
   distinctive literal and whose exact anchor differs by renamed locals
   are invisible to this scan (e.g. log-noise `console.userLogWarning=`
   assignment in common~LP, `zipContentData` in editorview -- see the
   audit doc above).  `--strict-dupes` makes unpatched candidates a
   hard build failure (exit 2); without it they are warnings only.

2. ATOMIC OUTPUT.  The candidate asar is written to a temp file in the
   destination directory, re-parsed and verified from disk (leaf count
   equals stock, every leaf matches stock or the patched bytes,
   `node --check` on every patched `.js` leaf unless
   --no-syntax-check), fsynced, and only then `os.replace()`d over the
   destination.  A failed verify leaves any previous good output
   intact (v1 writes in place before verifying).

3. ACTIVE-SET GUARD.  The active (selected) spec list is always
   printed.  Spec ids on the deny-list (ADR-004 rejected cache-server
   variants, in particular `cache-server-v2`) are REFUSED if they would
   be applied: exclude them (`--exclude cache-server-v2`, the
   production final12 set) or pass --allow-rejected (loud warning) to
   override deliberately.  Today `cache-server-v2.spec.json` still sits
   in specs/, so a bare default run fails safe instead of silently
   adding the rejected spec (v1 behaviour).

Reuse: spec loading, base-asar candidates and the whole asar
byte-format come from the existing toolchain by import
(`tools/build_asar.py: load_specs/BASE_CANDIDATES/REPO/fail` and
`tools/lib/asar_io.py: parse_asar/build_asar/extract_blobs/
apply_text_replacements/...`).  The cumulative application loop and
output bytes for the same selection are
identical to the retired v1 builder's because the same lib builds them
(parity-verified byte-for-byte, SHA256 6add9c03... on the full spec set).

Usage:
  python tools/build_asar.py --dry-run --exclude cache-server-v2 \
      [--base <stock app.asar>] [--strict-dupes]
  python tools/build_asar.py --exclude cache-server-v2 \
      --out out-spec2/app.spec.asar [--base <stock app.asar>]
  python tools/build_asar.py --list

Exit codes: 0 ok, 1 build/validation failure, 2 (--strict-dupes only)
unpatched semantic-duplicate candidates found.
"""

import argparse
import hashlib
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile

sys.stdout.reconfigure(encoding="utf-8", errors="replace")

TOOLS_DIR = pathlib.Path(__file__).resolve().parent
REPO = TOOLS_DIR.parent
# Allow "python tools/build_asar.py" from any cwd and importing
# build_asar (which itself imports lib.asar_io) from this directory.
if str(TOOLS_DIR) not in sys.path:
    sys.path.insert(0, str(TOOLS_DIR))

from lib.asar_io import (  # noqa: E402
    apply_text_replacements,
    build_asar,
    data_base,
    extract_blobs,
    leaf_order,
    parse_asar,
)


def fail(msg):
    """Print an error message and exit with code 1."""
    raise SystemExit("ERROR: " + msg)


def _base_candidates():
    """Stock app.asar probe paths (no hardcoded user profile).

    Order: $CRAFTLAND_STOCK_ASAR, $CRAFTLAND_STUDIO_DIR/resources/
    app.asar.stock-d3105967, the same .stock-* pinned name under the
    default %LOCALAPPDATA% install, then the live app.asar.
    """
    import os

    out = []
    env = os.environ.get("CRAFTLAND_STOCK_ASAR")
    if env:
        out.append(pathlib.Path(env))
    studio = os.environ.get("CRAFTLAND_STUDIO_DIR")
    if studio:
        out.append(pathlib.Path(studio) / "resources" / "app.asar.stock-d3105967")
    local = os.environ.get("LOCALAPPDATA", "")
    res = pathlib.Path(local) / "Programs" / "Craftland Studio" / "resources"
    out.append(res / "app.asar.stock-d3105967")
    out.append(res / "app.asar")
    return out


BASE_CANDIDATES = _base_candidates()


def load_specs(specs_dir):
    """Load and lightly validate every spec JSON in a directory."""
    import json

    if not specs_dir.is_dir():
        fail(f"specs dir not found: {specs_dir}")
    specs = []
    seen = {}
    for path in sorted(specs_dir.glob("*.json")):
        try:
            spec = json.loads(path.read_text(encoding="utf-8"))
        except Exception as e:
            fail(f"{path}: invalid JSON: {e}")
        sid = spec.get("id")
        if not sid:
            fail(f"{path}: missing 'id'")
        if sid in seen:
            fail(f"duplicate spec id '{sid}' in {seen[sid]} and {path}")
        seen[sid] = path
        files = spec.get("files")
        if not isinstance(files, list) or not files:
            fail(f"{path}: 'files' must be a non-empty list")
        for entry in files:
            if not entry.get("path"):
                fail(f"{path}: file entry missing 'path'")
            has_repl = "replacements" in entry
            has_file = "replace_file" in entry
            if has_repl == has_file:
                fail(
                    f"{path}: {entry.get('path')}: give exactly one of 'replacements' / 'replace_file'"
                )
            if has_repl and not entry["replacements"]:
                fail(f"{path}: {entry.get('path')}: empty 'replacements'")
        spec["_file"] = str(path)
        specs.append(spec)
    if not specs:
        fail(f"no *.json specs found in {specs_dir}")
    return specs


# ADR-004 rejected cache-server variants.  `cache-server-v2` additionally
# still lives in specs/ root (see audit doc section 0), so without the
# deny-list + --exclude a default build would silently re-add it.
DENY_LIST = {
    "cache-server-v2",
    "cache-server",
    "cache-ram",
    "cache-headers",
    "cache-diagnostic",
    "server-tuning",
}

DEFAULT_MIN_LIT_LEN = 8
DEFAULT_DUP_MAX_CHUNKS = 6


# ---------------------------------------------------------------------------
# Semantic-duplicate scan
# ---------------------------------------------------------------------------


def extract_string_literals(find, min_len=DEFAULT_MIN_LIT_LEN):
    """Quoted literals of length >= min_len inside a JS fragment.

    Scanner tracks ', " and ` quotes honouring backslash escapes.
    Regular strings contribute their raw inner text (escapes preserved:
    chunk texts are JS source in the same representation, so substring
    search works verbatim).  Template literals are split on `${...}`
    interpolations; each static segment >= min_len is a literal, which
    is what makes renamed-local template copies match.  Regex literals
    are not understood (a quote inside a regex in `find` can confuse
    the scan) -- acceptable for the anchor fragments in specs/, noted
    here so nobody trusts the scan as a parser.
    """
    out = []
    seen = set()
    i, n = 0, len(find)
    while i < n:
        c = find[i]
        if c in ("'", '"', "`"):
            q = c
            j = i + 1
            buf = []
            while j < n:
                ch = find[j]
                if ch == "\\" and j + 1 < n:
                    buf.append(find[j : j + 2])
                    j += 2
                    continue
                if ch == q:
                    break
                buf.append(ch)
                j += 1
            inner = "".join(buf)
            cands = re.split(r"\$\{[^}]*\}", inner) if q == "`" else [inner]
            for part in cands:
                if len(part) >= min_len and part not in seen:
                    seen.add(part)
                    out.append(part)
            i = j + 1
        else:
            i += 1
    return out


def is_window_js(path):
    """Window JS leaves: every `.js` leaf outside node_modules/ (55 in stock)."""
    return path.endswith(".js") and not path.startswith("node_modules/")


def _context_snippet(text, needle, before=60, after=60, limit=180):
    """Whitespace-collapsed +/- context around the first hit of needle."""
    off = text.find(needle)
    if off < 0:
        return f"offset=-1 (needle {needle[:40]!r} not found)"
    s = text[max(0, off - before) : off + len(needle) + after]
    s = re.sub(r"\s+", " ", s).strip()
    if len(s) > limit:
        s = s[:limit] + "..."
    return f"offset={off} context=...{s}..."


def scan_duplicates(selected, window_texts, min_len, max_chunks):
    """Scan stock window JS for semantic-duplicate candidates.

    Returns (results, replace_file_records).  Each result is a dict with
    spec_id/path/index/find/expected_count/raw_literals/distinctive_literals/
    generic_literals/target_literal_counts/disposition/reason/candidates.
    A candidate is {chunk, matched_literals, exact, covered_by, evidence}.
    `selected` is the v1 spec list (already filtered by --only/--exclude).
    """
    records = []
    replace_file_records = []
    for spec in selected:
        sid = spec["id"]
        for entry in spec["files"]:
            path = entry["path"]
            if "replace_file" in entry:
                replace_file_records.append({"spec_id": sid, "path": path})
                continue
            for idx, r in enumerate(entry["replacements"]):
                records.append(
                    {
                        "spec_id": sid,
                        "path": path,
                        "index": idx,
                        "find": r["find"],
                        "expected_count": int(r.get("count", 1)),
                        "raw_literals": extract_string_literals(r["find"], min_len),
                    }
                )

    # literal -> set of window chunks containing it (stock texts).
    lit_chunks = {}
    for rec in records:
        for lit in rec["raw_literals"]:
            if lit not in lit_chunks:
                lit_chunks[lit] = {p for p, t in window_texts.items() if lit in t}
    for rec in records:
        rec["distinctive_literals"] = [
            lit
            for lit in rec["raw_literals"]
            if 0 < len(lit_chunks.get(lit, ())) <= max_chunks
        ]
        rec["generic_literals"] = [
            lit
            for lit in rec["raw_literals"]
            if len(lit_chunks.get(lit, ())) > max_chunks
        ]

    # Coverage maps over distinctive literals and exact find strings.
    lit_targets = {}  # lit -> {(path, spec_id, index)}
    exact_targets = {}  # find -> {(path, spec_id, index)}
    for rec in records:
        key = (rec["path"], rec["spec_id"], rec["index"])
        for lit in rec["distinctive_literals"]:
            lit_targets.setdefault(lit, set()).add(key)
        exact_targets.setdefault(rec["find"], set()).add(key)

    results = []
    for rec in records:
        target = rec["path"]
        distinctive = rec["distinctive_literals"]
        candidates = []
        for chunk, text in sorted(window_texts.items()):
            if chunk == target:
                continue
            matched = [lit for lit in distinctive if lit in text]
            exact = rec["find"] in text
            if exact:
                is_candidate = True
            elif not matched:
                is_candidate = False
            elif len(distinctive) <= 1 or len(matched) >= 2:
                is_candidate = True
            else:
                is_candidate = False
            if not is_candidate:
                continue
            self_key = (target, rec["spec_id"], rec["index"])
            covered_by = set()
            for lit in matched:
                for key in lit_targets.get(lit, ()):
                    if key[0] == chunk and key != self_key:
                        covered_by.add(f"{key[1]}#{key[2]}")
            if exact:
                for key in exact_targets.get(rec["find"], ()):
                    if key[0] == chunk and key != self_key:
                        covered_by.add(f"{key[1]}#{key[2]} (exact)")
            needle = matched[0] if matched else rec["find"][:60]
            candidates.append(
                {
                    "chunk": chunk,
                    "matched_literals": matched,
                    "exact": exact,
                    "covered_by": sorted(covered_by),
                    "evidence": _context_snippet(text, needle),
                }
            )

        uncovered = [c for c in candidates if not c["covered_by"]]
        if uncovered:
            disposition = "duplicate-found-unpatched"
            reason = "uncovered candidate chunk(s)"
        elif candidates:
            disposition = "patched-target"
            reason = "every candidate chunk covered by a sharing replacement"
        else:
            disposition = "unique"
            if not rec["raw_literals"]:
                reason = "no quoted literals >= min length in find (no signal)"
            elif not distinctive:
                reason = "only generic literals (in > max_chunks chunks)"
            else:
                reason = "distinctive literals only in target chunk"
        target_text = window_texts.get(target, "")
        results.append(
            {
                **rec,
                "disposition": disposition,
                "reason": reason,
                "candidates": candidates,
                "target_literal_counts": {
                    lit: target_text.count(lit) for lit in rec["raw_literals"]
                },
            }
        )
    return results, replace_file_records


def print_duplicate_report(
    results, replace_file_records, n_window, min_len, max_chunks
):
    """Print the duplicate scan report; return the # of unpatched records."""
    counts = {"unique": 0, "patched-target": 0, "duplicate-found-unpatched": 0}
    for r in results:
        counts[r["disposition"]] = counts.get(r["disposition"], 0) + 1
    unpatched = [r for r in results if r["disposition"] == "duplicate-found-unpatched"]

    print(
        f"duplicate scan: {len(results)} replacement(s) over {n_window} window JS leaves "
        f"(min-lit-len={min_len}, distinctive=literal in <={max_chunks} chunks)"
    )
    print(
        "  dispositions: unique = literals/exact anchor only in target chunk; "
        "patched-target = also in other chunk(s) but every one is patched by a "
        "sharing replacement; duplicate-found-unpatched = WARN, uncovered candidate(s)"
    )
    print(
        f"  summary: unique={counts.get('unique', 0)} "
        f"patched-target={counts.get('patched-target', 0)} "
        f"duplicate-found-unpatched={counts.get('duplicate-found-unpatched', 0)} "
        f"replace_file-skipped={len(replace_file_records)}"
    )

    for r in unpatched:
        print(
            f"WARN DUPLICATE-FOUND-UNPATCHED [{r['spec_id']}] {r['path']}#{r['index']} "
            f"count={r['expected_count']} distinctive_literals={r['distinctive_literals']!r}"
        )
        print(f"    find[:110]={r['find'][:110]!r}")
        for c in r["candidates"]:
            tag = (
                "covered_by=" + ",".join(c["covered_by"])
                if c["covered_by"]
                else "UNPATCHED"
            )
            print(
                f"    candidate {c['chunk']} matched={c['matched_literals']!r} "
                f"exact={c['exact']} {tag}"
            )
            print(f"      {c['evidence']}")

    print("per-replacement dispositions:")
    for r in results:
        cand = (
            ", ".join(
                f"{c['chunk']}[{'covered:' + ','.join(c['covered_by']) if c['covered_by'] else 'UNPATCHED'}]"
                for c in r["candidates"]
            )
            or "-"
        )
        print(
            f"  [{r['spec_id']}] {r['path']}#{r['index']} {r['disposition']} "
            f"({r['reason']}) lits={r['raw_literals']!r} other_chunks={cand}"
        )
    for rf in replace_file_records:
        print(f"  [{rf['spec_id']}] {rf['path']} skip:replace_file (no find scan)")
    return len(unpatched)


# ---------------------------------------------------------------------------
# Patch application (mirrors build_asar.py:main; see module docstring)
# ---------------------------------------------------------------------------


def apply_specs(selected, blobs):
    """Apply selected specs cumulatively in memory (v1 semantics).

    Returns (repls, patched_paths, per_spec) where per_spec is a list of
    (spec_id, n_files, n_replacement_entries, expected_occurrences).
    """
    repls = {}
    patched_paths = []
    per_spec = []
    for spec in selected:
        sid = spec["id"]
        n_entries = 0
        expected = 0
        for entry in spec["files"]:
            path = entry["path"]
            n_entries += len(entry.get("replacements", []))
            expected += sum(
                int(r.get("count", 1)) for r in entry.get("replacements", [])
            )
            if path not in blobs:
                fail(f"[{sid}] path not in stock asar: {path}")
            if "replace_file" in entry:
                rf = entry["replace_file"]
                source = pathlib.Path(rf["source"])
                if not source.is_absolute():
                    source = REPO / source
                if not source.exists():
                    fail(f"[{sid}] replace_file source not found: {source}")
                data = source.read_bytes()
                pin = rf.get("sha256", "")
                got = hashlib.sha256(data).hexdigest()
                if not pin:
                    fail(f"[{sid}] {path}: replace_file.sha256 pin missing")
                if got.lower() != pin.lower():
                    fail(
                        f"[{sid}] {path}: sha256 mismatch for {source}\n"
                        f"  expected {pin.lower()}\n  got      {got}"
                    )
                print(
                    f"[{sid}] replace_file {path} <- {rf['source']} "
                    f"({len(data)} bytes, sha256 {got[:16]}... OK)"
                )
                repls[path] = data
            else:
                src = repls[path] if path in repls else blobs[path]
                orig_len = len(src.decode("utf-8"))
                try:
                    new_data = apply_text_replacements(src, entry["replacements"])
                except ValueError as e:
                    fail(f"[{sid}] {path}: {e}")
                print(
                    f"[{sid}] patched {path}: {orig_len} -> "
                    f"{len(new_data.decode('utf-8'))} chars"
                )
                repls[path] = new_data
            if path not in patched_paths:
                patched_paths.append(path)
        per_spec.append((sid, len(spec["files"]), n_entries, expected))
    return repls, patched_paths, per_spec


def node_check(leaves_by_path, label):
    """`node --check` every .js leaf in leaves_by_path; fail on any error."""
    js_paths = [p for p in sorted(leaves_by_path) if p.endswith(".js")]
    if not js_paths:
        print(f"node --check ({label}): no JS leaves to check")
        return
    node = shutil.which("node")
    if node is None:
        fail(
            "node not found on PATH; cannot syntax-check patched leaves "
            "(pass --no-syntax-check to skip deliberately)"
        )
    failures = []
    with tempfile.TemporaryDirectory(prefix="asarv2-nodecheck-") as td:
        for i, p in enumerate(js_paths):
            fpath = pathlib.Path(td) / f"leaf{i}.js"
            fpath.write_bytes(leaves_by_path[p])
            proc = subprocess.run(
                [node, "--check", str(fpath)], capture_output=True, text=True
            )
            if proc.returncode != 0:
                failures.append((p, (proc.stderr or proc.stdout).strip()[:600]))
    if failures:
        for p, err in failures:
            print(f"NODE --CHECK FAILED {p}:\n{err}")
        fail(f"node --check failed for {len(failures)} patched leaf/leaves ({label})")
    print(f"node --check ({label}): {len(js_paths)} patched JS leaf/leaves OK")


def atomic_write_and_verify(
    out_path, out_bytes, repls, blobs, stock_leaf_count, syntax_check=True
):
    """Write to a same-dir temp file, verify from disk, then os.replace.

    Verification: leaf count equals stock, every leaf equals stock or
    patched bytes, `node --check` on patched leaves extracted from the
    temp file.  Any failure removes the temp file and leaves a previous
    destination untouched.
    """
    out_path.parent.mkdir(parents=True, exist_ok=True)
    fd, tmp_name = tempfile.mkstemp(
        dir=str(out_path.parent), prefix=f".{out_path.name}.tmp-", suffix=".partial"
    )
    tmp_path = pathlib.Path(tmp_name)
    try:
        with os.fdopen(fd, "wb") as f:
            f.write(out_bytes)
            f.flush()
            os.fsync(f.fileno())
        # Verify exactly what is on disk in the temp file.
        disk = tmp_path.read_bytes()
        try:
            _hdr2, leaves2 = parse_asar(disk)
            blobs2 = extract_blobs(disk, leaves2)
        except ValueError as e:
            fail(f"temp output does not reparse: {e}")
        if len(leaves2) != stock_leaf_count:
            fail(
                f"verify failed: leaf count {len(leaves2)} != stock {stock_leaf_count}"
            )
        mismatches = []
        for p in leaves2:
            want = repls[p] if p in repls else blobs[p]
            if blobs2[p] != want:
                mismatches.append(p)
        print(f"verify leaves: {len(leaves2)} mismatches: {len(mismatches)}")
        if mismatches:
            for p in mismatches[:10]:
                print("MISMATCH leaf:", p)
            fail("verification failed (temp file, destination untouched)")
        if syntax_check:
            node_check({p: blobs2[p] for p in repls}, "temp output")
        os.replace(tmp_path, out_path)
        tmp_path = None
        try:  # best-effort dir fsync (not available on every platform)
            dfd = os.open(str(out_path.parent), os.O_RDONLY)
            try:
                os.fsync(dfd)
            finally:
                os.close(dfd)
        except OSError:
            pass
    finally:
        if tmp_path is not None and tmp_path.exists():
            tmp_path.unlink()


def extract_patched(out_path, patched_paths, repls, extracted_dir_arg):
    """Extract patched leaves like v1 (after the atomic replace)."""
    extracted = (
        pathlib.Path(extracted_dir_arg)
        if extracted_dir_arg
        else out_path.parent / "extracted"
    )
    ex_resolved = extracted.resolve()
    out_resolved = out_path.resolve()
    if (
        ex_resolved == REPO.resolve()
        or ex_resolved == out_resolved
        or out_resolved.is_relative_to(ex_resolved)
    ):
        fail(f"refusing to use unsafe --extracted-dir: {extracted}")
    if ex_resolved.exists():
        shutil.rmtree(ex_resolved)
    for p in patched_paths:
        outp = ex_resolved / p
        outp.parent.mkdir(parents=True, exist_ok=True)
        outp.write_bytes(repls[p])
    print("extracted patched files to:", ex_resolved, f"({len(patched_paths)} files)")


# ---------------------------------------------------------------------------
# CLI
# ---------------------------------------------------------------------------


def main():
    """CLI entry: duplicate scan -> in-memory apply -> atomic write/verify."""
    ap = argparse.ArgumentParser(
        description="Build patched app.asar from specs/*.json (v2: semantic-"
        "duplicate scan, atomic output, deny-list guard)"
    )
    ap.add_argument(
        "--base",
        help="stock app.asar (default: app.asar.stock-d3105967, else installed app.asar)",
    )
    ap.add_argument(
        "--out",
        help="output asar path (default: out-spec2/app.spec.asar under asar-patches/)",
    )
    ap.add_argument(
        "--specs-dir",
        default=str(REPO / "specs"),
        help="directory holding *.spec.json files",
    )
    ap.add_argument(
        "--exclude",
        action="append",
        default=[],
        metavar="ID",
        help="exclude spec id (repeatable)",
    )
    ap.add_argument(
        "--only",
        action="append",
        default=[],
        metavar="ID",
        help="apply only this spec id (repeatable)",
    )
    ap.add_argument(
        "--extracted-dir",
        help="where patched files are extracted (default: <out>.parent/extracted; managed dir, cleared first)",
    )
    ap.add_argument(
        "--no-extract", action="store_true", help="do not extract patched files"
    )
    ap.add_argument(
        "--list",
        action="store_true",
        help="list specs (with deny-list markers) and exit",
    )
    ap.add_argument(
        "--dry-run",
        action="store_true",
        help="duplicate scan + in-memory apply + counts; writes no output asar",
    )
    ap.add_argument(
        "--strict-dupes",
        action="store_true",
        help="fail (exit 2) if any duplicate-found-unpatched candidate exists",
    )
    ap.add_argument(
        "--allow-rejected",
        action="store_true",
        help="override the deny-list (ADR-004 rejected specs); NOT recommended",
    )
    ap.add_argument(
        "--no-syntax-check",
        action="store_true",
        help="skip node --check on patched leaves",
    )
    ap.add_argument(
        "--min-lit-len",
        type=int,
        default=DEFAULT_MIN_LIT_LEN,
        metavar="N",
        help=f"minimum quoted-literal length for the duplicate scan (default {DEFAULT_MIN_LIT_LEN})",
    )
    ap.add_argument(
        "--dup-max-chunks",
        type=int,
        default=DEFAULT_DUP_MAX_CHUNKS,
        metavar="N",
        help=f"literal is distinctive when present in at most N window chunks (default {DEFAULT_DUP_MAX_CHUNKS})",
    )
    args = ap.parse_args()

    if args.min_lit_len < 1:
        fail("--min-lit-len must be >= 1")
    if args.dup_max_chunks < 1:
        fail("--dup-max-chunks must be >= 1")

    specs_dir = pathlib.Path(args.specs_dir)
    all_specs = load_specs(specs_dir)  # sorted glob, validation
    all_ids = [s["id"] for s in all_specs]

    if args.list:
        for s in all_specs:
            paths = ", ".join(f["path"] for f in s["files"])
            n_repl = sum(len(f.get("replacements", [])) for f in s["files"])
            mark = " DENY-LISTED" if s["id"] in DENY_LIST else ""
            print(
                f"{s['id']}\trisk={s.get('risk', '?')}\treplacements={n_repl}\t{paths}\t{mark}\t{s.get('title', '')}"
            )
        return 0

    for sid in args.exclude + args.only:
        if sid not in all_ids:
            fail(f"unknown spec id '{sid}' (known: {', '.join(all_ids)})")
    selected = all_specs
    if args.only:
        selected = [s for s in selected if s["id"] in args.only]
    if args.exclude:
        selected = [s for s in selected if s["id"] not in args.exclude]
    skipped = [sid for sid in all_ids if sid not in [s["id"] for s in selected]]

    print(
        f"active spec set: {len(selected)} spec(s) selected"
        + (" [DRY-RUN]" if args.dry_run else "")
    )
    for s in selected:
        mark = " DENY-LISTED" if s["id"] in DENY_LIST else ""
        print(f"  ACTIVE {s['id']}{mark}")
    if skipped:
        print("specs skipped/inactive:", ", ".join(skipped))

    denied = [s["id"] for s in selected if s["id"] in DENY_LIST]
    if denied and not args.allow_rejected:
        fail(
            f"refusing to build: deny-listed spec(s) would be applied: {', '.join(denied)} "
            f"(ADR-004 rejected cache-server variants). Exclude them, e.g. "
            f"--exclude cache-server-v2 (production final12 set), or pass "
            f"--allow-rejected to override deliberately."
        )
    if denied:
        print(
            f"WARNING: --allow-rejected: applying deny-listed spec(s) "
            f"{', '.join(denied)} despite ADR-004 rejection"
        )

    if args.base:
        base = pathlib.Path(args.base)
        if not base.exists():
            fail(f"--base not found: {base}")
    else:
        base = next((c for c in BASE_CANDIDATES if c.exists()), None)
        if base is None:
            fail("no stock app.asar found; pass --base <stock app.asar>")
    out_path = (
        pathlib.Path(args.out) if args.out else REPO / "out-spec2" / "app.spec.asar"
    )
    if out_path.resolve() == base.resolve():
        fail(f"--out must differ from --base (refusing to overwrite stock: {base})")
    print("base asar:", base)
    print(
        "output asar:",
        out_path,
        "(dry-run: nothing will be written)" if args.dry_run else "",
    )

    raw = base.read_bytes()
    try:
        hdr, leaves = parse_asar(raw)
    except ValueError as e:
        fail(str(e))
    order = leaf_order(leaves)
    blobs = extract_blobs(raw, leaves)
    print("stock leaves:", len(leaves), "data_base:", data_base(raw))

    unchanged = build_asar(hdr, order, blobs, {})
    print(
        "unchanged repack == stock:", unchanged == raw, len(unchanged), "vs", len(raw)
    )
    if unchanged != raw:
        fail("repacker does not reproduce stock byte-for-byte; aborting")

    # 1) Semantic-duplicate scan on STOCK texts, before any replacement.
    window_texts = {
        p: b.decode("utf-8", "replace") for p, b in blobs.items() if is_window_js(p)
    }
    results, replace_file_records = scan_duplicates(
        selected, window_texts, args.min_lit_len, args.dup_max_chunks
    )
    n_unpatched = print_duplicate_report(
        results,
        replace_file_records,
        len(window_texts),
        args.min_lit_len,
        args.dup_max_chunks,
    )
    if args.strict_dupes and n_unpatched:
        print(
            f"ERROR: --strict-dupes: {n_unpatched} replacement(s) have "
            f"duplicate-found-unpatched candidates (see report above); "
            f"refusing to build",
            file=sys.stderr,
        )
        return 2

    # 2) Apply in memory (cumulative, v1 semantics) -- also in dry-run, so
    #    anchor counts are validated without writing anything.
    repls, patched_paths, per_spec = apply_specs(selected, blobs)
    print("per-spec replacement counts:")
    for sid, n_files, n_entries, expected in per_spec:
        print(
            f"  {sid}: files={n_files} replacement_entries={n_entries} "
            f"expected_occurrences={expected}"
        )
    print(f"patched leaves ({len(patched_paths)}):")
    for p in patched_paths:
        print(f"  {p}")

    if args.dry_run:
        if not args.no_syntax_check:
            node_check(repls, "dry-run (in-memory)")
        print(
            f"DRY-RUN OK: no output written (--out {out_path} untouched; "
            f"exists={out_path.exists()})"
        )
        return 0

    # 3) Build bytes and atomically install via temp file + verify.
    out = build_asar(hdr, order, blobs, repls)
    print("out sha256:", hashlib.sha256(out).hexdigest())
    print("stock sha256:", hashlib.sha256(raw).hexdigest())
    atomic_write_and_verify(
        out_path, out, repls, blobs, len(leaves), syntax_check=not args.no_syntax_check
    )
    print("wrote", out_path, "size", len(out), "delta", len(out) - len(raw))

    if not args.no_extract:
        extract_patched(out_path, patched_paths, repls, args.extracted_dir)
    print("PATCH BUILD OK")
    return 0


if __name__ == "__main__":
    sys.exit(main())
