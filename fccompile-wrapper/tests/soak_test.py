#!/usr/bin/env python3
"""Soak test for the fccompile wrapper (fccompile_wrapper.exe).

Runs --cycles cycles (default 20) with a fixed seed (default 42). Each cycle
picks one operation at random and runs the wrapper on the fixture:

  comment       append a comment line to a random .fcg from a fixed list
                (Client_ZombieVisual / Server_UIChangelog / PlantStats,
                whichever exist in the fixture)
  prefab        append a newline to a .prefab (at most 2 in the whole soak;
                forces a full compile via the registration gate)
  create_clone  create a cloned .fcg (graph renamed)
  delete_clone  delete the clone again (at most 1 delete, i.e. at most one
                extra full compile; guards the total full-compile count)

Full compiles are therefore bounded: 1 baseline + <=2 prefab + <=1 delete
<= 4, which should keep the expected total runtime under 10 minutes.

Every cycle asserts exit==0 and a verdict in {HIT, PASS, baseline-stored,
fallback-*}. One documented extension: a prefab cycle normally produces NO
new shadow-log line (the registration gate blocks HIT/merge before any
verdict is logged, then a full compile stores a new RegHash), so such a
cycle is accepted when the snapshot RegHash changed and the verdict is not
PASS/HIT. The soak stops at the first failing cycle (fail-fast), restores
every touched fixture file from in-memory backups in a finally block, and
prints the verdict distribution plus per-cycle wall times.

Configuration (environment, CLI flags override environment):
  FCC_WRAPPER_EXE   wrapper exe. Default: <repo>/fccompile-wrapper/
                    fccompile_wrapper.exe, derived from this script's location.
  FCC_FIXTURE_DIR   fixture project dir. Default:
                    <Temp>/opencode/craftland-perf/wrapper-test/projUi.
  FCC_TESTLOCAL     cache/test-local dir. Default: <Temp>/fcc-wrapper-tests-<pid>.
  FCC_REAL_EXE      optional real compiler exe for wrapper staging.
  FCC_EDITORGEN_GOOD optional editorGen-good snapshot dir.

No Godot/editor is started. The fixture in Temp is modified during the run
and restored byte-for-byte afterwards.
"""

import argparse
import hashlib
import json
import os
import random
import re
import shutil
import subprocess
import sys
import tempfile
import time
import traceback
from collections import Counter
from pathlib import Path

SCRIPT_DIR = Path(__file__).resolve().parent
REPO_WRAPPER_DIR = SCRIPT_DIR.parent
ARGS = [
    "-i", "Assets",
    "-o", "Temp/UGCLanguage/compiled",
    "-e", "Temp/UGCLanguage/editorGen",
    "-s", "Temp/UGCLanguage/editorGen/EditorGenSymbol.json",
    "-g", "-bnd", "-----------boundary-----------", "-d",
]
NAMED_FCG_RELS = [
    "Assets/Scripts/Components/Client_ZombieVisual.fcg",
    "Assets/Scripts/UI/Server_UIChangelog.fcg",
    "Assets/Scripts/Systems/Stats/PlantStats.fcg",
]
CLONE_SOURCE_REL = "Assets/Scripts/Triggers/Server_GardenInteractionTrigger.fcg"
ALLOWED_VERDICTS = {"HIT", "PASS", "baseline-stored"}


def die_preflight(message):
    """Print a preflight failure message and exit 2."""
    print(f"PREFLIGHT FAIL: {message}", flush=True)
    raise SystemExit(2)


def sha256_of(path):
    """Return the SHA-256 hex digest of a file (empty when unreadable)."""
    h = hashlib.sha256()
    with open(path, "rb") as fh:
        for chunk in iter(lambda: fh.read(1024 * 1024), b""):
            h.update(chunk)
    return h.hexdigest()


