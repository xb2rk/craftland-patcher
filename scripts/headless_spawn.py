"""Run one canonical fccompile spawn WITHOUT the editor, in a staging copy.

Builds (or reuses) a staging dir under Temp/opencode/headless-spawn/ with:
  proj/    copy of <project>/Assets + Libraries + fcconfig.json
           (+ Temp/UGCLanguage/editorGen copied read-only if present)
  stage/   wrapper exe (baked --mode) + real compiler as
           fccompile_external.real.exe (or the fake compiler)
  cache/   FCC_CACHE_DIR for the staged wrapper (never the live cache)

Then runs exactly the spawn shape the editor uses and prints wall time +
the verdict record(s) from the staged cache's shadow logs. The source
project and the live install are never written. This is the harness for
A/B measurements (e.g. FCC_V2_PARALLEL_ISO=1) and cold-compile profiling
without opening the editor.

Usage:
  python scripts/headless_spawn.py --project <dir> [--mode serve|shadow|off]
      [--compiler real|fake] [--parallel] [--reuse-stage]
  python scripts/headless_spawn.py --project <dir> --compiler fake   # smoke

Exit code: the spawned compiler/wrapper exit code (0 = compiled ok).
"""

import argparse
import os
import pathlib
import shutil
import subprocess
import sys
import time

ROOT = pathlib.Path(__file__).resolve().parent.parent
DEFAULT_STAGE = (
    pathlib.Path.home() / "AppData" / "Local" / "Temp" / "opencode" / "headless-spawn"
)
SPAWN_ARGS = [
    "-i",
    "Assets",
    "-o",
    r"Temp\UGCLanguage\compiled",
    "-e",
    r"Temp\UGCLanguage\editorGen",
    "-s",
    r"Temp\UGCLanguage\editorGen\EditorGenSymbol.json",
    "-g",
    "-bnd",
    "-----------boundary-----------",
    "-d",
]


def studio_real_compiler():
    studio = os.environ.get("CRAFTLAND_STUDIO_DIR") or str(
        pathlib.Path(os.environ.get("LOCALAPPDATA", ""))
        / "Programs"
        / "Craftland Studio"
    )
    rel = (
        pathlib.Path(studio)
        / "resources"
        / "LocalData"
        / "Utilities"
        / "UGCLanguage"
        / "release"
    )
    for name in ("fccompile_external.real.exe", "fccompile_external.exe"):
        cand = rel / name
        if cand.exists():
            # fccompile_external.exe may currently BE the wrapper; the
            # parked genuine compiler is the .real.exe sibling. If only
            # the plain name exists, caller must confirm it's genuine
            # upstream (we cannot distinguish wrapper vs compiler here).
            return cand
    raise SystemExit(f"real compiler not found under {rel}")


def build_wrapper(dest_exe, mode):
    ldflags = "-s -w -X main.wrapperVersion=2.0.0"
    if mode != "off":
        ldflags += f" -X main.defaultWrapperMode={mode}"
    print(f"building wrapper (mode={mode}) -> {dest_exe}", flush=True)
    r = subprocess.run(
        [
            "go",
            "build",
            "-trimpath",
            "-ldflags",
            ldflags,
            "-o",
            str(dest_exe),
            "./cmd/fcwrap",
        ],
        cwd=str(ROOT),
    )
    if r.returncode != 0:
        raise SystemExit(f"go build failed ({r.returncode})")


