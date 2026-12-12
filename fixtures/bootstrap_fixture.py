#!/usr/bin/env python3
"""Bootstrap a clean Craftland project fixture from a template project.

Copies only Assets/, Libraries/ and fcconfig.json from --template into
--target, skipping Cache/, Temp/, .git/, graphify-out/, tools/ and .codex/
at any depth, then creates the empty runtime structure:

    <target>/Temp/UGCLanguage/editorGen/   (empty)
    <target>/Temp/UGCLanguage/compiled/    (empty)

This replaces archiving a whole copied project (e.g. wrapper-test/projUi):
regenerate the fixture on demand instead of storing hundreds of MB.

Default mode is dry-run: it only prints the plan and writes nothing.
Pass --execute to perform the copy for real.
"""

import argparse
import shutil
import sys
from pathlib import Path

EXCLUDED_NAMES = {"cache", "temp", ".git", "graphify-out", "tools", ".codex"}
COPY_DIRS = ("Assets", "Libraries")
COPY_FILES = ("fcconfig.json",)
EMPTY_DIRS = (
    Path("Temp") / "UGCLanguage" / "editorGen",
    Path("Temp") / "UGCLanguage" / "compiled",
)


def is_excluded(rel_parts):
    """True when a relative path is excluded from the fixture copy."""
    return any(p.lower() in EXCLUDED_NAMES for p in rel_parts)


def build_plan(template, target):
    """Return (plan_lines, summary) without touching the filesystem for writes."""
    lines = []
    summary = {
        "files": 0,
        "bytes": 0,
        "dirs_created": 0,
        "skipped_dirs": [],
        "warnings": [],
        "per_source": {},
    }

    for name in COPY_DIRS:
        src_dir = template / name
        stats = {"files": 0, "bytes": 0}
        summary["per_source"][name] = stats
        if not src_dir.is_dir():
            summary["warnings"].append(f"{name}/ not found in template (skipped)")
            lines.append(f"SKIP  {name}/ (missing in template)")
            continue
        lines.append(f"SOURCE {name}/")

        def _walk(dir_path, rel):
            # rel is relative to template root, e.g. Assets/Sub
            dirs_here = []
            for entry in sorted(dir_path.iterdir(), key=lambda p: p.name.lower()):
                entry_rel = rel / entry.name
                if entry.is_dir() and not entry.is_symlink():
                    if entry.name.lower() in EXCLUDED_NAMES:
                        summary["skipped_dirs"].append(str(entry_rel) + "/")
                        lines.append(f"PRUNE {entry_rel}/ (excluded name)")
                        continue
                    dirs_here.append((entry, entry_rel))
                elif entry.is_symlink() and entry.is_dir():
                    summary["skipped_dirs"].append(str(entry_rel) + "/ (symlink dir)")
                    lines.append(f"SKIP  {entry_rel}/ (symlink directory)")
                else:
                    if is_excluded(entry_rel.parts):
                        continue
                    try:
                        size = entry.stat().st_size
                    except OSError as exc:
                        summary["warnings"].append(f"cannot stat {entry_rel}: {exc}")
                        continue
                    stats["files"] += 1
                    stats["bytes"] += size
                    summary["files"] += 1
                    summary["bytes"] += size
                    lines.append(
                        f"COPY  {entry_rel} -> {target / entry_rel} ({size} bytes)"
                    )
            for sub_dir, sub_rel in dirs_here:
                lines.append(f"MKDIR {target / sub_rel}")
                summary["dirs_created"] += 1
                _walk(sub_dir, sub_rel)

        lines.append(f"MKDIR {target / name}")
        summary["dirs_created"] += 1
        _walk(src_dir, Path(name))

    for name in COPY_FILES:
        src_file = template / name
        stats = {"files": 0, "bytes": 0}
        summary["per_source"][name] = stats
        if not src_file.is_file():
            summary["warnings"].append(f"{name} not found in template (skipped)")
            lines.append(f"SKIP  {name} (missing in template)")
            continue
        size = src_file.stat().st_size
        stats["files"] = 1
        stats["bytes"] = size
        summary["files"] += 1
        summary["bytes"] += size
        lines.append(f"COPY  {name} -> {target / name} ({size} bytes)")

    for rel in EMPTY_DIRS:
        lines.append(f"MKDIR {target / rel} (empty)")
        summary["dirs_created"] += 1

    return lines, summary


