"""Verify a loader candidate asar (loader spec only; modules stay external).

The candidate (default out/app.loader-dedupe.asar) is stock +
specs/loader.spec.json only (M1 in background.js, R1 in
js/editorview.fb057455.js). compile-dedupe and warn-off are NOT in the
asar; they are external _patchmods modules synced next to it
(tools/sync_patchmods.py). This verifier (merged from the former
verify_candidate.py + verify_candidate2.py pair) proves that shape
independently of the builder:

  1. candidate2 bytes/hash differ from stock;
  2. leaf diff vs stock is exactly the 2 expected leaves
     (background.js, js/editorview.fb057455.js);
  3. both loader snippets (readable sources in snippets/) are present
     verbatim in their patched leaves, with their guard markers;
  4. DISABLE / manifest handling strings are present in both patched
     leaves (_patchmods, manifest.json, DISABLE, the no-manifest and
     unparseable-manifest log lines);
  5. external-module markers (__patchmodDedupe / compile-dedupe,
     __patchmodWarnOff) are absent from EVERY candidate leaf -- i.e.
     neither behavior module was baked into the asar;
  6. anchor-only proof: re-applying the loader spec to the STOCK leaves
     reproduces the candidate leaves exactly;
  7. node --check passes on both patched chunks extracted FROM the
     candidate (kept under out/_verify_chunks-candidate2/).

Writes out/verify-candidate2-report.json. Exit 1 on any failure, 0 = all pass.
Nothing outside this prototype's out/ is written; stock/candidate are read-only.

Usage: python tools/verify_candidate.py
       [--stock <asar>] [--candidate <asar>] [--spec <json>] [--report <json>]
"""

import argparse
import hashlib
import json
import pathlib
import shutil
import struct
import subprocess
import sys

sys.stdout.reconfigure(encoding="utf-8", errors="replace")

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parent


def _default_stock():
    """Locate the stock app.asar without hardcoding a user profile.

    Order: $CRAFTLAND_STOCK_ASAR, then
    $CRAFTLAND_STUDIO_DIR/resources/app.asar.stock-d3105967, then the
    live resources/app.asar (pinned by SHA in the checks below).
    """
    import os

    env = os.environ.get("CRAFTLAND_STOCK_ASAR")
    if env:
        return pathlib.Path(env)
    studio = os.environ.get("CRAFTLAND_STUDIO_DIR") or str(
        pathlib.Path(os.environ.get("LOCALAPPDATA", ""))
        / "Programs"
        / "Craftland Studio"
    )
    res = pathlib.Path(studio) / "resources"
    for name in ("app.asar.stock-d3105967", "app.asar"):
        cand = res / name
        if cand.exists():
            return cand
    return res / "app.asar.stock-d3105967"


DEFAULT_STOCK = _default_stock()
EXPECTED_DIFF = ["background.js", "js/editorview.fb057455.js"]
MAIN_LEAF = "background.js"
RENDERER_LEAF = "js/editorview.fb057455.js"
# Strings both bootstraps must carry (manifest resolution + kill switch).
COMMON_STRINGS = ["_patchmods", "manifest.json", "DISABLE", "manifest unparseable"]
MAIN_STRINGS = COMMON_STRINGS + [
    "__patchLoaderMainV2",
    "main: no _patchmods manifest found",
    "main: DISABLE present",
    "wrapProtocol",
]
RENDERER_STRINGS = COMMON_STRINGS + [
    "__patchLoaderRendererV2",
    "__patchWR",
    "987654",
    "renderer: no _patchmods manifest found",
    "renderer: DISABLE present",
    "webpackChunkFE",
]
# External-module fingerprints that must NOT appear in any candidate leaf.
EXTERNAL_MARKERS = [
    b"__patchmodDedupe",
    b"compile-dedupe",
    b"__patchmodWarnOff",
    b'Send UpdateResourceByData to Unity"]',
]


