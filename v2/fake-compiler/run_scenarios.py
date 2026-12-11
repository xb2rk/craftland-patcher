#!/usr/bin/env python3
"""Scenario runner for the fake compiler (stdlib only).

Builds/locates fccompile_external.real.exe, runs it against generated mini
projects in a temp dir, prints PASS/FAIL per scenario, exits nonzero on any
failure. Scenarios: plain compile, compile-twice byte-identical, stream-error
retry (simulating wrapper fullCompile retry), missing symbol, plus extras
(preserve-incoming suffix, fail mode, preview warning, symbol modes,
delegate modes, slow mode).

Usage: python run_scenarios.py [--exe PATH] [--keep]
"""
import argparse
import base64
import hashlib
import json
import os
import shutil
import subprocess
import sys
import tempfile
import time
from pathlib import Path

SCRIPT_DIR = Path(__file__).resolve().parent
CANON_ARGS = ["-i", "Assets", "-o", "Temp/UGCLanguage/compiled",
              "-e", "Temp/UGCLanguage/editorGen",
              "-s", "Temp/UGCLanguage/editorGen/EditorGenSymbol.json",
              "-g", "-bnd", "-----------boundary-----------", "-d"]
FIXED_SUFFIX = "fake00001"  # 9 chars
REG_PREFIX = "EDITOR_GEN_RESOURCE_REGISTERATION_ID"


def clean_env(extra):
    env = {k: v for k, v in os.environ.items()
           if not k.startswith("FAKE_") and not k.startswith("FCC_FAKE_")}
    env.update(extra)
    return env


def write_project(root: Path) -> Path:
    proj = root / "proj"
    files = {
        "Assets/Scripts/Client_A.fcg": 'import "Client_B.fcg"\ngraph ClientA {\n  text = "hello-a"\n}\n',
        "Assets/Scripts/Client_B.fcg": 'graph ClientB {\n  text = "hello-b"\n}\n',
        "Assets/Contracts/Contract_K.fcc": "contract FakeContract {\n  int x = 1\n}\n",
        "Assets/Prefabs/P.prefab": "fake prefab placeholder\n",
        "fcconfig.json": "{}\n",
    }
    for rel, content in files.items():
        p = proj / rel
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(content, encoding="utf-8")
    (proj / "Temp/UGCLanguage/editorGen").mkdir(parents=True, exist_ok=True)
    (proj / "Temp/UGCLanguage/compiled").mkdir(parents=True, exist_ok=True)
    return proj


def run_fake(exe, proj, env_extra, args=None, timeout=30):
    start = time.monotonic()
    proc = subprocess.run([str(exe)] + (args if args is not None else CANON_ARGS),
                          cwd=str(proj), env=clean_env(env_extra),
                          capture_output=True, text=True, encoding="utf-8",
                          errors="replace", timeout=timeout)
    return proc, time.monotonic() - start


def check(cond, msg):
    if not cond:
        raise AssertionError(msg)


def snapshot_tree(proj: Path):
    out = {}
    for sub in ("Temp/UGCLanguage/compiled", "Temp/UGCLanguage/editorGen"):
        base = proj / sub
        if not base.exists():
            continue
        for p in sorted(base.rglob("*")):
            if p.is_file():
                out[str(p.relative_to(base))] = hashlib.sha256(p.read_bytes()).hexdigest()
    return out


def read_log(path: Path):
    if not path.exists():
        return []
    return [json.loads(line) for line in path.read_text(encoding="utf-8").splitlines() if line.strip()]


def walk_json(v):
    if isinstance(v, dict):
        yield v
        for val in v.values():
            yield from walk_json(val)
    elif isinstance(v, list):
        for item in v:
            yield from walk_json(item)


def decode_blob_name(name: str) -> str:
    s = name[:-5] if name.endswith(".fccb") else name
    s += "=" * (-len(s) % 4)
    return base64.b64decode(s).decode("utf-8", errors="replace")


def base_env(work: Path, extra=None):
    env = {
        "FAKE_LOG": str(work / "invocations.jsonl"),
        "FAKE_STATE": str(work / "fake-state.json"),
        "FAKE_SESSION_SUFFIX": FIXED_SUFFIX,
    }
    if extra:
        env.update(extra)
    return env


# ---- scenarios (each returns a short detail string) ----