def execute_plan(template, target, lines, summary):
    """Execute a collection plan produced by the planner."""
    copied = 0
    for name in COPY_DIRS:
        src_dir = template / name
        if not src_dir.is_dir():
            continue

        def _copy(dir_path, rel):
            nonlocal copied
            (target / rel).mkdir(parents=True, exist_ok=True)
            for entry in sorted(dir_path.iterdir(), key=lambda p: p.name.lower()):
                entry_rel = rel / entry.name
                if entry.is_dir() and not entry.is_symlink():
                    if entry.name.lower() in EXCLUDED_NAMES:
                        continue
                    _copy(entry, entry_rel)
                elif entry.is_symlink() and entry.is_dir():
                    continue
                else:
                    if is_excluded(entry_rel.parts):
                        continue
                    dest = target / entry_rel
                    dest.parent.mkdir(parents=True, exist_ok=True)
                    shutil.copy2(entry, dest)
                    copied += 1

        _copy(src_dir, Path(name))

    for name in COPY_FILES:
        src_file = template / name
        if src_file.is_file():
            dest = target / name
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(src_file, dest)
            copied += 1

    for rel in EMPTY_DIRS:
        (target / rel).mkdir(parents=True, exist_ok=True)
    return copied


def main(argv=None):
    # Project paths may contain non-ASCII names; never crash on cp1252 consoles.
    """CLI entry: plan (dry-run) or execute a fixture bootstrap copy."""
    try:
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
        sys.stderr.reconfigure(encoding="utf-8", errors="replace")
    except (AttributeError, ValueError):
        pass
    parser = argparse.ArgumentParser(
        description="Bootstrap a project fixture (Assets/ + Libraries/ + fcconfig.json) "
        "from a template project, with empty Temp/UGCLanguage structure."
    )
    parser.add_argument(
        "--template", required=True, help="Source project directory (read-only)"
    )
    parser.add_argument(
        "--target", required=True, help="Target fixture directory to create/populate"
    )
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument(
        "--dry-run",
        action="store_true",
        help="Only print the plan, write nothing (this is the default)",
    )
    mode.add_argument(
        "--execute",
        action="store_true",
        help="Actually copy files and create directories",
    )
    args = parser.parse_args(argv)

    template = Path(args.template)
    target = Path(args.target)
    execute = bool(args.execute)

    if not template.is_dir():
        print(f"ERROR: template is not a directory: {template}", file=sys.stderr)
        return 2

    # Safety: never copy a project into itself or its own subtree.
    try:
        template_resolved = template.resolve()
        target_resolved = target.resolve()
    except OSError:
        template_resolved, target_resolved = template, target
    if (
        target_resolved == template_resolved
        or template_resolved in target_resolved.parents
        or target_resolved in template_resolved.parents
    ):
        print(
            "ERROR: --target must not be the template, inside it, or contain it",
            file=sys.stderr,
        )
        return 2

    lines, summary = build_plan(template, target)

    def mb(n):
        """Format a byte count as mebibytes (two decimals)."""
        return f"{n / 1048576:.2f} MiB"

    print("=== bootstrap_fixture plan ===")
    print(
        f"mode     : {'EXECUTE' if execute else 'DRY-RUN (default, nothing will be written)'}"
    )
    print(f"template : {template}")
    print(f"target   : {target}")
    print("excluded names (any depth): " + ", ".join(sorted(EXCLUDED_NAMES)))
    print("--- per-source totals ---")
    for name, stats in summary["per_source"].items():
        print(
            f"{name}: {stats['files']} files, {stats['bytes']} bytes ({mb(stats['bytes'])})"
        )
    print(
        f"TOTAL: {summary['files']} files, {summary['bytes']} bytes ({mb(summary['bytes'])}), "
        f"{summary['dirs_created']} directories to create"
    )
    if summary["skipped_dirs"]:
        print(f"skipped/pruned dirs ({len(summary['skipped_dirs'])}):")
        for skipped in summary["skipped_dirs"]:
            print(f"  PRUNE {skipped}")
    for warning in summary["warnings"]:
        print(f"WARNING: {warning}")
    print("--- plan ---")
    for line in lines:
        print(line)

    if not execute:
        print("DRY-RUN: no files written. Re-run with --execute to perform the copy.")
        return 0

    copied = execute_plan(template, target, lines, summary)
    for rel in EMPTY_DIRS:
        print(f"MKDIR {target / rel} (empty)")
    print(
        f"EXECUTE done: copied {copied} files, {summary['bytes']} bytes into {target}"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
