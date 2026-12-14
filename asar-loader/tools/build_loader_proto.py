"""Build the v2 asar-loader PROTOTYPE candidate asar (loader spec only).

Adapted copy of asar-patches/tools/build_asar.py conventions, with attribution:
repack/integrity/exact-count logic is imported READ-ONLY from
asar-patches/tools/lib/asar_io.py (parse_asar/build_asar/extract_blobs/
apply_text_replacements/leaf_order) -- the proven logic that reproduces stock
byte-for-byte when unchanged (0x00 header padding, SHA256 integrity written
only for replaced leaves, every anchor must occur exactly "count" times).
The original builder and specs are NOT edited or invoked. Differences from
the original builder, by design for this prototype:
  - applies ONLY specs/loader.spec.json (never the 15 legacy specs, so the
    ADR-rejected cache-server-v2 cannot leak into this candidate);
  - writes to <out>.tmp-<pid> in the out dir, reparse-verifies the temp
    bytes, then os.replace()s over the target (original writes before
    verifying; see design doc B4) -- a failed verify never clobbers a
    previous candidate;
  - extraction dir is confined to this prototype's out/ directory.

Usage:
  python tools/build_loader_proto.py [--base <stock asar>]
      [--spec <loader.spec.json>] [--out <candidate.asar>] [--no-extract]
Output default: out/app.loader-proto.asar. NEVER point --out at the live
install app.asar; this prototype must not touch it.
"""

import argparse
import hashlib
import json
import os
import pathlib
import shutil
import sys

sys.stdout.reconfigure(encoding="utf-8", errors="replace")

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parent
# Read-only import of the proven repack logic (not a copy, not an edit).
ORIG_TOOLS = ROOT.parent / "asar-patches" / "tools"
if not ORIG_TOOLS.is_dir():
    sys.exit("ERROR: original asar-patches/tools not found at " + str(ORIG_TOOLS))
sys.path.insert(0, str(ORIG_TOOLS))
from lib.asar_io import (  # noqa: E402
    apply_text_replacements,
    build_asar,
    extract_blobs,
    leaf_order,
    parse_asar,
)


