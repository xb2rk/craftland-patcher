"""Run the verification battery for the v2 layout.

Steps: go vet/test (wrapper/ and the root Go module), fake-compiler scenarios, asar spec
validation, ruff format+check, Python unittests (asar tooling/stock,
audit-release, UI probe), generated schema-doc drift check, loader
node tests (unit + dedupe harness). With asar
enabled (default) it also builds the loader candidate, verifies it
against stock, rebuilds the spec asar and compares it to the release
manifest (drift is informational), and runs the JS harnesses.

Usage: python scripts/verify_all.py [--skip-asar] [--legacy] [--verify-name NAME]

--legacy additionally runs the archived v1 wrapper tests
(archive/v1-wrapper/); v1 is frozen at tag v1.0.22 and is not part of
the default gate.
"""

import argparse
import hashlib
import json
import pathlib
import shutil
import subprocess
import sys

if __package__:
    from . import build_all
else:
    import build_all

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
    ap.add_argument(
        "--verify-name",
        default="app.verify.asar",
        help="candidate filename inside out-spec2 if an earlier ASAR is open",
    )
    args = ap.parse_args()
    if (
        pathlib.PureWindowsPath(args.verify_name).name != args.verify_name
        or ":" in args.verify_name
        or not args.verify_name.endswith(".asar")
    ):
        ap.error("--verify-name must be an .asar filename without a directory")
    candidate = pathlib.Path("out-spec2") / args.verify_name

    wdir = ROOT / "wrapper"
    step("go vet (wrapper)", ["go", "vet", "./..."], wdir)
    step("go test (wrapper)", ["go", "test", "./..."], wdir)
    # Root Go module (rebuild-go-tooling): asar/specs/release libs +
    # crafttool. Nested modules (wrapper/, fake-compiler/) are excluded
    # from ./... by Go's module rules, so this covers only the new code.
    step("go vet (root module)", ["go", "vet", "./..."], ROOT)
    step("go test (root module)", ["go", "test", "./..."], ROOT)
    step(
        "crafttool asar validate",
        ["go", "run", "./cmd/crafttool", "asar", "validate"],
        ROOT,
    )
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
        step("python lint (ruff)", ["ruff", "check", "."], ROOT)
    else:
        print("SKIP python format/lint (ruff not installed; pip install ruff)")
    step(
        "python unittests (asar tooling/stock)",
        [
            sys.executable,
            "-m",
            "unittest",
            "discover",
            "-s",
            "tests",
            "-p",
            "test_*.py",
        ],
        ROOT / "asar-patches",
    )
    step(
        "python unittests (audit release)",
        [sys.executable, "scripts/test_audit_release.py"],
        ROOT,
    )
    step(
        "python unittests (ui probe)",
        [sys.executable, "scripts/test_ui_probe.py"],
        ROOT,
    )
    step(
        "generated schema-doc (crafttool gen schema-doc --check)",
        ["go", "run", "./cmd/crafttool", "gen", "schema-doc", "--check"],
        ROOT,
    )
    step(
        "generated loader spec (crafttool loader gen-spec --check)",
        ["go", "run", "./cmd/crafttool", "loader", "gen-spec", "--check"],
        ROOT,
    )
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
        stock = build_all.find_stock_asar(allow_missing=True)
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
            staging = build_all.stage_combined_specs()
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
                    str(candidate),
                ],
                adir,
            )
            if ok and expected:
                got = hashlib.sha256((adir / candidate).read_bytes()).hexdigest()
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
