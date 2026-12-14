#!/usr/bin/env python3
"""Analyse the FE editor log (or one --log file) and check the
EDITOR_GEN_RESOURCE_REGISTERATION_ID suffix across its three on-disk sources.

Log section (always): literal, case-sensitive occurrence counts for
  Send UpdateResourceByData, load cache, [tier3], GameDataSplitter,
  Failed to read cache, no prefab registered,
  EDITOR_GEN_RESOURCE_REGISTERATION_ID, Map not initialized
plus the first example line for the diagnostic (non-volumetric) patterns.

Suffix section (only with --project): the registration key is
EDITOR_GEN_RESOURCE_REGISTERATION_ID<suffix> (sic: REGISTERATION). The suffix
is regenerated per export/compile generation, so all sources must agree or
the running game cannot find the registration script (2026-12-11 incident:
"no prefab registered" everywhere). Sources:
  1. Temp\\UGCLanguage\\editorGen\\EditorGenSymbol.json
  2. Temp\\UGCLanguage\\compiled\\* blobs < 6 MB containing the marker string
  3. Temp\\Debug\\FEUserLevelData.bytes (primary): protobuf field 2, gunzipped.
     Other Temp\\<Variant>\\FEUserLevelData.bytes are reported as stale-info
     only; packaging snapshots legitimately keep older generations.

Examples:
  python check_logs.py
  python check_logs.py --project "D:\\Craftland Projects\\MyProject"
  python check_logs.py --log "%APPDATA%\\FE\\logs\\2026_12_11_11.9.7.log" --project "..."

Exit codes: 0 = log read ok and (no --project or suffix VERDICT is MATCH)
            1 = suffix VERDICT is MISMATCH or INCONCLUSIVE (a source is missing)
            2 = usage / IO error (log or project not found)
Read-only: this script never writes to the project or the log folder.
"""

import argparse
import gzip
import os
import re
import sys
import zlib
from collections import Counter
from datetime import datetime
from pathlib import Path

MARKER = "EDITOR_GEN_RESOURCE_REGISTERATION_ID"
MARKER_B = MARKER.encode("ascii")
SUFFIX_RE = re.compile(rb"EDITOR_GEN_RESOURCE_REGISTERATION_ID([A-Za-z0-9_-]+)")
SUFFIX_RE_TXT = re.compile(r"EDITOR_GEN_RESOURCE_REGISTERATION_ID([A-Za-z0-9_-]+)")
COMPILED_MAX_BYTES = 6 * 1024 * 1024

PATTERNS = [
    "Send UpdateResourceByData",
    "load cache",
    "[tier3]",
    "GameDataSplitter",
    "Failed to read cache",
    "no prefab registered",
    MARKER,
    "Map not initialized",
]
# Patterns whose first example line is shown (the first two are volumetric counters).
EXAMPLE_PATTERNS = [
    p for p in PATTERNS if p not in ("Send UpdateResourceByData", "load cache")
]
RISK_PATTERNS = ["Failed to read cache", "no prefab registered", "Map not initialized"]


def local_iso(mtime):
    """Format a timestamp as local ISO time."""
    return datetime.fromtimestamp(mtime).astimezone().isoformat(timespec="seconds")


def latest_fe_log():
    """Return the newest FE log file in the logs directory."""
    appdata = os.environ.get("APPDATA") or str(Path.home() / "AppData" / "Roaming")
    log_dir = Path(appdata) / "FE" / "logs"
    if not log_dir.is_dir():
        return None
    logs = [p for p in log_dir.glob("*.log") if p.is_file()]
    if not logs:
        return None
    return max(logs, key=lambda p: p.stat().st_mtime)


def analyse_log_text(text):
    """Count marker patterns and extract registration suffixes from log text."""
    counts = {p: text.count(p) for p in PATTERNS}
    examples = {}
    for line in text.splitlines():
        wanted = [p for p in EXAMPLE_PATTERNS if p not in examples and p in line]
        for pat in wanted:
            examples[pat] = line.strip()[:240]
        if len(examples) == len(EXAMPLE_PATTERNS):
            break
    return counts, examples


def suffix_from_symbol(project):
    """Extract the registration suffix from an EditorGenSymbol.json file."""
    path = project / "Temp" / "UGCLanguage" / "editorGen" / "EditorGenSymbol.json"
    if not path.is_file():
        return None, f"MISSING ({path})"
    try:
        text = path.read_text(encoding="utf-8", errors="ignore")
    except OSError as exc:
        return None, f"UNREADABLE ({path}): {exc}"
    m = SUFFIX_RE_TXT.search(text)
    if not m:
        return None, f"marker not found in {path}"
    return m.group(1), f"{path} mtime={local_iso(path.stat().st_mtime)}"


