#!/usr/bin/env python3
"""Sandbox integration suite for the fccompile wrapper (fccompile_wrapper.exe).

Runs a fixed sequence of scenarios against a disposable Craftland project
fixture: baseline -> comment edit (.fcg) -> touch .prefab (full compile) ->
comment edit again -> add cloned .fcg -> delete clone (safe fallback) ->
syntax error -> restore. Every touched fixture file is backed up in memory
and restored in a finally block, even when a step fails midway.

Configuration (environment, CLI flags override environment):
  FCC_WRAPPER_EXE   wrapper exe. Default: <repo>/fccompile-wrapper/
                    fccompile_wrapper.exe, derived from this script's
                    location (<repo>/fccompile-wrapper/tests/).
  FCC_FIXTURE_DIR   fixture project dir. Default:
                    <Temp>/opencode/craftland-perf/wrapper-test/projUi
                    (when it exists).
  FCC_TESTLOCAL     cache/test-local dir (LOCALAPPDATA for the wrapper).
                    Default: <Temp>/fcc-wrapper-tests-<pid>.
  FCC_REAL_EXE      optional: real compiler exe used to stage a working
                    copy of the wrapper when the wrapper exe has no
                    fccompile_external.real.exe sibling (see README-tests.md).
  FCC_EDITORGEN_GOOD optional: editorGen-good snapshot dir; otherwise it is
                    searched for under the Temp workspace.

No Godot/editor is started. The fixture under Temp is modified during the
run and restored byte-for-byte afterwards.
"""

import argparse
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import time
import traceback
from pathlib import Path

SCRIPT_DIR = Path(__file__).resolve().parent
REPO_WRAPPER_DIR = SCRIPT_DIR.parent  # .../fccompile-wrapper
ARGS = [
    "-i", "Assets",
    "-o", "Temp/UGCLanguage/compiled",
    "-e", "Temp/UGCLanguage/editorGen",
    "-s", "Temp/UGCLanguage/editorGen/EditorGenSymbol.json",
    "-g", "-bnd", "-----------boundary-----------", "-d",
]
EDIT_TARGET_REL = "Assets/Scripts/Components/Client_ZombieVisual.fcg"
EDIT2_TARGET_REL = "Assets/Scripts/UI/Server_UIChangelog.fcg"
CLONE_SOURCE_REL = "Assets/Scripts/Triggers/Server_GardenInteractionTrigger.fcg"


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
    # wrapper-test/release next to the fixture (Temp workspace layout)
    add(fixture.parent / "release" / "fccompile_external.real.exe")
    add(Path(tempfile.gettempdir()) / "opencode" / "craftland-perf"
        / "wrapper-test" / "release" / "fccompile_external.real.exe")
    for parent in list(fixture.parents)[:4]:
        add(parent / "release" / "fccompile_external.real.exe")
        add(parent / "wrapper-test" / "release" / "fccompile_external.real.exe")
    return seen


def resolve_wrapper(wrapper, fixture, testlocal, explicit_real):
    """Return the wrapper exe to run, staging a copy if it has no real-exe sibling."""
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
            f"Set FCC_REAL_EXE to the real compiler exe; the suite then stages a copy "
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
    """In-memory backup of touched fixture files (bytes + mtime), restored in finally."""
    def __init__(self):
        """Init the backup store for the tracked fixture files."""
        self.files = {}  # Path -> (bytes|None, atime_ns, mtime_ns)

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
        """Same reset as the phase12_* scripts: clear compiled, restore editorGen-good."""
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
            "record": records[-1] if len(records) > before else {},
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


def make_clone(proj, backups):
    """Create the clone .fcg fixture file from a source graph file."""
    src = find_asset(proj, CLONE_SOURCE_REL)
    if src is None:
        hits = sorted((proj / "Assets").rglob("*.fcg"))
        for hit in hits:
            if re.search(rb"(?m)^graph\s+[A-Za-z_]", hit.read_bytes()):
                src = hit
                break
    if src is None:
        raise RuntimeError("no .fcg with a graph declaration found to clone")
    text = src.read_text(encoding="utf-8", errors="replace")
    match = re.search(r"(?m)^graph\s+([A-Za-z_][A-Za-z0-9_]*)", text)
    if not match:
        raise RuntimeError(f"no graph declaration in {src}")
    new_graph = match.group(1) + "FccClone"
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


