"""Run the verification battery: go vet/test, spec validation, asar rebuild vs manifest, COW test, node syntax checks."""
# Verify the repo: go vet/test, spec validation, asar rebuild vs release manifest, node syntax, COW test.
# Usage: python scripts/verify_all.py [--skip-asar]
import json, pathlib, subprocess, sys
ROOT = pathlib.Path(__file__).resolve().parent.parent
FAILED = []
def step(name, args, cwd):
    """Run one verification step, print PASS/FAIL, and collect failures."""
    print(f"== {name} ==", flush=True)
    r = subprocess.run([str(a) for a in args], cwd=str(cwd))
    ok = r.returncode == 0
    print(("PASS " if ok else "FAIL ") + name, flush=True)
    if not ok:
        FAILED.append(name)
    return ok
def main():
    """Execute all verification steps; exit 1 if any failed."""
    wdir = ROOT / "fccompile-wrapper"
    adir = ROOT / "asar-patches"
    step("go vet", ["go", "vet", "./..."], wdir)
    step("go test", ["go", "test", "./..."], wdir)
    step("validate specs", [sys.executable, "tools/validate_specs.py"], adir)
    if "--skip-asar" not in sys.argv:
        ver = (ROOT / "VERSION").read_text(encoding="utf-8").strip()
        man_path = ROOT / "releases" / f"v{ver}.json"
        expected = None
        if man_path.exists():
            expected = json.loads(man_path.read_text(encoding="utf-8"))["artifacts"]["app_asar_final3"]["sha256"]
        ok = step("build asar final3 (verify)", [sys.executable, "tools/build_asar.py",
                    "--exclude", "cache-server-v2", "--out", "out-spec2/app.verify.asar"], adir)
        if ok and expected:
            import hashlib
            got = hashlib.sha256((adir / "out-spec2" / "app.verify.asar").read_bytes()).hexdigest()
            if got == expected:
                print("PASS asar hash matches release manifest")
            else:
                print(f"FAIL asar hash {got} != manifest {expected}")
                FAILED.append("asar hash")
        step("gen cow test", [sys.executable, "tests/gen_cow_test.py"], adir)
        step("cow test", ["node", "out-spec2/cow-test.mjs"], adir)
        for f in ("background.js", "js/common~E.09b29c2c.js", "js/common~.2f85043b.js",
                  "js/gameview.ca581945.js", "js/6907.2ccb9400.js", "js/common~EGD.b50e4727.js"):
            p = adir / "out-spec2" / "extracted" / f
            if p.exists():
                step(f"node --check {f}", ["node", "--check", p], adir)
    print("RESULT:", "FAIL " + ",".join(FAILED) if FAILED else "ALL PASS")
    return 1 if FAILED else 0
if __name__ == "__main__":
    sys.exit(main())