def scen_plain_compile(ctx):
    work = ctx / "plain"
    proj = write_project(work)
    proc, _ = run_fake(ctx_exe(ctx), proj, base_env(work))
    check(proc.returncode == 0, f"exit={proc.returncode} stderr={proc.stderr!r}")
    compiled = proj / "Temp/UGCLanguage/compiled"
    manifest = json.loads((compiled / "ScriptManifest.json").read_text(encoding="utf-8"))
    g2p = manifest["GraphID2Path"]
    paths = sorted(g2p.values())
    check(paths == ["./Assets/Scripts/Client_A.fcg", "./Assets/Scripts/Client_B.fcg"],
          f"manifest paths={paths}")
    gid_a = next(g for g, p in g2p.items() if p.endswith("Client_A.fcg"))
    gid_b = next(g for g, p in g2p.items() if p.endswith("Client_B.fcg"))
    deps = manifest["ScriptDepend"][gid_a]["Scripts"]
    check(deps == [gid_b], f"ScriptDepend A={deps} want [{gid_b}]")
    names = [p.name for p in compiled.iterdir() if p.is_file()]
    graphs = [n for n in names if not n.endswith(".fccb") and not n.endswith(".json")]
    assemblies = [n for n in names if n.endswith(".fccb")]
    check(len(graphs) == 2, f"graph blobs={graphs}")
    check(len(assemblies) >= 1, f"assembly blobs={names}")
    decoded = sorted(decode_blob_name(n) for n in graphs)
    check(any("./Assets/Scripts/Client_A.fcg" in d for d in decoded), f"blob names decode={decoded}")
    check((compiled / "StringCollection.json").exists(), "StringCollection.json missing")
    egen = proj / "Temp/UGCLanguage/editorGen"
    check((egen / "EditorGenLib.fcc").exists(), "EditorGenLib.fcc missing")
    sym_text = (egen / "EditorGenSymbol.json").read_text(encoding="utf-8")
    check(REG_PREFIX + FIXED_SUFFIX in sym_text, "symbol missing registration ID")
    sym = json.loads(sym_text)
    eres = [m for m in walk_json(sym) if str(m.get("Name", "")).startswith("ERes") and m.get("Items")]
    check(eres and all(any(isinstance(it, dict) and it.get("Value") for it in m["Items"]) for m in eres),
          "ERes items must have values (symbolBad would be true)")
    reg_bytes = (REG_PREFIX + FIXED_SUFFIX).encode()
    blob_hit = any(reg_bytes in (compiled / n).read_bytes() for n in names)
    check(blob_hit, "registration ID not embedded in any blob")
    logs = read_log(work / "invocations.jsonl")
    check(len(logs) == 1, f"log lines={len(logs)}")
    want_hash = hashlib.sha256("\x00".join(CANON_ARGS).encode()).hexdigest()
    check(logs[0].get("argsHash") == want_hash, f"argsHash={logs[0].get('argsHash')} want {want_hash}")
    check(logs[0].get("exit") == 0, f"log exit={logs[0].get('exit')}")
    return f"manifest+{len(graphs)} graph blobs+{len(assemblies)} assembly, log argsHash ok"


def scen_compile_twice_identical(ctx):
    work = ctx / "twice"
    proj = write_project(work)
    env = base_env(work)
    p1, _ = run_fake(ctx_exe(ctx), proj, env)
    check(p1.returncode == 0, f"run1 exit={p1.returncode} {p1.stderr!r}")
    snap1 = snapshot_tree(proj)
    p2, _ = run_fake(ctx_exe(ctx), proj, env)
    check(p2.returncode == 0, f"run2 exit={p2.returncode} {p2.stderr!r}")
    snap2 = snapshot_tree(proj)
    check(snap1 == snap2, f"outputs differ: {sorted(set(snap1.items()) ^ set(snap2.items()))}")
    check(p1.stdout == p2.stdout, "stdout differs between runs")
    return f"{len(snap1)} files byte-identical across two runs"