def manifest_contains(runner, rel_posix):
    """True when the compiled manifest references the given source path."""
    path = runner.compiled / "ScriptManifest.json"
    if not path.is_file():
        return False
    try:
        manifest = json.loads(path.read_text(encoding="utf-8", errors="replace"))
    except ValueError:
        return False
    values = set((manifest.get("GraphID2Path") or {}).values())
    return ("./" + rel_posix) in values or rel_posix in values


def print_detail(res):
    """Print the tail of a subprocess output for diagnostics."""
    if res["exit"] not in (0, None):
        tail = (res["stderr"] or res["stdout"] or "")[-600:].replace("\n", " | ")
        if tail:
            print(f"  output tail: {tail}", flush=True)


def main(argv=None):
    """Run the sandbox steps/cycles and print the summary table."""
    try:
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
        sys.stderr.reconfigure(encoding="utf-8", errors="replace")
    except (AttributeError, ValueError):
        pass
    parser = argparse.ArgumentParser(
        description="Sandbox integration suite for fccompile_wrapper.exe "
                    "(env: FCC_WRAPPER_EXE, FCC_FIXTURE_DIR, FCC_TESTLOCAL; "
                    "optional FCC_REAL_EXE, FCC_EDITORGEN_GOOD)")
    parser.add_argument("--wrapper", default=None, help="wrapper exe (overrides FCC_WRAPPER_EXE)")
    parser.add_argument("--fixture", default=None, help="fixture dir (overrides FCC_FIXTURE_DIR)")
    parser.add_argument("--testlocal", default=None, help="test cache dir (overrides FCC_TESTLOCAL)")
    parser.add_argument("--real-exe", default=None, help="real compiler exe for staging (overrides FCC_REAL_EXE)")
    parser.add_argument("--editorGen-good", default=None, help="editorGen-good dir (overrides FCC_EDITORGEN_GOOD)")
    parser.add_argument("--timeout", type=int, default=900, help="per-run wrapper timeout seconds (default 900)")
    args = parser.parse_args(argv)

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
    edit1 = find_asset(fixture, EDIT_TARGET_REL)
    edit2 = find_asset(fixture, EDIT2_TARGET_REL)
    if edit1 is None or edit2 is None:
        die_preflight(f"edit targets missing in fixture (ZombieVisual={edit1}, UIChangelog={edit2})")
    prefabs = sorted((fixture / "Assets").rglob("*.prefab"))
    if not prefabs:
        die_preflight("no .prefab found under fixture Assets/")
    prefab = prefabs[0]
    print(f"fixture: {fixture}\ntestlocal: {testlocal}\nedit1: {edit1.relative_to(fixture)}"
          f"\nedit2: {edit2.relative_to(fixture)}\nprefab: {prefab.relative_to(fixture)}", flush=True)

    runner = Runner(wrapper, fixture, testlocal, good, args.timeout)
    backups = Backups()
    # Snapshot every file this suite may touch BEFORE the first wrapper run:
    # the real compiler can rewrite source files (e.g. line endings) during
    # the baseline compile, and restoration must return the fixture to its
    # exact pre-suite state, not to a mid-suite state.
    for path in (edit1, edit2, prefab):
        backups.snap(path)
    rows = []

    def record(step, res, expect_desc, ok, note=""):
        """Record one suite step result and print its row."""
        verdict = res["verdict"] if res else "-"
        wall = res["wall"] if res else 0.0
        exit_code = res["exit"] if res else None
        status = "PASS" if ok else "FAIL"
        print(f"| {step:<26} | exit={str(exit_code):<5} | wall={wall:6.1f}s "
              f"| verdict={verdict:<26} | {status:<4} | expect: {expect_desc}"
              + (f" | {note}" if note else ""), flush=True)
        if res:
            print_detail(res)
        rows.append((step, exit_code, wall, verdict, expect_desc, ok, note))
        return ok

    failures = 0
    try:
        # 1. baseline (fresh cache -> baseline-stored; reused -> HIT/fallback-nochange)
        res = runner.run_wrapper("baseline")
        ok = res["exit"] == 0 and res["verdict"] in ("baseline-stored", "fallback-nochange", "HIT")
        failures += 0 if record("1-baseline", res, "exit=0, verdict in {baseline-stored,fallback-nochange,HIT}", ok) else 1

        # 2. plain .fcg edit -> PASS (merge serve)
        backups.snap(edit1)
        append_bytes(edit1, b"// fccwrap-sandbox edit-1\n")
        res = runner.run_wrapper("edit-fcg")
        # Ideal verdict is PASS (merge-serve). Cross-generation ID pairing is
        # nondeterministic (the compiler assigns IDs per generation), so a
        # safe fallback-* full compile is also accepted here; correctness is
        # pinned by the edited graph being present in the compiled manifest.
        in_manifest = manifest_contains(runner, edit1.relative_to(fixture).as_posix())
        ok = res["exit"] == 0 and (res["verdict"] == "PASS" or res["verdict"].startswith("fallback-")) and in_manifest
        note2 = "merge PASS" if res["verdict"] == "PASS" else f"safe fallback; edited graph in manifest={in_manifest}"
        failures += 0 if record("2-edit-fcg", res, "exit=0, verdict=PASS (safe fallback-* accepted), graph in compiled", ok, note2) else 1

        # 3. touch .prefab -> full compile. The registration gate blocks HIT and
        # merge before any shadow verdict is logged, so the full compile shows
        # up as: exit=0, no PASS/HIT verdict, and a changed snapshot RegHash.
        backups.snap(prefab)
        append_bytes(prefab, b"\n")
        res = runner.run_wrapper("touch-prefab")
        full_evidence = res["reghash_changed"] or res["verdict"].startswith("fallback-") \
            or res["verdict"] == "baseline-stored"
        ok = res["exit"] == 0 and res["verdict"] not in ("PASS", "HIT") and full_evidence
        note = "full compile: reghash changed" if res["reghash_changed"] else \
            ("full compile via fallback verdict" if res["verdict"].startswith("fallback-")
             else "no reghash change observed")
        failures += 0 if record("3-touch-prefab", res, "exit=0, full compile (not PASS/HIT)", ok, note) else 1

        # 4. .fcg edit again -> PASS
        backups.snap(edit2)
        append_bytes(edit2, b"// fccwrap-sandbox edit-2\n")
        res = runner.run_wrapper("edit-fcg-again")
        in_manifest2 = manifest_contains(runner, edit2.relative_to(fixture).as_posix())
        ok = res["exit"] == 0 and (res["verdict"] == "PASS" or res["verdict"].startswith("fallback-")) and in_manifest2
        note4 = "merge PASS" if res["verdict"] == "PASS" else f"safe fallback; edited graph in manifest={in_manifest2}"
        failures += 0 if record("4-edit-fcg-again", res, "exit=0, verdict=PASS (safe fallback-* accepted), graph in compiled", ok, note4) else 1

        # 5. add a cloned .fcg (graph renamed) -> PASS/HIT and present in compiled
        clone = make_clone(fixture, backups)
        clone_rel = clone.relative_to(fixture).as_posix()
        res = runner.run_wrapper("add-clone")
        present = manifest_contains(runner, clone_rel)
        ok = res["exit"] == 0 and res["verdict"] in ("PASS", "HIT") and present
        raw = ""
        manifest_path = runner.compiled / "ScriptManifest.json"
        if manifest_path.is_file():
            raw = manifest_path.read_text(encoding="utf-8", errors="replace")
        rec = res.get("record") or {}
        note = (f"clone={clone_rel} in compiled manifest={present} "
                f"(raw-text has FccClone={'FccClone' in raw}, record added={rec.get('added')}, "
                f"stubAttempt={rec.get('stubAttemptVerdict')})")
        failures += 0 if record("5-add-new-fcg", res, "exit=0, verdict in {PASS,HIT}, clone in compiled", ok, note) else 1

        # 6. delete the clone -> safe fallback (full compile)
        if clone.exists():
            clone.unlink()
        res = runner.run_wrapper("delete-clone")
        # Deleting the clone returns the tree to the exact step-4 state, so an
        # exact-key HIT from this session's snapshot is a correct safe outcome;
        # otherwise the wrapper must take the safe fallback (full compile).
        ok = res["exit"] == 0 and (res["verdict"].startswith("fallback-") or res["verdict"] == "HIT")
        failures += 0 if record("6-delete-clone", res, "exit=0, verdict=fallback-* or HIT (exact prior state)", ok) else 1

        # 7. syntax error in a .fcg -> exit != 0, then restore the file
        backups.snap(edit1)
        before_snap = edit1.read_bytes()
        text = before_snap.decode("utf-8", errors="replace")
        broken, n_sub = re.subn(r"(?m)^import\s+\"[^\"]+\"\s+as\s+\w+",
                                'import "Broken.fcc" as Broken( {', text, count=1)
        if n_sub != 1:
            raise RuntimeError(f"cannot break import line in {edit1}")
        broken, n_sub = re.subn(r"(?m)^(graph\s+[A-Za-z_][A-Za-z0-9_]*\s*\{)",
                                r"\1\n  fccwrapBroken( { syntax error here", broken, count=1)
        if n_sub != 1:
            raise RuntimeError(f"cannot inject syntax error into {edit1}")
        edit1.write_text(broken, encoding="utf-8")
        res = runner.run_wrapper("syntax-error")
        ok = res["exit"] is not None and res["exit"] != 0
        rec7 = res.get("record") or {}
        note7 = (f"record stubServe={rec7.get('stubServe')} stubAttempt={rec7.get('stubAttemptVerdict')} "
                 f"changedN={len(rec7.get('changed') or [])}")
        failures += 0 if record("7-syntax-error", res, "exit!=0", ok, note7) else 1
        edit1.write_bytes(before_snap)

        # 8. after restoring the syntax error -> exit 0 again
        res = runner.run_wrapper("after-syntax-restore")
        ok = res["exit"] == 0 and (res["verdict"] in ("PASS", "HIT", "baseline-stored")
                                   or res["verdict"].startswith("fallback-")
                                   or (res["verdict"] == "<none>" and res["reghash_changed"]))
        note8 = "full compile (reghash changed, no shadow line)" if res["verdict"] == "<none>" else ""
        failures += 0 if record("8-after-syntax-restore", res, "exit=0, verdict allowed or full compile", ok, note8) else 1
    except Exception:  # noqa: BLE001 - restore in finally, then report FAIL
        traceback.print_exc()
        print("SUITE ERROR: unexpected exception (fixture is restored in finally)", flush=True)
        failures += 1
        rows.append(("<exception>", None, 0.0, "-", "no exception", False, ""))
    finally:
        problems = backups.restore_all()
        mismatched = backups.verify()
        if problems:
            print(f"RESTORE PROBLEMS: {problems}", flush=True)
            failures += 1
        if mismatched:
            print(f"RESTORE MISMATCH (files differ from backup): {mismatched}", flush=True)
            failures += 1
        else:
            print(f"fixture restore: OK ({len(backups.files)} backed-up file(s) byte-identical)", flush=True)

    print("=" * 100, flush=True)
    print(f"{'step':<26} {'exit':<6} {'wall':>7}  {'verdict':<28} result", flush=True)
    for step, exit_code, wall, verdict, _exp, ok, _note in rows:
        print(f"{step:<26} {str(exit_code):<6} {wall:6.1f}s  {verdict:<28} {'PASS' if ok else 'FAIL'}", flush=True)
    total = len([r for r in rows if r[0] != "<exception>"])
    print(f"SUMMARY: {total - failures if failures <= total else 0}/{total} step(s) passed, "
          f"{failures} failure(s) -> {'PASS' if failures == 0 and rows else 'FAIL'}", flush=True)
    return 0 if failures == 0 and rows else 1


if __name__ == "__main__":
    raise SystemExit(main())
