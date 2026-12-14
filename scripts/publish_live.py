"""Publish built v2 artifacts to the live Studio install (dry-run by default).

Usage: python scripts/publish_live.py [--what wrapper|asar|loader|all] [--execute]

  wrapper  wrapper/fccompile_wrapper.exe -> release/fccompile_external.exe
           (live binary parked as fccompile_external_<prev-sha8>.exe first)
  asar     asar-patches/out-spec2/app.candidate.asar -> resources/app.asar
           (spec-built candidate; live backed up to app.asar.pre-<sha8>)
  loader   asar-loader/out/app.loader-dedupe.asar -> resources/app.asar,
           plus _patchmods sync into LocalData/Utilities/_patchmods
           (behavior modules; live backed up the same way)
  all      wrapper + loader (the v2 production pair)

Every artifact is SHA256-checked against releases/v<VERSION>.json before
anything is copied. Nothing is written without --execute.
"""

import argparse
import hashlib
import json
import os
import pathlib
import shutil
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent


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


def running(image):
    """Report whether a process image is currently running (Windows tasklist)."""
    r = subprocess.run(
        ["tasklist", "/FI", f"IMAGENAME eq {image}", "/NH"],
        capture_output=True,
        text=True,
        errors="replace",
    )
    return image in (r.stdout or "")


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument(
        "--what", choices=["wrapper", "asar", "loader", "all"], default="all"
    )
    ap.add_argument(
        "--execute", action="store_true", help="actually copy (default: dry-run)"
    )
    ap.add_argument("--local-manifest", action="store_true")
    args = ap.parse_args()

    ver = (ROOT / "VERSION").read_text(encoding="utf-8").strip()
    man_path = ROOT / "releases" / f"v{ver}.json"
    if args.local_manifest:
        man_path = ROOT / "asar-patches" / "out-spec2" / f"v{ver}.json"
    if not man_path.exists():
        raise SystemExit(
            f"release manifest not found: {man_path} (run scripts/build_all.py first)"
        )
    man = json.loads(man_path.read_text(encoding="utf-8"))
    arts = man.get("artifacts", {})
    studio = studio_dir()
    release_dir = (
        studio / "resources" / "LocalData" / "Utilities" / "UGCLanguage" / "release"
    )
    print(f"publish v{ver} what={args.what} execute={args.execute} studio={studio}")

    def checked(key, src):
        if key not in arts:
            raise SystemExit(f"manifest has no artifact {key!r}; rebuild first")
        if not src.exists():
            raise SystemExit(f"artifact missing: {src} (rebuild first)")
        want = arts[key]["sha256"]
        got = sha256(src)
        assert got == want, f"{key}: built {got} != manifest {want} (rebuild first)"
        return want

    # Pinned SHA-256 of the genuine compiler (releases/v1.0.22.json
    # stock.fccompile_real). Used only to recognise a pristine stock
    # install that has no .real.exe sibling yet.
    REAL_COMPILER_SHA256 = (
        "a5d003dd8319428d4a5c9630689c0b832ac875c9a058c5fa4bb6c8e72816c970"
    )
    if args.what in ("all", "asar", "loader"):
        checked(
            "app_asar_candidate",
            ROOT / "asar-patches" / "out-spec2" / "app.candidate.asar",
        )
        if args.execute and running("Craftland Studio.exe"):
            raise SystemExit("Close Craftland Studio before installing.")
    if args.what in ("wrapper", "all"):
        target = release_dir / "fccompile_external.exe"
        real_sibling = release_dir / "fccompile_external.real.exe"
        src = ROOT / "wrapper" / "fccompile_wrapper.exe"
        want = checked("fccompile_wrapper", src)
        mode = arts.get("fccompile_wrapper", {}).get("mode", "off(unknown)")
        if args.execute and running("fccompile_external.exe"):
            raise SystemExit("fccompile is running now; aborting wrapper publish")
        if not target.exists():
            raise SystemExit(
                f"live compiler not found at {target}; refusing to guess the layout"
            )
        old = sha256(target)[:8]
        if real_sibling.exists() and sha256(real_sibling) != REAL_COMPILER_SHA256:
            raise SystemExit("Unexpected genuine compiler hash")
        if not real_sibling.exists():
            # Fresh stock install: the live exe IS the real compiler. The
            # wrapper resolves its sibling fccompile_external.real.exe, so
            # park the genuine compiler there first (copy, never move --
            # the live path keeps a working compiler until the swap).
            if sha256(target) != REAL_COMPILER_SHA256:
                raise SystemExit(
                    "no fccompile_external.real.exe sibling and the live exe is not "
                    "the pinned genuine compiler; refusing to guess which file is real"
                )
            print(
                f" wrapper: fresh stock install -- parking genuine compiler as fccompile_external.real.exe"
            )
            if args.execute:
                shutil.copy2(str(target), str(real_sibling))
                assert sha256(real_sibling) == REAL_COMPILER_SHA256
                print(" genuine compiler parked:", sha256(real_sibling))
        print(
            f" wrapper (mode={mode}): {old} -> {want[:12]} (live parked as fccompile_external_{old}.exe)"
        )
        if args.execute:
            shutil.copy2(
                str(target), str(release_dir / f"fccompile_external_{old}.exe")
            )
            import stat

            mode_bits = target.stat().st_mode
            try:
                target.chmod(mode_bits | stat.S_IWRITE)
                shutil.copyfile(src, target)
            finally:
                target.chmod(mode_bits)
            assert sha256(target) == want
            print(" wrapper installed:", sha256(target))

    if args.what in ("asar", "loader", "all"):
        # Both modes install the COMBINED production candidate (loader
        # bootstrap + static specs in one asar). '--what loader'/'all'
        # additionally syncs the external _patchmods behavior modules;
        # '--what asar' installs the same combined file without syncing.
        key, src = (
            "app_asar_candidate",
            ROOT / "asar-patches" / "out-spec2" / "app.candidate.asar",
        )
        label = "asar (loader+specs)" if args.what != "asar" else "asar (combined)"
        want = checked(key, src)
        target = studio / "resources" / "app.asar"
        if args.execute and running("Craftland Studio.exe"):
            raise SystemExit(
                "Studio is running; close it completely before publishing app.asar"
            )
        old = sha256(target)[:8] if target.exists() else "none"
        print(f" {label}: {old} -> {want[:12]} (live backed up as app.asar.pre-{old})")
        if args.execute:
            if target.exists():
                shutil.copy2(
                    str(target), str(studio / "resources" / f"app.asar.pre-{old}")
                )
            shutil.copy2(str(src), str(target))
            assert sha256(target) == want
            print(f" {label} installed:", sha256(target))
        if args.what in ("loader", "all"):
            dest = studio / "resources" / "LocalData" / "Utilities" / "_patchmods"
            print(
                f" _patchmods -> {dest} (sync_patchmods.py --allow-live {'--apply' if args.execute else '(dry-run)'})"
            )
            if args.execute:
                r = subprocess.run(
                    [
                        sys.executable,
                        "tools/sync_patchmods.py",
                        "--dest",
                        str(dest),
                        "--allow-live",
                        "--apply",
                    ],
                    cwd=str(ROOT / "asar-loader"),
                )
                if r.returncode != 0:
                    raise SystemExit(f"sync_patchmods failed ({r.returncode})")
            else:
                subprocess.run(
                    [
                        sys.executable,
                        "tools/sync_patchmods.py",
                        "--dest",
                        str(dest),
                        "--allow-live",
                    ],
                    cwd=str(ROOT / "asar-loader"),
                )

    if not args.execute:
        print("dry-run only; add --execute to install")
    return 0


if __name__ == "__main__":
    sys.exit(main())