def stage_project(src, dst, reuse):
    proj = dst / "proj"
    if reuse and (proj / "Assets").is_dir():
        print(f"reusing staged project: {proj}")
        return proj
    if proj.exists():
        shutil.rmtree(proj)
    proj.mkdir(parents=True)
    for name in ("Assets", "Libraries"):
        s = src / name
        if not s.is_dir():
            raise SystemExit(f"required project subdir missing: {s}")
        print(f"copying {name} ...", flush=True)
        shutil.copytree(s, proj / name)
    cfg = src / "fcconfig.json"
    if cfg.exists():
        shutil.copy2(cfg, proj / "fcconfig.json")
    # The editor-generated fcconfig (Temp/UGCLanguage/fcconfig.json)
    # carries the absolute CorePath the compiler resolves
    # StdLibrary.fcc through. Without it the staged compiler falls
    # back to <proj>/StdLibrary.fcc and dies immediately (found by
    # P0 cold-measure run, 2026-12-12).
    ugc_cfg = src / "Temp" / "UGCLanguage" / "fcconfig.json"
    if ugc_cfg.exists():
        ugc_dst = proj / "Temp" / "UGCLanguage" / "fcconfig.json"
        ugc_dst.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(ugc_cfg, ugc_dst)
    egen_src = src / "Temp" / "UGCLanguage" / "editorGen"
    egen_dst = proj / "Temp" / "UGCLanguage" / "editorGen"
    if egen_src.is_dir():
        print("copying editorGen snapshot (read-only source) ...", flush=True)
        shutil.copytree(egen_src, egen_dst)
    else:
        egen_dst.mkdir(parents=True)
    (proj / "Temp" / "UGCLanguage" / "compiled").mkdir(parents=True, exist_ok=True)
    return proj


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--project", required=True, help="source project dir (read-only)")
    ap.add_argument(
        "--mode",
        choices=["serve", "shadow", "off"],
        default="serve",
        help="wrapper mode baked into the staged binary (default: serve)",
    )
    ap.add_argument(
        "--compiler",
        choices=["real", "fake"],
        default="real",
        help="sibling compiler: genuine fccompile (real) or repo fake-compiler",
    )
    ap.add_argument(
        "--parallel",
        action="store_true",
        help="set FCC_V2_PARALLEL_ISO=1 for this spawn (A/B comparisons)",
    )
    ap.add_argument(
        "--reuse-stage",
        action="store_true",
        help="keep existing staged project/cache (A/B second leg)",
    )
    ap.add_argument("--stage-dir", default=str(DEFAULT_STAGE))
    args = ap.parse_args()

    src = pathlib.Path(args.project).resolve()
    stage_root = pathlib.Path(args.stage_dir)
    live_guard = (
        pathlib.Path.home() / "AppData" / "Local" / "Programs" / "Craftland Studio"
    ).resolve()
    if str(src).startswith(str(live_guard)) or str(stage_root).startswith(
        str(live_guard)
    ):
        raise SystemExit("refusing to stage from the live install dir")
    stage_root.mkdir(parents=True, exist_ok=True)
    proj = stage_project(src, stage_root, args.reuse_stage)

    stage_bin = stage_root / "stage"
    stage_bin.mkdir(parents=True, exist_ok=True)
    wrapper_exe = stage_bin / "fccompile_external.exe"
    build_wrapper(wrapper_exe, args.mode)
    if args.compiler == "real":
        real_src = studio_real_compiler()
        # Refuse to stage the wrapper itself as its own "real" compiler:
        # a staged wrapper beside itself would delegate in a loop. The
        # genuine compiler is the .real.exe sibling or the parked copy.
        import hashlib

        h = hashlib.sha256(real_src.read_bytes()).hexdigest()
        if h == hashlib.sha256(wrapper_exe.read_bytes()).hexdigest():
            raise SystemExit(
                "resolved 'real' compiler is the wrapper itself; "
                "park fccompile_external.real.exe first"
            )
        shutil.copy2(real_src, stage_bin / "fccompile_external.real.exe")
        print(f"staged real compiler: {real_src.name} sha256={h[:12]}...")
        # The genuine compiler resolves its core .fcc libraries
        # (StdLibrary.fcc, Math.fcc, ...) relative to its own exe
        # directory — in the editor that directory is the populated
        # release dir. Stage the same core set beside the staged
        # exes or every spawn dies on <proj>/StdLibrary.fcc
        # (found by P0 cold-measure run, 2026-12-12; the earlier
        # fcconfig-copy fix alone was insufficient).
        import json as _json

        core_path = None
        for cfg_name in ("Temp/UGCLanguage/fcconfig.json", "fcconfig.json"):
            cfg_file = src / cfg_name
            if cfg_file.exists():
                try:
                    core_path = _json.loads(cfg_file.read_text(encoding="utf-8")).get(
                        "CorePath"
                    )
                except Exception:
                    core_path = None
                if core_path:
                    break
        if core_path and pathlib.Path(core_path).is_dir():
            copied = 0
            for core_file in pathlib.Path(core_path).iterdir():
                if core_file.suffix.lower() in (".fcc", ".json", ".bytes"):
                    shutil.copy2(core_file, stage_bin / core_file.name)
                    copied += 1
            print(f"staged {copied} core file(s) from CorePath={core_path}")
        else:
            print("warning: CorePath not resolvable; core staging skipped")
    else:
        fake_exe = ROOT / "fake-compiler" / "fccompile_external.real.exe"
        if not fake_exe.exists():
            r = subprocess.run(
                ["go", "build", "-o", str(fake_exe), "./cmd/fakefc"],
                cwd=str(ROOT),
            )
            if r.returncode != 0:
                raise SystemExit("fake-compiler build failed")
        shutil.copy2(fake_exe, stage_bin / "fccompile_external.real.exe")
        print("staged fake compiler")

    cache = stage_root / "cache"
    cache.mkdir(parents=True, exist_ok=True)
    env = dict(os.environ)
    env["FCC_CACHE_DIR"] = str(cache)
    env.pop(
        "FCC_WRAPPER_V2", None
    )  # mode is baked; env must not override the experiment
    if args.parallel:
        env["FCC_V2_PARALLEL_ISO"] = "1"
    print(
        f"spawn (mode={args.mode} parallel={args.parallel} compiler={args.compiler}): "
        f"{wrapper_exe.name} {' '.join(SPAWN_ARGS)}",
        flush=True,
    )
    t0 = time.time()
    proc = subprocess.run([str(wrapper_exe), *SPAWN_ARGS], cwd=str(proj), env=env)
    wall = time.time() - t0
    print(f"exit={proc.returncode} wall={wall:.1f}s")
    for log_name in ("shadow-log.jsonl", "shadow-v2.jsonl"):
        log = cache / log_name
        if log.exists():
            lines = log.read_text(encoding="utf-8", errors="replace").splitlines()
            print(f"--- {log_name} (last record) ---")
            if lines:
                print(lines[-1][:600])
    return proc.returncode


if __name__ == "__main__":
    sys.exit(main())
