"""Build a patched app.asar from JSON patch specs.

Repack logic (self-test unchanged==stock byte-for-byte, 0x00 header padding,
SHA256 integrity only for replaced leaves, every anchor must occur exactly
"count" times) lives in tools/lib/asar_io.py and produces byte-identical
output to the old builder when the same patches are applied; this script
owns spec loading/selection, patch application and file extraction.

Usage:
  python tools/build_asar.py [--base <stock app.asar>] [--out <path>]
                             [--specs-dir <dir>] [--exclude <id> ...]
                             [--only <id> ...] [--extracted-dir <dir>]
                             [--no-extract] [--list]
"""
import argparse
import hashlib
import json
import pathlib
import shutil
import sys

sys.stdout.reconfigure(encoding="utf-8", errors="replace")

TOOLS_DIR = pathlib.Path(__file__).resolve().parent
REPO = TOOLS_DIR.parent
# Allow "python tools/build_asar.py" from any cwd (script dir is normally on
# sys.path already) and importing this module with tools/ not yet on it.
if str(TOOLS_DIR) not in sys.path:
    sys.path.insert(0, str(TOOLS_DIR))

from lib.asar_io import apply_text_replacements, build_asar, data_base, extract_blobs, leaf_order, parse_asar

BASE_CANDIDATES = [
    pathlib.Path(r"C:\Users\hoangtuan.ngo_ctv\AppData\Local\Programs\Craftland Studio\resources\app.asar.stock-d3105967"),
    pathlib.Path(r"C:\Users\hoangtuan.ngo_ctv\AppData\Local\Programs\Craftland Studio\resources\app.asar"),
]


def fail(msg):
    """Print an error message and exit with code 1."""
    raise SystemExit("ERROR: " + msg)


def load_specs(specs_dir):
    """Load and lightly validate every spec JSON in a directory."""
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
                fail(f"{path}: {entry.get('path')}: give exactly one of 'replacements' / 'replace_file'")
            if has_repl and not entry["replacements"]:
                fail(f"{path}: {entry.get('path')}: empty 'replacements'")
        spec["_file"] = str(path)
        specs.append(spec)
    if not specs:
        fail(f"no *.json specs found in {specs_dir}")
    return specs