def resolve_config(args):
    """Resolve exe/fixture/testlocal/editorGen-good paths from env and CLI."""
    wrapper = Path(args.wrapper or os.environ.get("FCC_WRAPPER_EXE")
                   or REPO_WRAPPER_DIR / "fccompile_wrapper.exe")
    fixture_default = (Path(tempfile.gettempdir()) / "opencode" / "craftland-perf"
                       / "wrapper-test" / "projUi")
    fixture = Path(args.fixture or os.environ.get("FCC_FIXTURE_DIR") or fixture_default)
    testlocal = Path(args.testlocal or os.environ.get("FCC_TESTLOCAL")
                     or Path(tempfile.gettempdir()) / f"fcc-wrapper-tests-{os.getpid()}")
    return wrapper.expanduser(), fixture.expanduser(), testlocal.expanduser()


def sibling_real(wrapper):
    """Return the path of a real-compiler sibling staged next to the wrapper copy."""
    for name in ("fccompile_external.real.exe", "fccompile.exe"):
        cand = wrapper.parent / name
        if cand.is_file():
            return cand
    return None


def real_candidates(fixture, explicit):
    """List candidate locations for the real compiler executable."""
    seen = []
    def add(p):
        """Append a candidate path to the deduped list when set."""
        if p and Path(p) not in seen:
            seen.append(Path(p))
    if explicit:
        add(explicit)
    add(os.environ.get("FCC_REAL_EXE"))
    add(fixture.parent / "release" / "fccompile_external.real.exe")
    add(Path(tempfile.gettempdir()) / "opencode" / "craftland-perf"
        / "wrapper-test" / "release" / "fccompile_external.real.exe")
    for parent in list(fixture.parents)[:4]:
        add(parent / "release" / "fccompile_external.real.exe")
        add(parent / "wrapper-test" / "release" / "fccompile_external.real.exe")
    return seen


def resolve_wrapper(wrapper, fixture, testlocal, explicit_real):
    """Resolve and stage the wrapper executable with its real-compiler siblings."""
    if not wrapper.is_file():
        die_preflight(
            f"wrapper exe not found: {wrapper} "
            f"(set FCC_WRAPPER_EXE or --wrapper; default is derived from this script's location)")
    sib = sibling_real(wrapper)
    if sib is not None:
        print(f"wrapper: {wrapper} (real compiler sibling: {sib.name})", flush=True)
        return wrapper
    candidates = [c for c in real_candidates(fixture, explicit_real) if c.is_file()]
    if not candidates:
        die_preflight(
            f"wrapper {wrapper} has no fccompile_external.real.exe/fccompile.exe sibling "
            f"and no real compiler was found (looked in: "
            f"{', '.join(str(c) for c in real_candidates(fixture, explicit_real))}). "
            f"Set FCC_REAL_EXE to the real compiler exe; the soak then stages a copy "
            f"of wrapper+real exe under FCC_TESTLOCAL/staged-wrapper/ (sources untouched).")
    real_exe = candidates[0]
    stage = testlocal / "staged-wrapper"
    stage.mkdir(parents=True, exist_ok=True)
    staged = stage / wrapper.name
    if not staged.is_file() or staged.stat().st_size != wrapper.stat().st_size \
            or sha256_of(staged) != sha256_of(wrapper):
        shutil.copy2(wrapper, staged)
    real_dst = stage / "fccompile_external.real.exe"
    if not real_dst.is_file() or real_dst.stat().st_size != real_exe.stat().st_size \
            or sha256_of(real_dst) != sha256_of(real_exe):
        shutil.copy2(real_exe, real_dst)
    # The real compiler also loads stdlib streams (StdLibrary.fcc, ...)
    # from beside its own exe, so stage those sibling files too.
    n_stream = 0
    for sibling in sorted(real_exe.parent.iterdir()):
        if sibling.is_file() and sibling.suffix.lower() in (".fcc", ".json", ".bytes"):
            dst = stage / sibling.name
            if not dst.exists() or dst.stat().st_size != sibling.stat().st_size:
                shutil.copy2(sibling, dst)
            n_stream += 1
    print(f"wrapper: {wrapper} has no real-exe sibling -> staged copy {staged} "
          f"+ real compiler {real_dst} (from {real_exe}) + {n_stream} sibling stream file(s); "
          f"sources untouched", flush=True)
    return staged


