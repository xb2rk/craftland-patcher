"""Run the verification battery for the v2 layout.

Steps: go vet/test (wrapper/), fake-compiler scenarios, asar spec
validation, loader node tests (unit + dedupe harness). With asar
enabled (default) it also builds the loader candidate, verifies it
against stock, rebuilds the spec asar and compares it to the release
manifest (drift is informational), and runs the JS harnesses.

Usage: python scripts/verify_all.py [--skip-asar] [--legacy]

--legacy additionally runs the archived v1 wrapper tests
(archive/v1-wrapper/); v1 is frozen at tag v1.0.22 and is not part of
the default gate.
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
FAILED = []
SKIPPED = []


def step(name, args, cwd):
    print(f"== {name} ==", flush=True)
    r = subprocess.run([str(a) for a in args], cwd=str(cwd))
    ok = r.returncode == 0
    print(("PASS " if ok else "FAIL ") + name, flush=True)
    if not ok:
        FAILED.append(name)
    return ok


def manifest_asar_artifact(man):
    """Return (key, sha) of the spec-built asar artifact in a release manifest.

    Prefers the current key name (app_asar_candidate); falls back to the
    newest app_asar_* key for older manifest shapes (app_asar_finalNN).
    The loader artifact (app_asar_loader) is verified separately by the
    loader candidate steps and must not be compared against specs builds.
    """
    arts = man.get("artifacts", {})
    if "app_asar_candidate" in arts:
        return "app_asar_candidate", arts["app_asar_candidate"].get("sha256")
    keys = sorted(
        k for k in arts if k.startswith("app_asar_") and k != "app_asar_loader"
    )
    if not keys:
        return None, None
    key = keys[-1]
    return key, arts[key].get("sha256")


def stock_asar():
    env = os.environ.get("CRAFTLAND_STOCK_ASAR")
    if env and pathlib.Path(env).exists():
        return pathlib.Path(env)
    studio = os.environ.get("CRAFTLAND_STUDIO_DIR") or str(
        pathlib.Path(os.environ.get("LOCALAPPDATA", ""))
        / "Programs"
        / "Craftland Studio"
    )
    res = pathlib.Path(studio) / "resources"
    for name in ("app.asar.stock-d3105967", "app.asar"):
        if (res / name).exists():
            return res / name
    return None


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument(
        "--skip-asar",
        action="store_true",
        help="skip stock-dependent asar builds (loader node tests still run)",
    )
    ap.add_argument(
        "--legacy", action="store_true", help="also test the archived v1 wrapper"
    )
    args = ap.parse_args()

    wdir = ROOT / "wrapper"
    step("go vet (wrapper)", ["go", "vet", "./..."], wdir)
    step("go test (wrapper)", ["go", "test", "./..."], wdir)
    step(
        "fake-compiler scenarios",
        [sys.executable, "fake-compiler/run_scenarios.py"],
        ROOT,
    )
    step(
        "validate specs",
        [sys.executable, "tools/validate_specs.py"],
        ROOT / "asar-patches",
    )
    if shutil.which("ruff"):
        step("python format (ruff)", ["ruff", "format", "--check", "."], ROOT)
    else:
        print("SKIP python format (ruff not installed; pip install ruff)")
    step(
        "loader tests (node)",
        ["node", "tools/test_loader_proto.js"],
        ROOT / "asar-loader",
    )
    step(
        "loader dedupe harness (node)",
        ["node", "tools/test_compile_dedupe.js"],
        ROOT / "asar-loader",
    )
    step(
        "loader freeze-guard harness (node)",
        ["node", "tools/test_freeze_guard.js"],
        ROOT / "asar-loader",
    )
    step(
        "loader read-probe harness (node)",
        ["node", "tools/test_read_probe.js"],
        ROOT / "asar-loader",
    )
    if args.legacy:
        step(
            "go vet (v1 legacy)",
            ["go", "vet", "./..."],
            ROOT / "archive" / "v1-wrapper",
        )
        step(
            "go test (v1 legacy)",
            ["go", "test", "./..."],
            ROOT / "archive" / "v1-wrapper",
        )

    if not args.skip_asar:
        stock = stock_asar()
        if stock is None:
            SKIPPED.append("asar builds (no stock app.asar found)")
            print(
                "SKIP asar builds: no stock app.asar found "
                "(set CRAFTLAND_STOCK_ASAR or CRAFTLAND_STUDIO_DIR)"
            )
        else:
            ldir = ROOT / "asar-loader"
            if step(
                "build loader candidate",
                [
                    sys.executable,
                    "tools/build_loader_proto.py",
                    "--base",
                    stock,
                    "--out",
                    "out/app.loader-dedupe.asar",
                ],
                ldir,
            ):
                step(
                    "verify loader candidate",
                    [
                        sys.executable,
                        "tools/verify_candidate.py",
                        "--stock",
                        stock,
                        "--candidate",
                        "out/app.loader-dedupe.asar",
                    ],
                    ldir,
                )
            step(
                "loader anchors",
                [sys.executable, "tools/verify_anchors.py", "--stock", stock],
                ldir,
            )

            ver = (ROOT / "VERSION").read_text(encoding="utf-8").strip()
            man_path = ROOT / "releases" / f"v{ver}.json"
            expected = None
            akey = None
            if man_path.exists():
                akey, expected = manifest_asar_artifact(
                    json.loads(man_path.read_text(encoding="utf-8"))
                )
            adir = ROOT / "asar-patches"
            # Build the same COMBINED candidate build_all.py ships
            # (static specs + loader spec) so the manifest hash compare
            # below is against app_asar_candidate.
            sys.path.insert(0, str(ROOT / "scripts"))
            import build_all as _ba  # noqa: E402

            staging = _ba.stage_combined_specs()
            ok = step(
                "build asar (verify)",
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
                    "out-spec2/app.verify.asar",
                ],
                adir,
            )
            if ok and expected:
                got = hashlib.sha256(
                    (adir / "out-spec2" / "app.verify.asar").read_bytes()
                ).hexdigest()
                if got == expected:
                    print(f"PASS asar hash matches release manifest ({akey})")
                else:
                    print(
                        f"DRIFT asar hash {got} != manifest {expected} ({akey})"
                        " - specs evolved since release; informational, not a failure"
                    )
            gen = adir / "tests" / "gen_cow_test.py"
            if gen.exists():
                step("gen cow test", [sys.executable, gen], adir)
                step("cow test", ["node", "out-spec2/cow-test.mjs"], adir)
            else:
                print("SKIP cow test (gen_cow_test.py not found)")
            hdir = adir / "tests" / "harnesses"
            if hdir.exists():
                for h in sorted(hdir.glob("harness_*.js")):
                    step(f"harness {h.name}", ["node", h], ROOT)
            extracted = adir / "out-spec2" / "extracted"
            if extracted.exists():
                for p in sorted(extracted.rglob("*.js")):
                    step(f"node --check {p.name}", ["node", "--check", p], adir)

    if SKIPPED:
        print("SKIPPED:", ", ".join(SKIPPED))
    print("RESULT:", "FAIL " + ",".join(FAILED) if FAILED else "ALL PASS")
    return 1 if FAILED else 0


if __name__ == "__main__":
    sys.exit(main())