def main():
    """CLI entry: apply selected specs to a base asar and write the output."""
    ap = argparse.ArgumentParser(description="Build patched app.asar from specs/*.json")
    ap.add_argument("--base", help="stock app.asar (default: app.asar.stock-d3105967, else installed app.asar)")
    ap.add_argument("--out", help="output asar path (default: out-spec/app.spec.asar)")
    ap.add_argument("--specs-dir", default=str(REPO / "specs"), help="directory holding *.spec.json files")
    ap.add_argument("--exclude", action="append", default=[], metavar="ID", help="exclude spec id (repeatable)")
    ap.add_argument("--only", action="append", default=[], metavar="ID", help="apply only this spec id (repeatable)")
    ap.add_argument("--extracted-dir", help="where patched files are extracted (default: <out>.parent/extracted; managed dir, cleared first)")
    ap.add_argument("--no-extract", action="store_true", help="do not extract patched files")
    ap.add_argument("--list", action="store_true", help="list specs and exit")
    args = ap.parse_args()

    specs_dir = pathlib.Path(args.specs_dir)
    all_specs = load_specs(specs_dir)
    all_ids = [s["id"] for s in all_specs]

    if args.list:
        for s in all_specs:
            paths = ", ".join(f["path"] for f in s["files"])
            print(f"{s['id']}\trisk={s.get('risk','?')}\t{paths}\t{s.get('title','')}")
        return

    for sid in args.exclude + args.only:
        if sid not in all_ids:
            fail(f"unknown spec id '{sid}' (known: {', '.join(all_ids)})")
    selected = all_specs
    if args.only:
        selected = [s for s in selected if s["id"] in args.only]
    if args.exclude:
        selected = [s for s in selected if s["id"] not in args.exclude]
    skipped = [sid for sid in all_ids if sid not in [s["id"] for s in selected]]
    print("specs applied:", ", ".join(s["id"] for s in selected) or "(none)")
    if skipped:
        print("specs skipped:", ", ".join(skipped))

    if args.base:
        base = pathlib.Path(args.base)
        if not base.exists():
            fail(f"--base not found: {base}")
    else:
        base = next((c for c in BASE_CANDIDATES if c.exists()), None)
        if base is None:
            fail("no stock app.asar found; pass --base <stock app.asar>")
    out_path = pathlib.Path(args.out) if args.out else REPO / "out-spec" / "app.spec.asar"
    print("base asar:", base)

    raw = base.read_bytes()
    try:
        hdr, leaves = parse_asar(raw)
    except ValueError as e:
        fail(str(e))
    order = leaf_order(leaves)
    blobs = extract_blobs(raw, leaves)
    print("stock leaves:", len(leaves), "data_base:", data_base(raw))

    unchanged = build_asar(hdr, order, blobs, {})
    print("unchanged repack == stock:", unchanged == raw, len(unchanged), "vs", len(raw))
    if unchanged != raw:
        fail("repacker does not reproduce stock byte-for-byte; aborting")

    repls = {}
    patched_paths = []
    for spec in selected:
        sid = spec["id"]
        for entry in spec["files"]:
            path = entry["path"]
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
                    fail(f"[{sid}] {path}: sha256 mismatch for {source}\n  expected {pin.lower()}\n  got      {got}")
                print(f"[{sid}] replace_file {path} <- {rf['source']} ({len(data)} bytes, sha256 {got[:16]}... OK)")
                repls[path] = data
            else:
                # cumulative: start from already-patched bytes if an earlier spec touched this file
                src = repls[path] if path in repls else blobs[path]
                orig_len = len(src.decode("utf-8"))
                try:
                    new_data = apply_text_replacements(src, entry["replacements"])
                except ValueError as e:
                    fail(f"[{sid}] {path}: {e}")
                print(f"[{sid}] patched {path}: {orig_len} -> {len(new_data.decode('utf-8'))} chars")
                repls[path] = new_data
            if path not in patched_paths:
                patched_paths.append(path)

    out = build_asar(hdr, order, blobs, repls)
    out_path.parent.mkdir(parents=True, exist_ok=True)
    out_path.write_bytes(out)
    print("wrote", out_path, "size", len(out), "delta", len(out) - len(raw))
    print("out sha256:", hashlib.sha256(out).hexdigest())
    print("stock sha256:", hashlib.sha256(raw).hexdigest())

    # verify: reparse out, compare untouched leaves identical, patched leaves match repls
    try:
        _h2, lv2 = parse_asar(out)
        blobs2 = extract_blobs(out, lv2)
    except ValueError as e:
        fail(str(e))
    bad = 0
    for p in lv2:
        want = repls[p] if p in repls else blobs[p]
        if blobs2[p] != want:
            bad += 1
            print("MISMATCH leaf:", p)
    print("verify leaves:", len(lv2), "mismatches:", bad)
    if bad:
        fail("verification failed")

    if not args.no_extract:
        extracted = pathlib.Path(args.extracted_dir) if args.extracted_dir else out_path.parent / "extracted"
        ex_resolved = extracted.resolve()
        out_resolved = out_path.resolve()
        if ex_resolved == REPO.resolve() or ex_resolved == out_resolved or out_resolved.is_relative_to(ex_resolved):
            fail(f"refusing to use unsafe --extracted-dir: {extracted}")
        if ex_resolved.exists():
            shutil.rmtree(ex_resolved)
        for p in patched_paths:
            outp = ex_resolved / p
            outp.parent.mkdir(parents=True, exist_ok=True)
            outp.write_bytes(repls[p])
        print("extracted patched files to:", ex_resolved, f"({len(patched_paths)} files)")
    print("PATCH BUILD OK")


if __name__ == "__main__":
    main()