def scen_preserve_incoming_suffix(ctx):
    work = ctx / "preserve"
    proj = write_project(work)
    sym_path = proj / "Temp/UGCLanguage/editorGen/EditorGenSymbol.json"
    sym_path.write_text(json.dumps({
        "NameSpace": {"Name": "ns", "ID": 0, "UIDSeed": 100010},
        "FileSpaces": [{"Path": "EditorGenLib.fcc", "Symbol": {
            "Enums": [{"Name": "EResKey", "Items": [{"Value": "a"}]}],
            "Graphs": [{"ID": REG_PREFIX + "editor123", "Name": "Res",
                        "Props": [{"ID": "EDITOR_GEN_Resourceui", "Name": "UI"}]}],
        }}],
    }), encoding="utf-8")
    env = base_env(work)
    del env["FAKE_SESSION_SUFFIX"]  # unset: fake must preserve incoming
    proc, _ = run_fake(ctx_exe(ctx), proj, env)
    check(proc.returncode == 0, f"exit={proc.returncode} {proc.stderr!r}")
    check(REG_PREFIX + "editor123" in sym_path.read_text(encoding="utf-8"),
          "incoming suffix not preserved")
    return "incoming editor suffix preserved when FAKE_SESSION_SUFFIX unset"


def scen_stream_error_retry(ctx):
    work = ctx / "stream"
    proj = write_project(work)
    env = base_env(work, {"FAKE_MODE": "stream-error-once"})
    p1, _ = run_fake(ctx_exe(ctx), proj, env)
    check(p1.returncode != 0, f"first run should fail, exit={p1.returncode}")
    check("new file stream error" in (p1.stdout + p1.stderr),
          f"stream error substring missing: out={p1.stdout!r} err={p1.stderr!r}")
    compiled = proj / "Temp/UGCLanguage/compiled"
    check(not (compiled / "ScriptManifest.json").exists(), "manifest written on failed attempt")
    p2, _ = run_fake(ctx_exe(ctx), proj, env)  # simulates wrapper fullCompile retry
    check(p2.returncode == 0, f"retry exit={p2.returncode} {p2.stderr!r}")
    check((compiled / "ScriptManifest.json").exists(), "manifest missing after retry")
    logs = read_log(work / "invocations.jsonl")
    check([r.get("exit") for r in logs] == [1, 0], f"log exits={[r.get('exit') for r in logs]}")
    return "first attempt exit 1 with stream-error substring, retry exit 0"


def scen_missing_symbol(ctx):
    work = ctx / "missing-symbol"
    proj = write_project(work)
    env = base_env(work, {"FAKE_SYMBOL_MODE": "missing"})
    proc, _ = run_fake(ctx_exe(ctx), proj, env)
    check(proc.returncode == 0, f"exit={proc.returncode} {proc.stderr!r}")
    check((proj / "Temp/UGCLanguage/compiled/ScriptManifest.json").exists(), "manifest missing")
    check(not (proj / "Temp/UGCLanguage/editorGen/EditorGenSymbol.json").exists(),
          "symbol must be absent in missing mode")
    return "exit 0, manifest present, symbol absent"


def scen_fail_mode(ctx):
    work = ctx / "fail"
    proj = write_project(work)
    proc, _ = run_fake(ctx_exe(ctx), proj, base_env(work, {"FAKE_MODE": "fail"}))
    check(proc.returncode != 0, f"fail mode exit should be nonzero, got {proc.returncode}")
    check(not (proj / "Temp/UGCLanguage/compiled/ScriptManifest.json").exists(),
          "manifest written in fail mode")
    return f"exit={proc.returncode}, no manifest"


def scen_preview_warning(ctx):
    work = ctx / "warn"
    proj = write_project(work)
    env = base_env(work, {"FAKE_WARN_FILES": "Client_A.fcg=PlayerBehavior"})
    proc, _ = run_fake(ctx_exe(ctx), proj, env)
    check(proc.returncode == 0, f"exit={proc.returncode} {proc.stderr!r}")
    want = "Warning: The content of the preview state is not stable: PlayerBehavior, please use it with caution"
    check(want in proc.stdout, f"warning missing, stdout={proc.stdout!r}")
    return "preview-state warning line on stdout"


def scen_symbol_modes(ctx):
    details = []
    for mode in ("truncated", "empty-eres"):
        work = ctx / ("symbol-" + mode)
        proj = write_project(work)
        env = base_env(work, {"FAKE_SYMBOL_MODE": mode})
        proc, _ = run_fake(ctx_exe(ctx), proj, env)
        check(proc.returncode == 0, f"{mode}: exit={proc.returncode} {proc.stderr!r}")
        sym_path = proj / "Temp/UGCLanguage/editorGen/EditorGenSymbol.json"
        text = sym_path.read_text(encoding="utf-8")
        if mode == "truncated":
            try:
                json.loads(text)
                raise AssertionError("truncated symbol unexpectedly parses as JSON")
            except json.JSONDecodeError:
                pass
            details.append("truncated=invalid JSON")
        else:
            sym = json.loads(text)
            eres = [m for m in walk_json(sym) if str(m.get("Name", "")).startswith("ERes") and m.get("Items")]
            check(eres and all(not it.get("Value") for m in eres for it in m["Items"] if isinstance(it, dict)),
                  "empty-eres: expected an ERes group with all-empty values")
            details.append("empty-eres=all ERes values empty")
    return ", ".join(details)


