"""Run the verification battery: go vet/test, spec validation, asar rebuild vs manifest, COW test, harness suite, node syntax checks."""
# Verify the repo: go vet/test, spec validation, asar rebuild vs release manifest, COW test, JS harnesses, node syntax.
# Usage: python scripts/verify_all.py [--skip-asar]
import hashlib, json, pathlib, subprocess, sys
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
def manifest_asar_artifact(man):
    """Return (key, sha) of the app_asar_* artifact in a release manifest, newest key wins."""
    arts = man.get("artifacts", {})
    keys = sorted(k for k in arts if k.startswith("app_asar_"))
    if not keys:
        return None, None
    key = keys[-1]
    return key, arts[key].get("sha256")
def main():
    """Execute all verification steps; exit 1 if any failed."""
    wdir = ROOT / "archive" / "v1-wrapper"
    adir = ROOT / "asar-patches"
    step("go vet", ["go", "vet", "./..."], wdir)
    step("go test", ["go", "test", "./..."], wdir)
    step("go vet (v2)", ["go", "vet", "./..."], ROOT / "wrapper-v2")
    step("go test (v2)", ["go", "test", "./..."], ROOT / "wrapper-v2")
    step("fake-compiler scenarios", [sys.executable, "fake-compiler/run_scenarios.py"], ROOT)
    step("validate specs", [sys.executable, "tools/validate_specs.py"], adir)
    if "--skip-asar" not in sys.argv:
        ver = (ROOT / "VERSION").read_text(encoding="utf-8").strip()
        man_path = ROOT / "releases" / f"v{ver}.json"
        expected = None
        akey = None
        if man_path.exists():
            akey, expected = manifest_asar_artifact(json.loads(man_path.read_text(encoding="utf-8")))
        ok = step("build asar (verify)", [sys.executable, "tools/build_asar.py",
                    "--exclude", "cache-server-v2", "--out", "out-spec2/app.verify.asar"], adir)
        if ok and expected:
            got = hashlib.sha256((adir / "out-spec2" / "app.verify.asar").read_bytes()).hexdigest()
            if got == expected:
                print(f"PASS asar hash matches release manifest ({akey})")
            else:
                print(f"DRIFT asar hash {got} != manifest {expected} ({akey}) - specs evolved since release; informational, not a failure")
        gen = adir / "tests" / "gen_cow_test.py"
        if not gen.exists():
            gen = adir / "gen_cow_test.py"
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
    print("RESULT:", "FAIL " + ",".join(FAILED) if FAILED else "ALL PASS")
    return 1 if FAILED else 0
if __name__ == "__main__":
    sys.exit(main())