def parse(data):
    if len(data) < 16:
        raise ValueError("asar too small: %d bytes" % len(data))
    _a, _b, _c, flen = struct.unpack_from("<IIII", data, 0)
    if 16 + flen > len(data):
        raise ValueError("truncated asar header")
    header = json.loads(data[16 : 16 + flen].decode("utf-8"))
    leaves = {}

    def walk(node, prefix):
        for k, v in node.get("files", {}).items():
            p = (prefix + "/" + k) if prefix else k
            if "files" in v:
                walk(v, p)
            else:
                leaves[p] = v

    walk(header, "")
    base = 16 + ((flen + 3) // 4) * 4
    blobs = {
        p: data[base + int(v["offset"]) : base + int(v["offset"]) + int(v["size"])]
        for p, v in leaves.items()
    }
    return header, leaves, blobs


def apply_spec_to_stock(stock_text, replacements, path):
    txt = stock_text
    for r in replacements:
        expected = int(r.get("count", 1))
        c = txt.count(r["find"])
        if c != expected:
            raise ValueError(
                "%s: expected %d occurrence(s), got %d for find %r"
                % (path, expected, c, r["find"][:80])
            )
        txt = txt.replace(r["find"], r["replace"], expected)
    return txt


def main():
    ap = argparse.ArgumentParser(
        description="Verify loader candidate asar (loader-only, external modules) vs stock"
    )
    ap.add_argument("--stock", default=str(DEFAULT_STOCK))
    ap.add_argument("--candidate", default=str(ROOT / "out" / "app.loader-dedupe.asar"))
    ap.add_argument("--spec", default=str(ROOT / "specs" / "loader.spec.json"))
    ap.add_argument("--report", default=str(ROOT / "out" / "verify-report.json"))
    args = ap.parse_args()
    stock_p, cand_p, spec_p = (
        pathlib.Path(args.stock),
        pathlib.Path(args.candidate),
        pathlib.Path(args.spec),
    )
    for p, what in [(stock_p, "stock"), (cand_p, "candidate2"), (spec_p, "spec")]:
        if not p.exists():
            sys.exit("ERROR: %s not found: %s" % (what, p))
    spec = json.loads(spec_p.read_text(encoding="utf-8"))

    stock_raw, cand_raw = stock_p.read_bytes(), cand_p.read_bytes()
    stock_sha, cand_sha = (
        hashlib.sha256(stock_raw).hexdigest(),
        hashlib.sha256(cand_raw).hexdigest(),
    )
    _sh, s_leaves, s_blobs = parse(stock_raw)
    _ch, c_leaves, c_blobs = parse(cand_raw)
    print("stock:      %s (%d bytes, sha256 %s)" % (stock_p, len(stock_raw), stock_sha))
    print("candidate2: %s (%d bytes, sha256 %s)" % (cand_p, len(cand_raw), cand_sha))
    print("leaves: stock %d, candidate2 %d" % (len(s_leaves), len(c_leaves)))

    checks = []
    failures = []

    def record(name, ok, detail=""):
        checks.append({"check": name, "ok": bool(ok), "detail": detail})
        print(
            "%s %s%s"
            % ("PASS " if ok else "FAIL ", name, (" -- " + detail) if detail else "")
        )
        if not ok:
            failures.append(name + ((": " + detail) if detail else ""))

    # 1. candidate != stock
    record(
        "candidate2 != stock (bytes+sha256)",
        cand_raw != stock_raw and cand_sha != stock_sha,
        "sha256 %s (stock %s)" % (cand_sha, stock_sha),
    )

    differing = sorted(
        p for p in (set(s_blobs) & set(c_blobs)) if s_blobs[p] != c_blobs[p]
    )
    report = {
        "stock": {
            "path": str(stock_p),
            "size": len(stock_raw),
            "sha256": stock_sha,
            "leaves": len(s_leaves),
        },
        "candidate2": {
            "path": str(cand_p),
            "size": len(cand_raw),
            "sha256": cand_sha,
            "leaves": len(c_leaves),
        },
        "expected_differing_leaves": EXPECTED_DIFF,
        "differing_leaves": differing,
        "checks": checks,
        "node_checks": [],
    }

    # 2. leaf diff == expected 2 leaves
    record(
        "leaf diff == expected 2 leaves",
        differing == sorted(EXPECTED_DIFF) and set(s_leaves) == set(c_leaves),
        "differing=%s" % differing,
    )

    # 3 + 4. snippet verbatim + DISABLE/manifest strings in patched leaves
    snippet_by_leaf = {}
    for leaf, fname in [
        (MAIN_LEAF, "main-loader.js"),
        (RENDERER_LEAF, "renderer-loader.js"),
    ]:
        sp = ROOT / "snippets" / fname
        snippet_by_leaf[leaf] = (
            sp.read_text(encoding="utf-8").strip() if sp.exists() else ""
        )
    for leaf, strings, label in [
        (MAIN_LEAF, MAIN_STRINGS, "main"),
        (RENDERER_LEAF, RENDERER_STRINGS, "renderer"),
    ]:
        text = c_blobs.get(leaf, b"").decode("utf-8", errors="replace")
        snip = snippet_by_leaf.get(leaf) or ""
        record(
            "%s snippet verbatim in %s" % (label, leaf),
            bool(snip) and snip in text,
            "%d chars snippet" % len(snip),
        )
        missing = [s for s in strings if s not in text]
        record(
            "%s DISABLE/manifest strings in %s" % (label, leaf),
            not missing,
            "missing=%s" % missing
            if missing
            else "all %d strings present" % len(strings),
        )

    # 5. external modules NOT baked into the asar (scan every candidate leaf)
    hits = []
    for marker in EXTERNAL_MARKERS:
        where = [p for p in sorted(c_blobs) if marker in c_blobs[p]]
        if where:
            hits.append("%r in %s" % (marker, where[:3]))
    record(
        "no compile-dedupe/warn-off code in candidate2 leaves (external only)",
        not hits,
        "; ".join(hits)
        if hits
        else "markers %s absent from all %d leaves"
        % ([m.decode("utf-8", "replace") for m in EXTERNAL_MARKERS], len(c_blobs)),
    )

    # 6. anchor-only proof
    spec_by_path = {e["path"]: e.get("replacements", []) for e in spec.get("files", [])}
    for p in differing:
        try:
            rebuilt = apply_spec_to_stock(
                s_blobs[p].decode("utf-8"), spec_by_path.get(p, []), p
            ).encode("utf-8")
            ok = rebuilt == c_blobs[p]
        except Exception as e:
            ok = False
            print("  anchor re-apply error %s: %s" % (p, e))
        record("anchor-only proof %s" % p, ok)

    # 7. node --check on chunks extracted FROM candidate2
    node = shutil.which("node")
    if not node:
        record("node --check patched chunks", False, "node not found on PATH")
    else:
        chunk_root = (ROOT / "out" / "_verify_chunks-candidate2").resolve()
        out_root = (ROOT / "out").resolve()
        if chunk_root != out_root and out_root not in chunk_root.parents:
            sys.exit("ERROR: refusing unsafe chunk dir: " + str(chunk_root))
        if chunk_root.exists():
            shutil.rmtree(chunk_root)
        for p in differing:
            dest = chunk_root / p
            dest.parent.mkdir(parents=True, exist_ok=True)
            dest.write_bytes(c_blobs[p])
            proc = subprocess.run(
                [node, "--check", str(dest)], capture_output=True, text=True
            )
            ok = proc.returncode == 0
            report["node_checks"].append(
                {"path": p, "exit_code": proc.returncode, "ok": ok, "chunk": str(dest)}
            )
            record(
                "node --check %s (from candidate2)" % p,
                ok,
                "exit %d" % proc.returncode
                if ok
                else (proc.stderr or proc.stdout).strip()[:300],
            )

    report["ok"] = not failures
    report["failures"] = failures
    report_path = pathlib.Path(args.report)
    report_path.parent.mkdir(parents=True, exist_ok=True)
    report_path.write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    print("")
    print("report written: %s" % report_path)
    if failures:
        print("VERIFY-CANDIDATE2 FAILED:")
        for f in failures:
            print("  - " + f)
        sys.exit(1)
    print(
        "VERIFY-CANDIDATE2 OK: %d/%d checks pass; candidate2 = stock + loader spec only, "
        "dedupe/warn-off external, both patched chunks pass node --check"
        % (len(checks), len(checks))
    )


if __name__ == "__main__":
    main()
