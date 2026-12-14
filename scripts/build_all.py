"""Build v2 release artifacts (wrapper + asar candidates) and write releases/<version>.json.

Artifacts:
  - wrapper/fccompile_wrapper.exe        (Go, from cmd/fcwrap; --mode baked in)
  - asar-patches/out-spec2/app.candidate.asar  (COMBINED: loader bootstrap spec
                                                + all static specs, cache-server-v2
                                                excluded -- the production asar)
  - asar-loader/out/app.loader-dedupe.asar     (loader bootstrap spec only;
                                                trial/comparison artifact.
                                                Behavior modules stay external
                                                in _patchmods)

Studio location: $CRAFTLAND_STUDIO_DIR or %LOCALAPPDATA%\\Programs\\Craftland Studio.
Stock asar: $CRAFTLAND_STOCK_ASAR, stock backup, publish_live backup, live app.asar
(which must still hash to the pinned stock SHA to be accepted as base)
"""

import argparse
import hashlib
import json
import os
import pathlib
import shutil
import subprocess
import sys
from datetime import datetime, timezone

ROOT = pathlib.Path(__file__).resolve().parent.parent
STOCK_SHA_PREFIX = "d3105967bad905d2"


def studio_dir():
    env = os.environ.get("CRAFTLAND_STUDIO_DIR")
    if env:
        return pathlib.Path(env)
    return (
        pathlib.Path(os.environ.get("LOCALAPPDATA", ""))
        / "Programs"
        / "Craftland Studio"
    )


def sha256(p):
    return hashlib.sha256(pathlib.Path(p).read_bytes()).hexdigest()


def run(args, cwd):
    print("$", " ".join(str(a) for a in args), flush=True)
    r = subprocess.run([str(a) for a in args], cwd=str(cwd))
    if r.returncode != 0:
        raise SystemExit(f"command failed ({r.returncode}): {args}")
    return r


def find_stock_asar(*, allow_missing=False):
    """Locate the stock app.asar (backup preferred) by its pinned SHA-256 prefix."""
    env = os.environ.get("CRAFTLAND_STOCK_ASAR")
    cands = []
    if env:
        cands.append(pathlib.Path(env))
    res = studio_dir() / "resources"
    tag = STOCK_SHA_PREFIX[:8]
    cands += [
        res / f"app.asar.stock-{tag}",
        res / f"app.asar.pre-{tag}",
        res / "app.asar",
    ]
    rejected = []
    for cand in cands:
        if not cand.is_file():
            continue
        digest = sha256(cand)
        if digest.startswith(STOCK_SHA_PREFIX):
            return cand.resolve()
        rejected.append(f"{cand} ({digest[:16]})")
    if allow_missing and not rejected and not env:
        return None
    raise SystemExit(
        f"Expected original app.asar SHA-256 {STOCK_SHA_PREFIX}...; "
        f"found {', '.join(rejected) or 'no files'}. "
        "Set CRAFTLAND_STOCK_ASAR to the original file, not a patched ASAR. "
        "For a different Studio version see docs/UPDATE-STUDIO.md"
    )


