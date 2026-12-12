#!/usr/bin/env python3
"""Snapshot / compare Cache\\packages + Cache\\Atlas for app.asar acceptance.

Read-only w.r.t. the project: the only file written is the snapshot JSON
(snapshot mode, path chosen by the caller).

Scope (same as the original list-mtimes.ps1):
  Cache\\packages\\  every file, recursive
  Cache\\Atlas\\     only *.pck and *.pck.fp.json, recursive
                     (use --all-atlas-files to inventory every Atlas file)

Examples:
  python check_packages.py --project "D:\\Craftland Projects\\MyProject" --snapshot round1.json
  python check_packages.py --project "D:\\Craftland Projects\\MyProject" --compare round1.json

Exit codes: 0 = snapshot written / compare found no diffs
            1 = compare found diffs (see SUMMARY line)
            2 = usage / IO error
"""

import argparse
import hashlib
import json
import sys
from datetime import datetime, timezone
from pathlib import Path

SIDECAR_SUFFIX = ".fp.json"
HASH_CHUNK = 1024 * 1024


def iso_utc(mtime):
    """Format a timestamp as UTC ISO time."""
    return (
        datetime.fromtimestamp(mtime, tz=timezone.utc)
        .isoformat()
        .replace("+00:00", "Z")
    )


def hash_file(path):
    """Return the SHA-256 hex digest of a file."""
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(HASH_CHUNK), b""):
            h.update(chunk)
    return h.hexdigest()


def iter_files(project, include_all_atlas):
    """Yield (path, area) for every in-scope file under the project Cache."""
    packages = project / "Cache" / "packages"
    if packages.is_dir():
        for p in sorted(packages.rglob("*")):
            if p.is_file():
                yield p, "Cache/packages"
    atlas = project / "Cache" / "Atlas"
    if atlas.is_dir():
        for p in sorted(atlas.rglob("*")):
            if not p.is_file():
                continue
            if (
                include_all_atlas
                or p.name.endswith(".pck")
                or p.name.endswith(".pck.fp.json")
            ):
                yield p, "Cache/Atlas"


def inventory(project, no_hash, include_all_atlas):
    """Build the package/atlas inventory (relative path, size, sha256, mtime)."""
    files = []
    errors = []
    missing_scopes = []
    for sub in ("Cache/packages", "Cache/Atlas"):
        if not (project / sub).is_dir():
            missing_scopes.append(sub)
    if len(missing_scopes) == 2:
        return files, errors, missing_scopes
    for path, _area in iter_files(project, include_all_atlas):
        rel = path.relative_to(project).as_posix()
        try:
            st = path.stat()
            digest = None if no_hash else hash_file(path)
        except OSError as exc:
            errors.append({"rel_path": rel, "error": str(exc)})
            continue
        files.append(
            {
                "rel_path": rel,
                "size": st.st_size,
                "sha256": digest,
                "mtime_utc": iso_utc(st.st_mtime),
            }
        )
    files.sort(key=lambda r: r["rel_path"])
    return files, errors, missing_scopes


def sidecar_stats(files):
    """Count .fp.json sidecars and payloads missing them."""
    rels = [f["rel_path"] for f in files]
    rel_set = set(rels)
    fp = [r for r in rels if r.rsplit("/", 1)[-1].endswith(SIDECAR_SUFFIX)]
    packages_payload = [
        r
        for r in rels
        if r.startswith("Cache/packages/")
        and not r.rsplit("/", 1)[-1].endswith(SIDECAR_SUFFIX)
    ]
    atlas_pck = [
        r
        for r in rels
        if r.startswith("Cache/Atlas/") and r.rsplit("/", 1)[-1].endswith(".pck")
    ]
    return {
        "fp_json_count": len(fp),
        "fp_json_in_packages": sum(1 for r in fp if r.startswith("Cache/packages/")),
        "fp_json_in_atlas": sum(1 for r in fp if r.startswith("Cache/Atlas/")),
        "packages_payload_count": len(packages_payload),
        "packages_payload_without_sidecar": [
            r for r in packages_payload if r + SIDECAR_SUFFIX not in rel_set
        ],
        "atlas_pck_count": len(atlas_pck),
        "atlas_pck_without_sidecar": [
            r for r in atlas_pck if r + SIDECAR_SUFFIX not in rel_set
        ],
    }