def suffixes_from_compiled(project):
    """Collect registration suffixes found in compiled blob files."""
    folder = project / "Temp" / "UGCLanguage" / "compiled"
    if not folder.is_dir():
        return Counter(), 0, 0, f"MISSING ({folder})"
    counter = Counter()
    scanned = 0
    files_with_marker = 0
    for path in sorted(folder.iterdir()):
        if not path.is_file():
            continue
        try:
            if path.stat().st_size >= COMPILED_MAX_BYTES:
                continue
            data = path.read_bytes()
        except OSError:
            continue
        scanned += 1
        found = SUFFIX_RE.findall(data)
        if found:
            files_with_marker += 1
            counter.update(s.decode("ascii", "ignore") for s in found)
    note = (
        f"{folder} files_scanned(<6MB)={scanned} files_with_marker={files_with_marker}"
    )
    if scanned == 0:
        note += " (empty: compile in progress or not compiled yet -> INCONCLUSIVE, re-check later)"
    return counter, scanned, files_with_marker, note


def _read_varint(data, pos):
    """Decode one protobuf varint at pos; return (value, next_pos)."""
    result = 0
    shift = 0
    while pos < len(data):
        byte = data[pos]
        pos += 1
        result |= (byte & 0x7F) << shift
        if not byte & 0x80:
            return result, pos
        shift += 7
    raise ValueError("truncated varint")


def protobuf_field2_payload(data):
    """Return the bytes of the first top-level field 2 (length-delimited)."""
    pos = 0
    while pos < len(data):
        tag, pos = _read_varint(data, pos)
        field_no, wire = tag >> 3, tag & 7
        if wire == 0:
            _, pos = _read_varint(data, pos)
        elif wire == 2:
            length, pos = _read_varint(data, pos)
            if pos + length > len(data):
                raise ValueError("field 2 length exceeds file size")
            if field_no == 2:
                return data[pos : pos + length]
            pos += length
        elif wire == 1:
            pos += 8
        elif wire == 5:
            pos += 4
        else:
            raise ValueError(f"unsupported wire type {wire}")
    return None


def suffixes_from_fe_file(path):
    """Return (Counter of suffixes in gunzipped field 2, detail string)."""
    data = path.read_bytes()
    payload = protobuf_field2_payload(data)
    if payload is None:
        raise ValueError("no protobuf field 2 found")
    if not payload.startswith(b"\x1f\x8b"):
        raise ValueError(
            f"field 2 payload is not gzip (first bytes {payload[:4].hex()})"
        )
    raw = gzip.decompress(payload)
    counter = Counter(s.decode("ascii", "ignore") for s in SUFFIX_RE.findall(raw))
    detail = (
        f"size={path.stat().st_size} mtime={local_iso(path.stat().st_mtime)} "
        f"field2_gzip_bytes={len(payload)} gunzipped_bytes={len(raw)} marker_occurrences={sum(counter.values())}"
    )
    return counter, detail


def fe_candidates(project):
    """List FEUserLevelData candidate paths for a project."""
    temp_dir = project / "Temp"
    if not temp_dir.is_dir():
        return []
    return sorted(temp_dir.glob("*/FEUserLevelData.bytes"))


def check_suffixes(project):
    """Print the suffix section; return (verdict, exit_code)."""
    print(f"SUFFIX CHECK project={project}")
    symbol_suffix, symbol_note = suffix_from_symbol(project)
    print(
        f"  [1] EditorGenSymbol.json : suffix={symbol_suffix or '-'}  ({symbol_note})"
    )

    comp_counter, _scanned, _with, comp_note = suffixes_from_compiled(project)
    comp_str = ", ".join(f"{s}x{n}" for s, n in sorted(comp_counter.items())) or "-"
    print(f"  [2] compiled blobs       : suffixes={{{comp_str}}}  ({comp_note})")

    candidates = fe_candidates(project)
    fe_results = {}  # path -> (counter, detail) or error string
    for path in candidates:
        try:
            fe_results[path] = suffixes_from_fe_file(path)
        except (
            OSError,
            ValueError,
            EOFError,
            zlib.error,
        ) as exc:  # gzip/zlib failures on a half-written file
            fe_results[path] = f"ERROR: {exc}"
    primary = None
    debug_path = project / "Temp" / "Debug" / "FEUserLevelData.bytes"
    if debug_path in fe_results and isinstance(fe_results[debug_path], tuple):
        primary = debug_path
    elif candidates:
        usable = [p for p in candidates if isinstance(fe_results[p], tuple)]
        if usable:
            primary = max(usable, key=lambda p: p.stat().st_mtime)
    if primary is not None:
        counter, detail = fe_results[primary]
        fe_str = (
            ", ".join(f"{s}x{n}" for s, n in sorted(counter.items()))
            or "- (marker not found)"
        )
        print(
            f"  [3] FEUserLevelData primary: suffixes={{{fe_str}}}  ({primary}; {detail})"
        )
    else:
        print(
            "  [3] FEUserLevelData primary: -  (no readable FEUserLevelData.bytes under Temp\\<Variant>\\)"
        )

    if len(candidates) > 1:
        print(
            "      FE variants (info only; packaging snapshots may legitimately be stale):"
        )
        for path in candidates:
            result = fe_results[path]
            if isinstance(result, tuple):
                counter, _detail = result
                suffixes = ", ".join(sorted(counter)) or "-"
                stale = "" if path == primary else " stale-info"
                print(f"        {path.parent.name}: suffixes={{{suffixes}}}{stale}")
            else:
                print(f"        {path.parent.name}: {result}")

    sources = {
        "EditorGenSymbol.json": {symbol_suffix} if symbol_suffix else set(),
        "compiled": set(comp_counter),
        "FEUserLevelData(Debug/primary)": set(fe_results[primary][0])
        if primary is not None
        else set(),
    }
    missing = [name for name, vals in sources.items() if not vals]
    if missing:
        verdict = "INCONCLUSIVE"
        print(
            f"  VERDICT: {verdict} (missing source(s): {', '.join(missing)}; "
            "do not Run on this evidence - wait for compile to finish / close the editor and re-check)"
        )
        return verdict, 1
    distinct = set().union(*sources.values())
    if len(distinct) == 1 and all(len(vals) == 1 for vals in sources.values()):
        verdict = "MATCH"
        print(
            f"  VERDICT: {verdict} (all three sources agree on suffix '{distinct.pop()}')"
        )
        return verdict, 0
    verdict = "MISMATCH"
    detail = "; ".join(
        f"{name}={{{', '.join(sorted(vals))}}}" for name, vals in sources.items()
    )
    print(
        f"  VERDICT: {verdict} ({detail}) - DO NOT Run; regenerate compile+export in one generation, then re-check"
    )
    return verdict, 1