def find_editorGen_good(fixture, explicit):
    """Locate the editorGen-good fixture directory in the Temp workspace."""
    def ok(p):
        """True when the candidate is an existing directory."""
        return p is not None and Path(p).is_dir()
    for cand in (explicit, os.environ.get("FCC_EDITORGEN_GOOD"),
                 fixture / "editorGen-good", fixture.parent / "editorGen-good"):
        if ok(cand):
            return Path(cand)
    workspace = Path(tempfile.gettempdir()) / "opencode" / "craftland-perf"
    found = []
    if workspace.is_dir():
        for root, dirs, _files in os.walk(workspace):
            rel = Path(root).relative_to(workspace)
            if len(rel.parts) > 5:
                dirs[:] = []
                continue
            for d in list(dirs):
                if d == "editorGen-good":
                    found.append(Path(root) / d)
    return sorted(found)[0] if found else None


def find_asset(proj, rel):
    """Find the first fixture asset matching a relative suffix."""
    direct = proj / rel
    if direct.is_file():
        return direct
    hits = sorted((proj / "Assets").rglob(Path(rel).name)) if (proj / "Assets").is_dir() else []
    return hits[0] if hits else None


class Backups:
    def __init__(self):
        """Init the backup store for the tracked fixture files."""
        self.files = {}

    def snap(self, path):
        """Snapshot current contents and mtimes of tracked files."""
        path = Path(path)
        if path not in self.files:
            if path.exists():
                st = path.stat()
                self.files[path] = (path.read_bytes(), st.st_atime_ns, st.st_mtime_ns)
            else:
                self.files[path] = (None, 0, 0)

    def restore_all(self):
        """Restore all tracked files to their snapshotted contents."""
        problems = []
        for path, (data, atime_ns, mtime_ns) in reversed(list(self.files.items())):
            try:
                if data is None:
                    if path.exists():
                        path.unlink()
                else:
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_bytes(data)
                    os.utime(path, ns=(atime_ns, mtime_ns))
            except OSError as exc:
                problems.append(f"{path}: {exc}")
        return problems

    def verify(self):
        """True when tracked files are byte-identical to the snapshot."""
        bad = []
        for path, (data, _a, _m) in self.files.items():
            cur = path.read_bytes() if path.exists() else None
            if cur != data:
                bad.append(str(path))
        return bad