def area_counts(files):
    """Summarise inventory entries per top-level area."""
    counts = {"Cache/packages": 0, "Cache/Atlas": 0}
    for f in files:
        for area in counts:
            if f["rel_path"].startswith(area + "/"):
                counts[area] += 1
                break
    return counts


def print_sidecar_summary(stats, counts):
    """Print the sidecar coverage summary lines."""
    print(f"  Cache/packages: files={counts['Cache/packages']}")
    print(f"  Cache/Atlas:    files={counts['Cache/Atlas']}")
    print(
        f"  sidecar .fp.json: total={stats['fp_json_count']} "
        f"(packages={stats['fp_json_in_packages']}, Atlas={stats['fp_json_in_atlas']})"
    )
    print(
        f"  packages payload without sidecar: {len(stats['packages_payload_without_sidecar'])}"
        f"/{stats['packages_payload_count']}"
    )
    print(
        f"  Atlas .pck without sidecar:       {len(stats['atlas_pck_without_sidecar'])}"
        f"/{stats['atlas_pck_count']}"
    )


def build_snapshot(project, no_hash, include_all_atlas):
    """Create a snapshot dict for a project directory."""
    files, errors, missing_scopes = inventory(project, no_hash, include_all_atlas)
    stats = sidecar_stats(files)
    return {
        "schema_version": 1,
        "tool": "check_packages.py",
        "created_at_utc": iso_utc(datetime.now(timezone.utc).timestamp()),
        "project": str(project),
        "options": {"no_hash": no_hash, "include_all_atlas_files": include_all_atlas},
        "missing_scopes": missing_scopes,
        "errors": errors,
        "summary": {
            "file_count": len(files),
            "total_bytes": sum(f["size"] for f in files),
            "by_area": area_counts(files),
            **stats,
        },
        "files": files,
    }


def cmd_snapshot(args, project):
    """Snapshot mode: write the inventory JSON to --out."""
    snap = build_snapshot(project, args.no_hash, args.all_atlas_files)
    if snap["missing_scopes"] == ["Cache/packages", "Cache/Atlas"]:
        print(
            "ERROR: neither Cache\\packages nor Cache\\Atlas exists under project",
            file=sys.stderr,
        )
        return 2
    out = Path(args.snapshot).expanduser()
    try:
        out.parent.mkdir(parents=True, exist_ok=True)
        out.write_text(
            json.dumps(snap, indent=2, ensure_ascii=False) + "\n", encoding="utf-8"
        )
    except OSError as exc:
        print(f"ERROR: cannot write snapshot {out}: {exc}", file=sys.stderr)
        return 2
    for sub in snap["missing_scopes"]:
        print(
            f"WARNING: {sub} not found under project (recorded in snapshot)",
            file=sys.stderr,
        )
    for err in snap["errors"]:
        print(
            f"WARNING: unreadable file skipped: {err['rel_path']}: {err['error']}",
            file=sys.stderr,
        )
    print(f"SNAPSHOT files={snap['summary']['file_count']} -> {out}")
    print_sidecar_summary(snap["summary"], snap["summary"]["by_area"])
    return 0


def _fmt_change_detail(base, cur):
    """Format one added/deleted/changed entry for display."""
    parts = []
    if base.get("mtime_utc") != cur.get("mtime_utc"):
        parts.append(f"mtime {base.get('mtime_utc', '')} -> {cur.get('mtime_utc', '')}")
    if base.get("size") != cur.get("size"):
        parts.append(f"size {base.get('size', '')} -> {cur.get('size', '')}")
    if base.get("sha256") and cur.get("sha256") and base["sha256"] != cur["sha256"]:
        parts.append(f"sha256 {base['sha256'][:12]}... -> {cur['sha256'][:12]}...")
    return " ".join(parts)