def stage_combined_specs():
    """Stage specs-dir for the combined candidate: static specs + loader spec.

    Copies asar-patches/specs/*.json (top level only; superseded/ stays
    out) plus asar-loader/specs/loader.spec.json into
    asar-patches/out-spec2/_specs (cleared first). Returns the staging
    dir path as a string. Imported by verify_all.py so the gate builds
    exactly what build_all.py ships.
    """
    staging = ROOT / "asar-patches" / "out-spec2" / "_specs"
    if staging.exists():
        shutil.rmtree(staging)
    staging.mkdir(parents=True)
    for spec in sorted((ROOT / "asar-patches" / "specs").glob("*.json")):
        shutil.copy2(spec, staging / spec.name)
    loader_spec = ROOT / "asar-loader" / "specs" / "loader.spec.json"
    if not loader_spec.exists():
        raise SystemExit(
            f"loader spec not found: {loader_spec} (run go run ./cmd/crafttool loader gen-spec)"
        )
    shutil.copy2(loader_spec, staging / "loader.spec.json")
    return str(staging)


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument(
        "--skip-asar", action="store_true", help="skip both asar candidates"
    )
    ap.add_argument("--skip-wrapper", action="store_true")
    ap.add_argument(
        "--mode",
        choices=["off", "shadow", "serve"],
        default="shadow",
        help="wrapper mode baked into the binary via "
        "-X main.defaultWrapperMode (default: shadow -- editor spawns "
        "never carry FCC_WRAPPER_V2, so an unbaked binary would stay "
        "permanently off; use serve only after the parity soak passes)",
    )
    ap.add_argument(
        "--local-manifest",
        action="store_true",
        help="Keep tracked release records unchanged",
    )
    args = ap.parse_args()

    version = (ROOT / "VERSION").read_text(encoding="utf-8").strip()
    manifest = {
        "version": version,
        "built_at": datetime.now(timezone.utc).isoformat(),
        "artifacts": {},
        "stock": {},
        "rollback": {},
    }
    if not args.skip_wrapper:
        wdir = ROOT / "wrapper"
        # Drop the checkout-specific build ID (including LF/CRLF differences).
        ldflags = f"-s -w -buildid= -X main.wrapperVersion={version}"
        if args.mode != "off":
            ldflags += f" -X main.defaultWrapperMode={args.mode}"
        run(
            [
                "go",
                "build",
                "-buildvcs=false",
                "-trimpath",
                "-ldflags",
                ldflags,
                "-o",
                str(wdir / "fccompile_wrapper.exe"),
                "./cmd/fcwrap",
            ],
            ROOT,
        )
        exe = wdir / "fccompile_wrapper.exe"
        manifest["artifacts"]["fccompile_wrapper"] = {
            "file": "wrapper/fccompile_wrapper.exe",
            "sha256": sha256(exe),
            "mode": args.mode,
        }
        print("wrapper mode (baked):", args.mode)
        print("wrapper:", manifest["artifacts"]["fccompile_wrapper"]["sha256"])
    if not args.skip_asar:
        stock = find_stock_asar()
        manifest["stock"]["app_asar"] = {"file": stock.name, "sha256": sha256(stock)}
        adir = ROOT / "asar-patches"
        out = adir / "out-spec2" / "app.candidate.asar"
        # Combined production candidate: static specs (incl. the warn-off
        # spec, which is the only layer that can suppress FE-file log
        # lines) + the loader bootstrap spec in ONE asar. Behavior
        # modules (compile-dedupe, warn-off console filter) stay external
        # in _patchmods. The pure loader-only candidate below is kept as
        # a trial/comparison artifact (app_asar_loader).
        staging = stage_combined_specs()
        run(
            [
                sys.executable,
                "tools/build_asar.py",
                "--base",
                stock,
                "--specs-dir",
                staging,
                "--exclude",
                "cache-server-v2",
                "--out",
                out,
            ],
            adir,
        )
        manifest["artifacts"]["app_asar_candidate"] = {
            "file": "asar-patches/out-spec2/app.candidate.asar",
            "sha256": sha256(out),
        }
        print(
            "asar candidate (loader+specs):",
            manifest["artifacts"]["app_asar_candidate"]["sha256"],
        )
        ldir = ROOT / "asar-loader"
        lout = ldir / "out" / "app.loader-dedupe.asar"
        run(
            [
                sys.executable,
                "tools/build_loader_proto.py",
                "--base",
                stock,
                "--out",
                lout,
            ],
            ldir,
        )
        manifest["artifacts"]["app_asar_loader"] = {
            "file": "asar-loader/out/app.loader-dedupe.asar",
            "sha256": sha256(lout),
        }
        print(
            "asar candidate (loader):",
            manifest["artifacts"]["app_asar_loader"]["sha256"],
        )
    release_dir = (
        studio_dir()
        / "resources"
        / "LocalData"
        / "Utilities"
        / "UGCLanguage"
        / "release"
    )
    real = release_dir / "fccompile_external.real.exe"
    if real.exists():
        manifest["stock"]["fccompile_real"] = {
            "file": real.name,
            "sha256": sha256(real),
        }
    else:
        live = release_dir / "fccompile_external.exe"
        if live.exists():
            # Vanilla install: the live exe is still the genuine compiler
            # (publish_live.py parks it as .real.exe on first install).
            manifest["stock"]["fccompile_real_live"] = {
                "file": live.name,
                "sha256": sha256(live),
            }
    manifest["rollback"] = {
        "wrapper_park": "park live fccompile_external.exe before publish (see publish_live.py)",
        "asar_stock_backup": stock.name
        if not args.skip_asar
        else "app.asar.stock-d3105967",
        "loader_patchmods": "delete LocalData/Utilities/_patchmods to disable the loader",
    }
    rel_dir = (
        ROOT / "asar-patches" / "out-spec2"
        if args.local_manifest
        else ROOT / "releases"
    )
    rel_dir.mkdir(parents=True, exist_ok=True)
    rel_path = rel_dir / f"v{version}.json"
    rel_path.write_text(json.dumps(manifest, indent=2) + chr(10), encoding="utf-8")
    print("wrote", rel_path)


if __name__ == "__main__":
    main()