class Runner:
    def __init__(self, wrapper, fixture, testlocal, good, timeout):
        """Init the runner with the resolved test config."""
        self.wrapper = wrapper
        self.proj = fixture
        self.testlocal = testlocal
        self.good = good
        self.timeout = timeout
        self.cache_root = testlocal / "craftland-fccompile-cache"
        self.egen = fixture / "Temp" / "UGCLanguage" / "editorGen"
        self.compiled = fixture / "Temp" / "UGCLanguage" / "compiled"

    @staticmethod
    def _unlink_retry(path):
        # Windows/AV can hold a just-written compiled file briefly; retry.
        """Unlink a path with retries (Windows handle contention)."""
        for attempt in range(12):
            try:
                path.unlink()
                return
            except PermissionError:
                if attempt == 11:
                    raise
                time.sleep(0.5)

    def reset_state(self):
        """Reset fixture compiled/editorGen state before a wrapper run."""
        if self.compiled.is_dir():
            for entry in self.compiled.iterdir():
                if entry.is_file() or entry.is_symlink():
                    self._unlink_retry(entry)
        if self.good is not None:
            for attempt in range(4):
                try:
                    if self.egen.exists():
                        shutil.rmtree(self.egen)
                    break
                except OSError:
                    if attempt == 3:
                        raise
                    time.sleep(1.0)
            shutil.copytree(self.good, self.egen)
        else:
            self.egen.mkdir(parents=True, exist_ok=True)
        for entry in self.proj.iterdir():
            if entry.is_file() and entry.name.endswith(".fcc"):
                self._unlink_retry(entry)

    def shadow_records(self):
        """Read all shadow-log records from the test cache."""
        path = self.cache_root / "shadow-log.jsonl"
        records = []
        if path.is_file():
            for line in path.read_text(encoding="utf-8", errors="replace").splitlines():
                try:
                    records.append(json.loads(line))
                except ValueError:
                    pass
        return records

    def reghashes(self):
        """Return the set of RegHash values present in snapshot metas."""
        out = set()
        if self.cache_root.is_dir():
            for meta_path in self.cache_root.glob("*/meta.json"):
                try:
                    meta = json.loads(meta_path.read_text(encoding="utf-8", errors="replace"))
                except (ValueError, OSError):
                    continue
                if meta.get("Cwd") == str(self.proj) and meta.get("RegHash"):
                    out.add(meta["RegHash"])
        return out

    def run_wrapper(self, label):
        """Run the wrapper once on the fixture and return exit/wall/verdict."""
        self.reset_state()
        before = len(self.shadow_records())
        reg_before = self.reghashes()
        env = dict(os.environ)
        env.pop("FCC_STUB_SERVE", None)
        env.pop("FCC_STUB_SHADOW", None)
        env["FCC_WRAPPER_DEBUG"] = "1"
        env["LOCALAPPDATA"] = str(self.testlocal)
        t0 = time.time()
        exit_code, stdout, stderr = None, "", ""
        try:
            proc = subprocess.run([str(self.wrapper)] + ARGS, cwd=self.proj,
                                  capture_output=True, text=True, errors="replace",
                                  env=env, timeout=self.timeout)
            exit_code, stdout, stderr = proc.returncode, proc.stdout, proc.stderr
        except subprocess.TimeoutExpired as exc:
            stdout = (exc.stdout or b"").decode("utf-8", "replace") if isinstance(exc.stdout, bytes) else (exc.stdout or "")
            stderr = (exc.stderr or b"").decode("utf-8", "replace") if isinstance(exc.stderr, bytes) else (exc.stderr or "")
        wall = time.time() - t0
        records = self.shadow_records()
        verdict = records[-1].get("verdict", "<none>") if len(records) > before else "<none>"
        return {
            "label": label, "exit": exit_code, "wall": wall, "verdict": verdict,
            "stdout": stdout, "stderr": stderr,
            "reghash_changed": bool(self.reghashes() - reg_before),
            "new_records": len(records) - before,
        }


def append_bytes(path, extra):
    """Append raw bytes to a file."""
    data = path.read_bytes()
    if data and not data.endswith(b"\n"):
        data += b"\n"
    path.write_bytes(data + extra)


def make_clone(proj, backups, tag="FccSoakClone"):
    """Create the clone .fcg fixture file from a source graph file."""
    src = find_asset(proj, CLONE_SOURCE_REL)
    if src is None:
        for hit in sorted((proj / "Assets").rglob("*.fcg")):
            if re.search(rb"(?m)^graph\s+[A-Za-z_]", hit.read_bytes()):
                src = hit
                break
    if src is None:
        raise RuntimeError("no .fcg with a graph declaration found to clone")
    text = src.read_text(encoding="utf-8", errors="replace")
    match = re.search(r"(?m)^graph\s+([A-Za-z_][A-Za-z0-9_]*)", text)
    if not match:
        raise RuntimeError(f"no graph declaration in {src}")
    new_graph = match.group(1) + tag
    dst = src.parent / (new_graph + ".fcg")
    counter = 2
    while dst.exists():
        dst = src.parent / f"{new_graph}{counter}.fcg"
        counter += 1
    dst.parent.mkdir(parents=True, exist_ok=True)
    backups.snap(dst)
    backups.snap(Path(str(dst) + ".meta"))
    dst.write_text(text.replace(match.group(1), dst.stem), encoding="utf-8")
    return dst