def main(argv=None):
    """Analyse the newest FE log (or --log) and print marker counts plus the suffix verdict."""
    ap = argparse.ArgumentParser(
        description="Count FE log patterns and check the EDITOR_GEN_RESOURCE_REGISTERATION_ID suffix (read-only)."
    )
    ap.add_argument(
        "--log",
        metavar="PATH",
        help="FE log file to analyse (default: latest *.log in %%APPDATA%%\\FE\\logs)",
    )
    ap.add_argument(
        "--project",
        metavar="PATH",
        help="Project root for the suffix check (Temp\\UGCLanguage\\..., Temp\\Debug\\...)",
    )
    args = ap.parse_args(argv)

    project = None
    if args.project:
        project = Path(args.project).expanduser()
        if not project.is_dir():
            print(f"ERROR: project folder not found: {project}", file=sys.stderr)
            return 2
        project = project.resolve()

    log_path = Path(args.log).expanduser() if args.log else latest_fe_log()
    if log_path is None or not log_path.is_file():
        # NOTE: keep the backslashes out of the f-string expression —
        # backslash escapes inside f-string braces are Python 3.12+ only,
        # and this repo supports Python 3.11.
        shown_path = log_path or "(no *.log under %APPDATA%\\FE\\logs)"
        print(
            f"ERROR: FE log not found: {shown_path}",
            file=sys.stderr,
        )
        return 2
    try:
        raw = log_path.read_bytes()
        text = raw.decode("utf-8", errors="ignore")
    except OSError as exc:
        print(f"ERROR: cannot read log {log_path}: {exc}", file=sys.stderr)
        return 2

    print(f"LOG {log_path} size={len(raw)} mtime={local_iso(log_path.stat().st_mtime)}")
    print("PATTERN COUNTS (literal, case-sensitive):")
    counts, examples = analyse_log_text(text)
    for pat in PATTERNS:
        print(f"  {pat}: {counts[pat]}")
    for pat in EXAMPLE_PATTERNS:
        if pat in examples:
            print(f"  example[{pat}]: {examples[pat]}")
    risk = [f"{p}={counts[p]}" for p in RISK_PATTERNS if counts[p] > 0]
    tier3_example = examples.get("[tier3]", "")
    if "fail" in tier3_example.lower():
        risk.append("[tier3] failure example (see above)")
    if risk:
        print(
            "RISK FLAGS present: "
            + ", ".join(risk)
            + "  (check example timestamps are inside the Run window before judging the round)"
        )
    else:
        print(
            "RISK FLAGS: none (Failed to read cache / no prefab registered / Map not initialized all 0, no [tier3] failure example)"
        )
    if counts["[tier3]"] > 0 and "fail" not in tier3_example.lower():
        print(
            "NOTE: [tier3] lines present - inspect the example above; failures are a FAIL for the tier3 round."
        )

    if project is None:
        print("SUFFIX CHECK: SKIPPED (pass --project <path> to enable)")
        return 0
    _verdict, code = check_suffixes(project)
    return code


if __name__ == "__main__":
    sys.exit(main())