def scen_delegate_modes(ctx):
    work = ctx / "delegate"
    proj = write_project(work)
    env = base_env(work)
    pv, _ = run_fake(ctx_exe(ctx), proj, env, args=["-ver"])
    check(pv.returncode == 0 and "1.13.1-fake" in pv.stdout, f"-ver: exit={pv.returncode} out={pv.stdout!r}")
    ph, _ = run_fake(ctx_exe(ctx), proj, env, args=["-h"])
    check(ph.returncode == 1, f"-h: exit={ph.returncode} want 1")
    pu, _ = run_fake(ctx_exe(ctx), proj, env, args=["-nope"])
    check(pu.returncode == 1, f"unknown flag: exit={pu.returncode} want 1")
    return "-ver exit 0, -h/unknown exit 1"


def scen_slow_mode(ctx):
    work = ctx / "slow"
    proj = write_project(work)
    env = base_env(work, {"FAKE_MODE": "slow", "FAKE_SLEEP_MS": "300"})
    proc, elapsed = run_fake(ctx_exe(ctx), proj, env)
    check(proc.returncode == 0, f"exit={proc.returncode} {proc.stderr!r}")
    check(elapsed >= 0.3, f"slow mode too fast: {elapsed:.3f}s < 0.3s")
    return f"elapsed {elapsed:.2f}s >= sleep 0.3s"


EXE = None


def ctx_exe(_ctx):
    return EXE


def ensure_exe(given):
    global EXE
    if given:
        EXE = Path(given)
    else:
        EXE = SCRIPT_DIR / "fccompile_external.real.exe"
        if not EXE.exists():
            print(f"building fake compiler -> {EXE}", flush=True)
            subprocess.run(["go", "build", "-o", str(EXE), "."], cwd=str(SCRIPT_DIR), check=True)
    if not EXE.exists():
        raise SystemExit(f"fake compiler exe not found: {EXE}")
    return EXE


def main():
    ap = argparse.ArgumentParser(description="fake-compiler scenario runner")
    ap.add_argument("--exe", default=None, help="path to fccompile_external.real.exe (default: sibling, built if missing)")
    ap.add_argument("--keep", action="store_true", help="keep temp work dir and print its path")
    args = ap.parse_args()
    ensure_exe(args.exe)

    scenarios = [
        ("plain_compile", scen_plain_compile),
        ("compile_twice_byte_identical", scen_compile_twice_identical),
        ("preserve_incoming_suffix", scen_preserve_incoming_suffix),
        ("stream_error_retry", scen_stream_error_retry),
        ("missing_symbol", scen_missing_symbol),
        ("fail_mode", scen_fail_mode),
        ("preview_warning", scen_preview_warning),
        ("symbol_modes", scen_symbol_modes),
        ("delegate_modes", scen_delegate_modes),
        ("slow_mode", scen_slow_mode),
    ]
    tmp = tempfile.TemporaryDirectory(prefix="fake-compiler-scenarios-")
    root = Path(tmp.name)
    if args.keep:
        print(f"workdir: {root}", flush=True)
    passed = 0
    for name, fn in scenarios:
        try:
            detail = fn(root)
            passed += 1
            print(f"PASS {name}: {detail}", flush=True)
        except Exception as exc:  # noqa: BLE001 - report and continue
            print(f"FAIL {name}: {exc}", flush=True)
    print(f"SUMMARY {passed}/{len(scenarios)} passed", flush=True)
    if args.keep:
        tmp.cleanup = lambda *a, **k: None  # keep dir; process exit reclaims where needed
        # Prevent TemporaryDirectory finalizer from deleting: detach via _finalizer off.
        try:
            tmp._finalizer.detach()  # type: ignore[attr-defined]
        except Exception:
            pass
    else:
        tmp.cleanup()
    return 0 if passed == len(scenarios) else 1


if __name__ == "__main__":
    sys.exit(main())