def verdict_allowed(res, op):
    """True when a verdict is in the allowed set for the operation."""
    verdict = res["verdict"]
    if res["exit"] != 0:
        return False
    if verdict in ALLOWED_VERDICTS or verdict.startswith("fallback-"):
        return True
    # Prefab cycle: full compile without a new shadow-log line (see docstring).
    if op == "prefab" and verdict == "<none>" and res["reghash_changed"]:
        return True
    return False


def main(argv=None):
    """Run the sandbox steps/cycles and print the summary table."""
    try:
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
        sys.stderr.reconfigure(encoding="utf-8", errors="replace")
    except (AttributeError, ValueError):
        pass
    parser = argparse.ArgumentParser(
        description="Soak test for fccompile_wrapper.exe "
                    "(env: FCC_WRAPPER_EXE, FCC_FIXTURE_DIR, FCC_TESTLOCAL; "
                    "optional FCC_REAL_EXE, FCC_EDITORGEN_GOOD)")
    parser.add_argument("--wrapper", default=None, help="wrapper exe (overrides FCC_WRAPPER_EXE)")
    parser.add_argument("--fixture", default=None, help="fixture dir (overrides FCC_FIXTURE_DIR)")
    parser.add_argument("--testlocal", default=None, help="test cache dir (overrides FCC_TESTLOCAL)")
    parser.add_argument("--real-exe", default=None, help="real compiler exe for staging (overrides FCC_REAL_EXE)")
    parser.add_argument("--editorGen-good", default=None, help="editorGen-good dir (overrides FCC_EDITORGEN_GOOD)")
    parser.add_argument("--cycles", type=int, default=20, help="number of cycles (default 20)")
    parser.add_argument("--seed", type=int, default=42, help="random seed (default 42)")
    parser.add_argument("--timeout", type=int, default=900, help="per-run wrapper timeout seconds (default 900)")
    args = parser.parse_args(argv)
    if args.cycles < 1:
        parser.error("--cycles must be >= 1")

    wrapper_src, fixture, testlocal = resolve_config(args)
    if not fixture.is_dir():
        die_preflight(f"fixture dir not found: {fixture} (set FCC_FIXTURE_DIR or --fixture)")
    if not (fixture / "Assets").is_dir():
        die_preflight(f"fixture has no Assets/ dir: {fixture}")
    testlocal.mkdir(parents=True, exist_ok=True)
    wrapper = resolve_wrapper(wrapper_src, fixture, testlocal, args.real_exe)
    good = find_editorGen_good(fixture, args.editorGen_good)
    if good is None:
        print("WARN: editorGen-good not found in Temp workspace; "
              "skipping editorGen reset (compiled dir still cleared)", flush=True)
    else:
        print(f"editorGen-good: {good}", flush=True)
    named = [p for p in (find_asset(fixture, rel) for rel in NAMED_FCG_RELS) if p is not None]
    if not named:
        die_preflight("none of the fixed soak .fcg files exist in the fixture: "
                      + ", ".join(NAMED_FCG_RELS))
    prefabs = sorted((fixture / "Assets").rglob("*.prefab"))
    if not prefabs:
        die_preflight("no .prefab found under fixture Assets/")
    prefab = prefabs[0]
    print(f"fixture: {fixture}\ntestlocal: {testlocal}\ncycles: {args.cycles} seed: {args.seed}"
          f"\nnamed .fcg: {[str(p.relative_to(fixture)) for p in named]}"
          f"\nprefab: {prefab.relative_to(fixture)}", flush=True)

    runner = Runner(wrapper, fixture, testlocal, good, args.timeout)
    backups = Backups()
    # Snapshot every file this soak may touch BEFORE the first wrapper run
    # (the real compiler can rewrite source files during a compile; restore
    # must return the fixture to its exact pre-soak state).
    for path in list(named) + [prefab]:
        backups.snap(path)
    rng = random.Random(args.seed)
    rows = []
    prefab_touches = 0
    clone_deletes = 0
    clone_path = None
    failed = False
    soak_t0 = time.time()
    try:
        for cycle in range(1, args.cycles + 1):
            ops = ["comment"]
            if prefab_touches < 2:
                ops.append("prefab")
            if clone_path is None:
                ops.append("create_clone")
            elif clone_deletes < 1:
                ops.append("delete_clone")
            op = rng.choice(ops)
            detail = ""
            if op == "comment":
                target = rng.choice(named)
                backups.snap(target)
                append_bytes(target, f"// fccwrap-soak cycle={cycle} seed={args.seed}\n".encode("utf-8"))
                detail = str(target.relative_to(fixture))
            elif op == "prefab":
                prefab_touches += 1
                backups.snap(prefab)
                append_bytes(prefab, b"\n")
                detail = f"{prefab.relative_to(fixture)} touch#{prefab_touches}"
            elif op == "create_clone":
                clone_path = make_clone(fixture, backups)
                detail = str(clone_path.relative_to(fixture))
            else:  # delete_clone
                detail = str(clone_path.relative_to(fixture))
                clone_path.unlink()
                clone_path = None
                clone_deletes += 1
            res = runner.run_wrapper(f"cycle-{cycle}-{op}")
            ok = verdict_allowed(res, op)
            verdict_label = res["verdict"]
            if op == "prefab" and verdict_label == "<none>" and res["reghash_changed"]:
                verdict_label = "<none:full-compile,reghash-changed>"
            print(f"| cycle {cycle:<3} | op={op:<12} | exit={str(res['exit']):<5} "
                  f"| wall={res['wall']:6.1f}s | verdict={verdict_label:<34} "
                  f"| {'PASS' if ok else 'FAIL'} | {detail}", flush=True)
            rows.append((cycle, op, res["exit"], res["wall"], verdict_label, ok))
            if not ok:
                failed = True
                tail = (res["stderr"] or res["stdout"] or "")[-600:].replace("\n", " | ")
                print(f"SOAK FAIL at cycle {cycle} (op={op}, exit={res['exit']}, "
                      f"verdict={res['verdict']}); stopping fail-fast. output tail: {tail}", flush=True)
                break
    except Exception:  # noqa: BLE001 - restore in finally, then report FAIL
        traceback.print_exc()
        print("SOAK ERROR: unexpected exception (fixture is restored in finally)", flush=True)
        failed = True
    finally:
        problems = backups.restore_all()
        mismatched = backups.verify()
        if problems:
            print(f"RESTORE PROBLEMS: {problems}", flush=True)
            failed = True
        if mismatched:
            print(f"RESTORE MISMATCH (files differ from backup): {mismatched}", flush=True)
            failed = True
        else:
            print(f"fixture restore: OK ({len(backups.files)} backed-up file(s) byte-identical)", flush=True)

    total_wall = time.time() - soak_t0
    distribution = Counter(r[4] for r in rows)
    print("=" * 100, flush=True)
    print("verdict distribution:", dict(sorted(distribution.items())), flush=True)
    print("per-cycle wall (s):", ", ".join(f"{r[0]}:{r[3]:.1f}" for r in rows) or "(none)", flush=True)
    print(f"cycles completed: {len(rows)}/{args.cycles}; prefab touches: {prefab_touches}; "
          f"clone deletes: {clone_deletes}; total wall: {total_wall:.1f}s", flush=True)
    passed = not failed and len(rows) == args.cycles and all(r[5] for r in rows)
    print(f"SUMMARY: {'PASS' if passed else 'FAIL'}", flush=True)
    return 0 if passed else 1


if __name__ == "__main__":
    raise SystemExit(main())
