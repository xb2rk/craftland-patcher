"""Analyze build timing + patch effects from Craftland FE logs (no editor needed).

Parses one or more %APPDATA%/FE/logs/*.log files and reports, per fccompile
spawn: start time, duration (spawn -> "fccompile exited with code 0"), and the
editor-side segments around it (previous spawn exit -> this spawn, exit ->
"RuntimeDataUrl" = start-clients marker, RuntimeDataUrl -> first /packages/
load). Also counts the warn/error signatures the v2 patches suppress, so
before/after comparisons (stock vs patched) are one command.

Usage:
  python tools/analyze_build_log.py [logfile ...]           # default: newest 3 logs
  python tools/analyze_build_log.py --json out.json [logs]  # machine-readable

Timestamps in FE logs look like "[2026-12-12 00:13:37.596] [info]  (editorview) ...".
The literal strings "build game", "start clients" and "Debug data saved" seen
in the editor UI do NOT appear in file logs; RuntimeDataUrl and the first
"/packages/" load are used as their proxies (see docs/REA-2026-12-12.md).
"""

import argparse
import json
import pathlib
import re
import sys
from collections import Counter
from datetime import datetime

TS_RE = re.compile(r"\[(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2})\.(\d+)\]")
SPAWN_RE = re.compile(r"\$ .*fccompile_external\.exe -i ")
EXIT_RE = re.compile(r"fccompile exited with code (\d+)")
RUNTIME_RE = re.compile(r"RuntimeDataUrl:")
PACKAGES_RE = re.compile(r"load cache /packages/")
BUILD_RE = re.compile(r"build game")
SIGNATURES = [
    "Send UpdateResourceByData to Unity",
    "MapLoadingProgress",
    "Failed to create CustomUI",
    "invalid wire type",
    "updateCommandTrackers",
    "[patchmod]",
]


def parse_ts(line):
    m = TS_RE.search(line)
    if not m:
        return None
    frac = (m.group(2) + "000")[:3]
    return datetime.strptime(m.group(1) + "." + frac, "%Y-%m-%d %H:%M:%S.%f")


def analyze_file(path):
    text = pathlib.Path(path).read_text(encoding="utf-8", errors="replace")
    lines = text.splitlines()
    spawns = []  # dicts: start, exit, ends
    open_spawn = None
    runtime_marks = []
    packages_marks = []
    build_marks = []
    counts = Counter()
    for line in lines:
        ts = parse_ts(line)
        for sig in SIGNATURES:
            if sig in line:
                counts[sig] += 1
        if ts is None:
            continue
        if SPAWN_RE.search(line):
            open_spawn = {"start": ts, "exit": None, "code": None, "end": None}
            spawns.append(open_spawn)
        elif EXIT_RE.search(line):
            if open_spawn is not None and open_spawn["exit"] is None:
                open_spawn["exit"] = ts
                open_spawn["code"] = EXIT_RE.search(line).group(1)
                open_spawn = None
        if RUNTIME_RE.search(line):
            runtime_marks.append(ts)
        if PACKAGES_RE.search(line):
            packages_marks.append(ts)
        if BUILD_RE.search(line):
            build_marks.append(ts)
    for s in spawns:
        s["dur_s"] = (
            round((s["exit"] - s["start"]).total_seconds(), 1) if s["exit"] else None
        )
    segments = []
    for i, s in enumerate(spawns):
        seg = {
            "spawn": i + 1,
            "start": str(s["start"]),
            "dur_s": s["dur_s"],
            "code": s["code"],
        }
        if i > 0 and spawns[i - 1]["exit"]:
            seg["gap_from_prev_exit_s"] = round(
                (s["start"] - spawns[i - 1]["exit"]).total_seconds(), 1
            )
        if s["exit"]:
            nxt_runtime = next((r for r in runtime_marks if r >= s["exit"]), None)
            if nxt_runtime:
                seg["exit_to_runtime_s"] = round(
                    (nxt_runtime - s["exit"]).total_seconds(), 1
                )
                nxt_pkg = next((p for p in packages_marks if p >= nxt_runtime), None)
                if nxt_pkg:
                    seg["runtime_to_packages_s"] = round(
                        (nxt_pkg - nxt_runtime).total_seconds(), 1
                    )
        segments.append(seg)
    return {
        "file": str(path),
        "lines": len(lines),
        "spawns": len(spawns),
        "build_game_lines_in_file_log": len(build_marks),
        "signatures": dict(counts),
        "segments": segments,
    }


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument(
        "logs", nargs="*", help="FE log files (default: newest 3 in %APPDATA%/FE/logs)"
    )
    ap.add_argument(
        "--json", default=None, help="also write machine-readable JSON to this path"
    )
    args = ap.parse_args()

    paths = [pathlib.Path(p) for p in args.logs]
    if not paths:
        logdir = pathlib.Path.home() / "AppData" / "Roaming" / "FE" / "logs"
        if not logdir.is_dir():
            # %APPDATA% on this host profile
            import os

            logdir = pathlib.Path(os.environ.get("APPDATA", "")) / "FE" / "logs"
        paths = sorted(
            logdir.glob("*.log"), key=lambda p: p.stat().st_mtime, reverse=True
        )[:3]
    results = []
    for p in paths:
        if not p.exists():
            print(f"WARN not found: {p}", file=sys.stderr)
            continue
        r = analyze_file(p)
        results.append(r)
        print(
            f"== {p.name} ({r['lines']} lines, {r['spawns']} spawns,"
            f" build-game-lines={r['build_game_lines_in_file_log']})"
        )
        for seg in r["segments"]:
            bits = [
                f"spawn#{seg['spawn']} @{seg['start'][11:19]} dur={seg['dur_s']}s code={seg['code']}"
            ]
            for k in (
                "gap_from_prev_exit_s",
                "exit_to_runtime_s",
                "runtime_to_packages_s",
            ):
                if k in seg:
                    bits.append(f"{k}={seg[k]}s")
            print("   " + "  ".join(bits))
        print(
            "   signatures:",
            ", ".join(f"{k}={v}" for k, v in sorted(r["signatures"].items()))
            or "(none)",
        )
    if args.json:
        pathlib.Path(args.json).write_text(
            json.dumps(results, indent=2, ensure_ascii=False), encoding="utf-8"
        )
        print(f"wrote {args.json}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