def _default_stock():
    """Locate the stock app.asar without hardcoding a user profile.

    Order: $CRAFTLAND_STOCK_ASAR, then
    $CRAFTLAND_STUDIO_DIR/resources/app.asar.stock-d3105967, then the
    live resources/app.asar (only valid while it is still pristine
    stock -- builders/verifiers pin its SHA where it matters).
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


def fail(msg):
    raise SystemExit("ERROR: " + msg)


def main():
    ap = argparse.ArgumentParser(
        description="Build v2 loader prototype candidate asar (loader spec only)"
    )
    ap.add_argument(
        "--base",
        default=str(DEFAULT_STOCK),
        help="stock app.asar (default: app.asar.stock-d3105967)",
    )
    ap.add_argument(
        "--spec",
        default=str(ROOT / "specs" / "loader.spec.json"),
        help="loader spec JSON to apply (only id=loader accepted)",
    )
    ap.add_argument(
        "--out",
        default=str(ROOT / "out" / "app.loader-proto.asar"),
        help="candidate asar output path",
    )
    ap.add_argument(
        "--extracted-dir",
        default=str(ROOT / "out" / "extracted"),
        help="where patched leaves are extracted (confined to prototype out/)",
    )
    ap.add_argument(
        "--no-extract", action="store_true", help="do not extract patched leaves"
    )
    args = ap.parse_args()

    spec_path = pathlib.Path(args.spec)
    if not spec_path.exists():
        fail(
            "spec not found: "
            + str(spec_path)
            + " (run go run ./cmd/crafttool loader gen-spec first)"
        )
    spec = json.loads(spec_path.read_text(encoding="utf-8"))
    if spec.get("id") != "loader":
        fail(
            "prototype builder refuses non-loader spec id: %r (got %s)"
            % (spec.get("id"), spec_path)
        )
    files = spec.get("files")
    if not isinstance(files, list) or not files:
        fail("spec 'files' must be a non-empty list")

    base = pathlib.Path(args.base)
    if not base.exists():
        fail("--base not found: " + str(base))
    out_path = pathlib.Path(args.out)
    # Prototype guardrail: never write into the Craftland Studio install dir.
    install_resolved = pathlib.Path(
        r"C:\Users\hoangtuan.ngo_ctv\AppData\Local\Programs\Craftland Studio"
    ).resolve()
    try:
        out_resolved = out_path.resolve()
    except Exception:
        out_resolved = out_path
    if str(out_resolved).lower().startswith(str(install_resolved).lower()):
        fail("refusing to write candidate into the live install dir: " + str(out_path))
    if not str(out_resolved).lower().startswith(str(ROOT.resolve()).lower()):
        fail(
            "refusing --out outside prototype root " + str(ROOT) + ": " + str(out_path)
        )

    raw = base.read_bytes()
    try:
        hdr, leaves = parse_asar(raw)
    except ValueError as e:
        fail(str(e))
    order = leaf_order(leaves)
    blobs = extract_blobs(raw, leaves)
    print("base asar:", base)
    print("stock leaves:", len(leaves))

    unchanged = build_asar(hdr, order, blobs, {})
    print(
        "unchanged repack == stock:", unchanged == raw, len(unchanged), "vs", len(raw)
    )
    if unchanged != raw:
        fail("repacker does not reproduce stock byte-for-byte; aborting")

    repls = {}
    patched_paths = []
    for entry in files:
        path = entry.get("path")
        if not path or path not in blobs:
            fail("[loader] path not in stock asar: %r" % path)
        if "replacements" not in entry:
            fail(
                "[loader] %s: prototype builder supports text replacements only" % path
            )
        src = repls[path] if path in repls else blobs[path]
        orig_len = len(src.decode("utf-8"))
        try:
            new_data = apply_text_replacements(src, entry["replacements"])
        except ValueError as e:
            fail("[loader] %s: %s" % (path, e))
        print(
            "[loader] patched %s: %d -> %d chars"
            % (path, orig_len, len(new_data.decode("utf-8")))
        )
        repls[path] = new_data
        if path not in patched_paths:
            patched_paths.append(path)

    out = build_asar(hdr, order, blobs, repls)
    out_path.parent.mkdir(parents=True, exist_ok=True)
    tmp_path = out_path.with_name(out_path.name + ".tmp-" + str(os.getpid()))
    tmp_path.write_bytes(out)
    # Verify-before-replace (B4): reparse the temp file and compare every leaf.
    try:
        _h2, lv2 = parse_asar(tmp_path.read_bytes())
        blobs2 = extract_blobs(tmp_path.read_bytes(), lv2)
    except ValueError as e:
        tmp_path.unlink(missing_ok=True)
        fail("verify reparse failed, candidate NOT installed: " + str(e))
    bad = 0
    for p in lv2:
        want = repls[p] if p in repls else blobs[p]
        if blobs2[p] != want:
            bad += 1
            print("MISMATCH leaf:", p)
    print("verify leaves:", len(lv2), "mismatches:", bad)
    if bad:
        tmp_path.unlink(missing_ok=True)
        fail("verification failed, candidate NOT installed")
    os.replace(tmp_path, out_path)
    print("wrote", out_path, "size", len(out), "delta", len(out) - len(raw))
    print("candidate sha256:", hashlib.sha256(out).hexdigest())
    print("stock sha256:    ", hashlib.sha256(raw).hexdigest())

    if not args.no_extract:
        extracted = pathlib.Path(args.extracted_dir).resolve()
        out_root = (ROOT / "out").resolve()
        if extracted != out_root and out_root not in extracted.parents:
            fail("refusing --extracted-dir outside prototype out/: " + str(extracted))
        if extracted.exists():
            shutil.rmtree(extracted)
        for p in patched_paths:
            outp = extracted / p
            outp.parent.mkdir(parents=True, exist_ok=True)
            outp.write_bytes(repls[p])
        print(
            "extracted patched leaves to:", extracted, "(%d files)" % len(patched_paths)
        )
    print("PATCH BUILD OK (prototype candidate only; live app.asar untouched)")


if __name__ == "__main__":
    main()
