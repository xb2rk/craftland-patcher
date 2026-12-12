"""Validate active patch specs in specs/*.json (superseded/ is excluded).

Checks, per spec file in the specs directory (non-recursive, so the
superseded/ subfolder is never picked up):
  - top-level id / title / risk present and non-empty, files a non-empty list
  - id unique across the directory
  - every file entry has a path and exactly one of replacements / replace_file
  - every replacement has find (non-empty), replace (string) and count >= 1
  - no duplicate find within the same file path of one spec

Usage:
  python tools/validate_specs.py [--specs-dir DIR]

Exits 0 when all specs are valid, 1 with the list of errors otherwise.
Importable check: validate_specs_dir(specs_dir) -> list of error strings
(empty list means valid).
"""

import argparse
import json
import pathlib
import sys

sys.stdout.reconfigure(encoding="utf-8", errors="replace")

TOOLS_DIR = pathlib.Path(__file__).resolve().parent
REPO = TOOLS_DIR.parent


def _non_empty_str(v):
    """True when value is a non-empty string."""
    return isinstance(v, str) and bool(v.strip())


def validate_specs_dir(specs_dir):
    """Validate all active specs in a directory; return a list of error strings."""
    specs_dir = pathlib.Path(specs_dir)
    errors = []
    if not specs_dir.is_dir():
        return [f"specs dir not found: {specs_dir}"]
    paths = sorted(specs_dir.glob("*.json"))
    if not paths:
        return [f"no *.json specs found in {specs_dir}"]
    seen_ids = {}
    for path in paths:
        label = str(path)
        try:
            spec = json.loads(path.read_text(encoding="utf-8"))
        except Exception as e:
            errors.append(f"{label}: invalid JSON: {e}")
            continue
        if not isinstance(spec, dict):
            errors.append(f"{label}: top level must be a JSON object")
            continue
        sid = spec.get("id")
        if not _non_empty_str(sid):
            errors.append(f"{label}: missing or empty 'id'")
        elif sid in seen_ids:
            errors.append(f"duplicate spec id '{sid}' in {seen_ids[sid]} and {path}")
        else:
            seen_ids[sid] = path
        for field in ("title", "risk"):
            if not _non_empty_str(spec.get(field)):
                errors.append(f"{label}: missing or empty '{field}'")
        files = spec.get("files")
        if not isinstance(files, list) or not files:
            errors.append(f"{label}: 'files' must be a non-empty list")
            continue
        # find -> first index, per file path, across this spec's entries
        finds_by_path = {}
        for entry in files:
            if not isinstance(entry, dict):
                errors.append(f"{label}: file entry must be an object: {entry!r}")
                continue
            fpath = entry.get("path")
            if not _non_empty_str(fpath):
                errors.append(f"{label}: file entry missing 'path'")
                continue
            has_repl = "replacements" in entry
            has_file = "replace_file" in entry
            if has_repl == has_file:
                errors.append(
                    f"{label}: {fpath}: give exactly one of 'replacements' / 'replace_file'"
                )
                continue
            if has_file:
                rf = entry["replace_file"]
                if not isinstance(rf, dict) or not _non_empty_str(rf.get("source")):
                    errors.append(
                        f"{label}: {fpath}: 'replace_file' must be an object with a 'source'"
                    )
                continue
            repls = entry["replacements"]
            if not isinstance(repls, list) or not repls:
                errors.append(
                    f"{label}: {fpath}: 'replacements' must be a non-empty list"
                )
                continue
            seen_finds = finds_by_path.setdefault(fpath, {})
            for idx, r in enumerate(repls):
                where = f"{label}: {fpath} replacements[{idx}]"
                if not isinstance(r, dict):
                    errors.append(f"{where}: replacement must be an object")
                    continue
                find = r.get("find")
                if not isinstance(find, str) or find == "":
                    errors.append(f"{where}: missing or empty 'find'")
                elif find in seen_finds:
                    errors.append(
                        f"{label}: {fpath}: duplicate 'find' at replacements[{idx}] (first at replacements[{seen_finds[find]}]): {find[:90]!r}"
                    )
                else:
                    seen_finds[find] = idx
                if "replace" not in r or not isinstance(r.get("replace"), str):
                    errors.append(f"{where}: missing or non-string 'replace'")
                if "count" not in r:
                    errors.append(f"{where}: missing 'count'")
                else:
                    c = r["count"]
                    if isinstance(c, bool) or not isinstance(c, int) or c < 1:
                        errors.append(
                            f"{where}: 'count' must be an integer >= 1, got {c!r}"
                        )
    return errors


def main():
    """CLI entry: validate specs and report errors."""
    ap = argparse.ArgumentParser(description="Validate active specs/*.json patch specs")
    ap.add_argument(
        "--specs-dir",
        default=str(REPO / "specs"),
        help="directory holding *.spec.json files (default: specs/)",
    )
    args = ap.parse_args()
    errors = validate_specs_dir(args.specs_dir)
    if errors:
        print("SPEC VALIDATION FAILED:")
        for e in errors:
            print("ERROR:", e)
        return 1
    n = len(list(pathlib.Path(args.specs_dir).glob("*.json")))
    print(f"OK: {n} spec(s) valid in {args.specs_dir}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