def cmd_compare(args, project):
    """Compare mode: diff the live inventory against a snapshot file."""
    base_path = Path(args.compare).expanduser()
    try:
        baseline = json.loads(base_path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as exc:
        print(
            f"ERROR: cannot read baseline snapshot {base_path}: {exc}", file=sys.stderr
        )
        return 2
    base_files = baseline.get("files")
    if not isinstance(base_files, list):
        print(
            f"ERROR: {base_path} is not a check_packages.py snapshot (no 'files' list)",
            file=sys.stderr,
        )
        return 2
    base_opts = baseline.get("options") or {}
    no_hash = args.no_hash or bool(base_opts.get("no_hash"))
    include_all_atlas = args.all_atlas_files or bool(
        base_opts.get("include_all_atlas_files")
    )

    files, errors, missing_scopes = inventory(project, no_hash, include_all_atlas)
    for sub in missing_scopes:
        print(f"WARNING: {sub} not found under project", file=sys.stderr)
    for err in errors:
        print(
            f"WARNING: unreadable file skipped: {err['rel_path']}: {err['error']}",
            file=sys.stderr,
        )

    base_map = {}
    for row in base_files:
        rel = row.get("rel_path")
        if rel in base_map:
            print(f"ERROR: duplicate rel_path in baseline: {rel}", file=sys.stderr)
            return 2
        base_map[rel] = row
    cur_map = {f["rel_path"]: f for f in files}

    diffs = []
    unchanged = 0
    for rel in sorted(cur_map):
        cur = cur_map[rel]
        if rel not in base_map:
            diffs.append(("ADDED", rel, f"size {cur['size']} mtime {cur['mtime_utc']}"))
            continue
        base = base_map[rel]
        same = base.get("mtime_utc") == cur.get("mtime_utc") and base.get(
            "size"
        ) == cur.get("size")
        if base.get("sha256") and cur.get("sha256"):
            same = same and base["sha256"] == cur["sha256"]
        if same:
            unchanged += 1
        else:
            diffs.append(("CHANGED", rel, _fmt_change_detail(base, cur)))
    for rel in sorted(base_map):
        if rel not in cur_map:
            b = base_map[rel]
            diffs.append(
                (
                    "DELETED",
                    rel,
                    f"size {b.get('size', '')} mtime {b.get('mtime_utc', '')}",
                )
            )

    for status, rel, detail in sorted(diffs, key=lambda d: (d[1], d[0])):
        print(f"{status} {rel} {detail}".rstrip())
    n_changed = sum(1 for d in diffs if d[0] == "CHANGED")
    n_added = sum(1 for d in diffs if d[0] == "ADDED")
    n_deleted = sum(1 for d in diffs if d[0] == "DELETED")
    print(
        f"SUMMARY unchanged={unchanged} changed={n_changed} added={n_added} "
        f"deleted={n_deleted} totalNow={len(files)}"
    )
    cur_stats = sidecar_stats(files)
    base_stats = baseline.get("summary") or {}
    print(
        f"SIDECAR .fp.json now={cur_stats['fp_json_count']} baseline={base_stats.get('fp_json_count', '?')} "
        f"packagesPayloadWithoutSidecar={len(cur_stats['packages_payload_without_sidecar'])} "
        f"atlasPckWithoutSidecar={len(cur_stats['atlas_pck_without_sidecar'])}"
    )
    return 0 if not diffs else 1


def main(argv=None):
    """CLI entry for snapshot/compare modes."""
    ap = argparse.ArgumentParser(
        description="Snapshot/compare Cache\\packages + Cache\\Atlas (read-only)."
    )
    ap.add_argument(
        "--project",
        required=True,
        help="Project root folder (the folder containing Cache\\)",
    )
    group = ap.add_mutually_exclusive_group(required=True)
    group.add_argument(
        "--snapshot",
        metavar="FILE",
        help="Write a JSON snapshot of the current tree to FILE",
    )
    group.add_argument(
        "--compare",
        metavar="FILE",
        help="Compare the current tree against a snapshot JSON",
    )
    ap.add_argument(
        "--no-hash",
        action="store_true",
        help="Skip SHA256 (mtime+size only; faster on huge projects)",
    )
    ap.add_argument(
        "--all-atlas-files",
        action="store_true",
        help="Inventory every file under Cache\\Atlas (default: only *.pck + *.pck.fp.json)",
    )
    args = ap.parse_args(argv)

    project = Path(args.project).expanduser()
    if not project.is_dir():
        print(f"ERROR: project folder not found: {project}", file=sys.stderr)
        return 2
    project = project.resolve()
    if args.snapshot:
        return cmd_snapshot(args, project)
    return cmd_compare(args, project)


if __name__ == "__main__":
    sys.exit(main())
