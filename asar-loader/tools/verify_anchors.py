"""Verify loader.spec.json anchors occur exactly once in CURRENT stock chunks.

Self-contained minimal asar reader (header pickle <IIII, leaves sliced by
offset/size -- same layout rules as asar-patches/tools/lib/asar_io.py, from
which this parsing approach is adapted; the original lib is not imported or
modified here so this check stands alone).

For every replacement in specs/loader.spec.json it asserts:
  - the find string occurs exactly "count" times in its target leaf, and
  - exactly "count" times across ALL .js leaves of the stock asar excluding
    node_modules (the design-doc Appendix B uniqueness claim for M1/R1).
An INFO catalog of unused design-doc anchors (M2 pair, fallback, R1-game,
R1-index, editorview tail, original warn-off find) is also counted and
printed; INFO rows never affect the exit code. Stock default:
resources/app.asar.stock-d3105967 in the Craftland Studio install.

Usage: python tools/verify_anchors.py [--stock <asar>] [--spec <json>]
Exit 0 = all required anchors OK; exit 1 = a required anchor failed.
"""

import argparse
import hashlib
import json
import os
import pathlib
import struct
import sys

sys.stdout.reconfigure(encoding="utf-8", errors="replace")


def _default_stock():
    """Locate the stock app.asar without hardcoding a user profile.

    Order: $CRAFTLAND_STOCK_ASAR, then
    $CRAFTLAND_STUDIO_DIR/resources/app.asar.stock-d3105967, then the
    live resources/app.asar.
    """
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

# Design-doc Appendix B anchors NOT used by the prototype spec (INFO only),
# plus the original warn-off static find for migration context.
INFO_CATALOG = [
    ("M2-open", "createScheme(e,t=__dirname){d.protocol.handle(e,(async n=>{"),
    ("M2-close", "u}})}))}initModule(){"),
    ("M-fallback", "d.app.whenReady().then((()=>{"),
    ("R1-game (unused in proto)", "(()=>{var e={363:(e,t,i)=>{"),
    ("R1-index (unused in proto)", "(()=>{var e={196:(e,t,a)=>{"),
    ("R-tail-editor", "//# sourceMappingURL=editorview.fb057455.js.map"),
    (
        "warn-off original find",
        'console.warn("Send UpdateResourceByData to Unity",e.name,e.uuid,e.type,e.data?.substring(0,64))',
    ),
]


def parse_leaves(data):
    """Return {path: node} leaf map from asar header JSON (declaration order)."""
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
    return leaves


def leaf_bytes(data, leaves):
    _a, _b, _c, flen = struct.unpack_from("<IIII", data, 0)
    base = 16 + ((flen + 3) // 4) * 4
    return {
        p: data[base + int(v["offset"]) : base + int(v["offset"]) + int(v["size"])]
        for p, v in leaves.items()
    }


def main():
    here = pathlib.Path(__file__).resolve().parent
    ap = argparse.ArgumentParser(
        description="Verify loader.spec.json anchors against stock asar"
    )
    ap.add_argument(
        "--stock", default=str(DEFAULT_STOCK), help="stock app.asar to extract from"
    )
    ap.add_argument(
        "--spec",
        default=str(here.parent / "specs" / "loader.spec.json"),
        help="loader spec JSON",
    )
    args = ap.parse_args()
    stock = pathlib.Path(args.stock)
    spec_path = pathlib.Path(args.spec)
    if not stock.exists():
        sys.exit("ERROR: stock asar not found: " + str(stock))
    if not spec_path.exists():
        sys.exit(
            "ERROR: spec not found: "
            + str(spec_path)
            + " (run go run ./cmd/crafttool loader gen-spec first)"
        )
    spec = json.loads(spec_path.read_text(encoding="utf-8"))
    data = stock.read_bytes()
    leaves = parse_leaves(data)
    blobs = leaf_bytes(data, leaves)
    js_leaves = [p for p in leaves if p.endswith(".js") and "node_modules/" not in p]
    print("stock: " + str(stock))
    print(
        "stock size: %d bytes  sha256: %s"
        % (len(data), hashlib.sha256(data).hexdigest())
    )
    print(
        "leaves: %d total, %d window .js (excl. node_modules)"
        % (len(leaves), len(js_leaves))
    )
    print("spec: %s (id=%s)" % (spec_path, spec.get("id")))
    print("")

    failures = 0
    for entry in spec.get("files", []):
        path = entry["path"]
        if path not in blobs:
            print("FAIL target leaf missing in stock: " + path)
            failures += 1
            continue
        for repl in entry.get("replacements", []):
            find_b = repl["find"].encode("utf-8")
            expected = int(repl.get("count", 1))
            target_count = blobs[path].count(find_b)
            hits = [
                (p, blobs[p].count(find_b)) for p in js_leaves if blobs[p].count(find_b)
            ]
            global_count = sum(c for _p, c in hits)
            ok = target_count == expected and global_count == expected
            status = "OK  " if ok else "FAIL"
            if not ok:
                failures += 1
            print(
                "%s %s  target_count=%d expected=%d global_js_count=%d hits=%s"
                % (status, path, target_count, expected, global_count, hits)
            )
            print("     find: %r" % repl["find"][:110])
    print("")
    print("INFO catalog (design-doc anchors not in prototype spec; non-fatal):")
    for label, anchor in INFO_CATALOG:
        ab = anchor.encode("utf-8")
        hits = [(p, blobs[p].count(ab)) for p in js_leaves if blobs[p].count(ab)]
        print(
            "  INFO %-28s global_js_count=%d hits=%s"
            % (label, sum(c for _p, c in hits), hits)
        )
    print("")
    if failures:
        print("ANCHOR VERIFY FAILED: %d required anchor(s) failed" % failures)
        sys.exit(1)
    print(
        "ANCHOR VERIFY OK: every loader find occurs exactly once in its target chunk and globally in window JS"
    )


if __name__ == "__main__":
    main()
