"""Independently verify a loader-prototype candidate asar against stock.

Self-contained minimal asar reader (same layout rules as
asar-patches/tools/lib/asar_io.py, adapted; nothing from the original
toolchain is imported or modified). Checks, in order:
  1. Leaf diff: every leaf byte-compared stock vs candidate; the differing
     set must equal exactly the loader spec's file paths.
  2. Anchor-only diff: for each differing leaf, re-applying the spec
     replacements (exact counts enforced) to the STOCK leaf text must
     reproduce the candidate leaf exactly -- i.e. the candidate differs
     from stock only in the loader anchors.
  3. node --check on every patched chunk extracted FROM THE CANDIDATE
     (extracted under out/_verify_chunks/).
Writes out/verify-report.json and exits non-zero on any failure.

Usage: python tools/verify_candidate.py [--stock <asar>] [--candidate <asar>]
       [--spec <loader.spec.json>] [--report <json>]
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
DEFAULT_STOCK = pathlib.Path(
    r"C:\Users\hoangtuan.ngo_ctv\AppData\Local\Programs\Craftland Studio\resources\app.asar.stock-d3105967"
)


def parse(data):
    if len(data) < 16:
        raise ValueError("asar too small: %d bytes" % len(data))
    _a, _b, _c, flen = struct.unpack_from("<IIII", data, 0)
    if 16 + flen > len(data):
        raise ValueError("truncated asar header")
    header = json.loads(data[16:16 + flen].decode("utf-8"))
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
        p: data[base + int(v["offset"]): base + int(v["offset"]) + int(v["size"])]
        for p, v in leaves.items()
    }
    return header, leaves, blobs


def apply_spec_to_stock(stock_text, replacements, path):
    txt = stock_text
    for r in replacements:
        expected = int(r.get("count", 1))
        c = txt.count(r["find"])
        if c != expected:
            raise ValueError("%s: expected %d occurrence(s), got %d for find %r" % (path, expected, c, r["find"][:80]))
        txt = txt.replace(r["find"], r["replace"], expected)
    return txt


def main():
    ap = argparse.ArgumentParser(description="Verify loader prototype candidate vs stock (leaf diff + node --check)")
    ap.add_argument("--stock", default=str(DEFAULT_STOCK))
    ap.add_argument("--candidate", default=str(ROOT / "out" / "app.loader-proto.asar"))
    ap.add_argument("--spec", default=str(ROOT / "specs" / "loader.spec.json"))
    ap.add_argument("--report", default=str(ROOT / "out" / "verify-report.json"))
    args = ap.parse_args()
    stock_p, cand_p, spec_p = pathlib.Path(args.stock), pathlib.Path(args.candidate), pathlib.Path(args.spec)
    for p, what in [(stock_p, "stock"), (cand_p, "candidate"), (spec_p, "spec")]:
        if not p.exists():
            sys.exit("ERROR: %s not found: %s" % (what, p))
    spec = json.loads(spec_p.read_text(encoding="utf-8"))
    expected_diff = []
    for entry in spec.get("files", []):
        if entry["path"] not in expected_diff:
            expected_diff.append(entry["path"])

    stock_raw, cand_raw = stock_p.read_bytes(), cand_p.read_bytes()
    _sh, s_leaves, s_blobs = parse(stock_raw)
    _ch, c_leaves, c_blobs = parse(cand_raw)
    print("stock:     %s (%d bytes, sha256 %s)" % (stock_p, len(stock_raw), hashlib.sha256(stock_raw).hexdigest()))
    print("candidate: %s (%d bytes, sha256 %s)" % (cand_p, len(cand_raw), hashlib.sha256(cand_raw).hexdigest()))
    print("leaves: stock %d, candidate %d" % (len(s_leaves), len(c_leaves)))

    failures = []
    report = {
        "stock": {"path": str(stock_p), "size": len(stock_raw), "sha256": hashlib.sha256(stock_raw).hexdigest(), "leaves": len(s_leaves)},
        "candidate": {"path": str(cand_p), "size": len(cand_raw), "sha256": hashlib.sha256(cand_raw).hexdigest(), "leaves": len(c_leaves)},
        "expected_differing_leaves": expected_diff,
        "differing_leaves": [],
        "node_checks": [],
    }
    if set(s_leaves) != set(c_leaves):
        failures.append("leaf path sets differ: only-stock=%s only-candidate=%s" % (
            sorted(set(s_leaves) - set(c_leaves)), sorted(set(c_leaves) - set(s_leaves))))

    differing = []
    for p in sorted(set(s_blobs) & set(c_blobs)):
        if s_blobs[p] != c_blobs[p]:
            differing.append(p)
    report["differing_leaves"] = differing
    print("")
    print("leaf diff (stock vs candidate): %d differing leaf/leaves" % len(differing))
    for p in differing:
        print("  DIFF %s  stock %d -> candidate %d bytes (delta %+d)" % (
            p, len(s_blobs[p]), len(c_blobs[p]), len(c_blobs[p]) - len(s_blobs[p])))
    if sorted(differing) != sorted(expected_diff):
        failures.append("differing leaves %s != spec files %s" % (sorted(differing), sorted(expected_diff)))
    else:
        print("  OK: differing set == loader spec files")

    print("")
    print("anchor-only proof (re-apply spec to stock leaf == candidate leaf):")
    spec_by_path = {e["path"]: e.get("replacements", []) for e in spec.get("files", [])}
    for p in differing:
        try:
            rebuilt = apply_spec_to_stock(s_blobs[p].decode("utf-8"), spec_by_path.get(p, []), p).encode("utf-8")
            ok = rebuilt == c_blobs[p]
        except Exception as e:
            ok = False
            print("  FAIL %s: %s" % (p, e))
        print("  %s %s" % ("OK  " if ok else "FAIL", p))
        report.setdefault("anchor_reapply", {})[p] = bool(ok)
        if not ok:
            failures.append("anchor re-apply mismatch: " + p)

    node = shutil.which("node")
    print("")
    if not node:
        failures.append("node executable not found on PATH; cannot run node --check")
        print("FAIL node not found on PATH")
    else:
        print("node --check on patched chunks extracted from candidate (%s):" % node)
        chunk_root = (ROOT / "out" / "_verify_chunks").resolve()
        out_root = (ROOT / "out").resolve()
        if chunk_root != out_root and out_root not in chunk_root.parents:
            sys.exit("ERROR: refusing unsafe chunk dir: " + str(chunk_root))
        if chunk_root.exists():
            shutil.rmtree(chunk_root)
        for p in differing:
            dest = chunk_root / p
            dest.parent.mkdir(parents=True, exist_ok=True)
            dest.write_bytes(c_blobs[p])
            proc = subprocess.run([node, "--check", str(dest)], capture_output=True, text=True)
            ok = proc.returncode == 0
            print("  %s %s (exit %d)%s" % ("OK  " if ok else "FAIL", p, proc.returncode,
                                          (": " + (proc.stderr or proc.stdout).strip()[:300]) if not ok else ""))
            report["node_checks"].append({"path": p, "exit_code": proc.returncode, "ok": ok})
            if not ok:
                failures.append("node --check failed: " + p)
        print("  extracted chunks kept at: %s" % chunk_root)

    report["ok"] = not failures
    report["failures"] = failures
    report_path = pathlib.Path(args.report)
    report_path.parent.mkdir(parents=True, exist_ok=True)
    report_path.write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    print("")
    print("report written:", report_path)
    if failures:
        print("VERIFY FAILED:")
        for f in failures:
            print("  - " + f)
        sys.exit(1)
    print("VERIFY OK: candidate differs from stock only in loader anchors; all patched chunks pass node --check")


if __name__ == "__main__":
    main()
