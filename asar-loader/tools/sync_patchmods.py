"""Sync _patchmods (manifest.json + modules/*.js) to a destination dir.

Copies the deployed-layout files that live at the repo root of
asar-loader/ (manifest.json + modules/*.js, the files named by the
manifest) into a destination _patchmods directory, then SHA256-verifies
every copied file against its source.

Safety contract (prototype scope -- this script never touches the live
Craftland Studio install unless explicitly told to):
  - --dest is REQUIRED. Running without it is an error (argparse exit 2).
    The intended test destination is the staging path
    asar-loader/staging/_patchmods/ (see README.md section 8).
  - Dry-run by default: without --apply the script prints the plan
    (source -> destination, bytes, SHA256, create/overwrite/unchanged)
    and writes NOTHING (it does not even create the destination dir).
  - --apply is required to write anything.
  - If the resolved destination is inside the live Studio install dir
    ($CRAFTLAND_STUDIO_DIR, default %LOCALAPPDATA%\\Programs\\Craftland Studio),
    the script refuses to run at all unless --allow-live is given.
    --allow-live alone still does not write: --apply is still required.
  - Never deletes anything. Unknown files already in the destination
    (e.g. a DISABLE kill switch, a probe module, notes) are preserved
    and listed as preserved; managed files that vanished from the
    source are reported, not deleted.

Usage:
  python tools/sync_patchmods.py --dest staging/_patchmods            # dry-run plan
  python tools/sync_patchmods.py --dest staging/_patchmods --apply    # copy + hash-verify
  python tools/sync_patchmods.py --dest <throwaway>/LocalData/Utilities/_patchmods --apply
  # Live install only after a separate parent-session decision:
  python tools/sync_patchmods.py --dest "<live>/LocalData/Utilities/_patchmods" --allow-live --apply
"""

import argparse
import hashlib
import json
import os
import pathlib
import sys

sys.stdout.reconfigure(encoding="utf-8", errors="replace")

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parent

LIVE_INSTALL = pathlib.Path(
    os.environ.get("CRAFTLAND_STUDIO_DIR")
    or str(
        pathlib.Path(os.environ.get("LOCALAPPDATA", ""))
        / "Programs"
        / "Craftland Studio"
    )
).resolve()

STAGING_HINT = "staging/_patchmods (under asar-loader/)"


def fail(msg):
    print("ERROR: " + msg, file=sys.stderr)
    sys.exit(2)


def sha256_bytes(data):
    return hashlib.sha256(data).hexdigest()


def is_inside(path, parent):
    try:
        path.resolve().relative_to(parent.resolve())
        return True
    except ValueError:
        return False
    except Exception:
        return str(path.resolve()).lower().startswith(str(parent).lower())


def main():
    ap = argparse.ArgumentParser(
        description="Sync manifest.json + modules/*.js into a _patchmods destination "
        "(dry-run by default; --dest required; testing dest: " + STAGING_HINT + ")",
    )
    ap.add_argument(
        "--dest",
        required=True,
        help="destination _patchmods dir (required; test with: " + STAGING_HINT + ")",
    )
    ap.add_argument(
        "--source",
        default=str(ROOT),
        help="repo layout root holding manifest.json + modules/ (default: asar-loader/)",
    )
    ap.add_argument(
        "--apply",
        action="store_true",
        help="actually write files (without this flag: dry-run plan only, nothing written)",
    )
    ap.add_argument(
        "--allow-live",
        action="store_true",
        help="permit a destination inside the live Craftland Studio install "
        "(still dry-run unless --apply is also given)",
    )
    args = ap.parse_args()

    source_root = pathlib.Path(args.source).resolve()
    dest_root = pathlib.Path(args.dest).resolve()

    # --- live-install guard -------------------------------------------------
    if is_inside(dest_root, LIVE_INSTALL) and not args.allow_live:
        fail(
            "refusing destination inside the live Craftland Studio install: "
            + str(dest_root)
            + " (pass --allow-live only for an explicit parent-approved live sync; "
            "the prototype default is a staging/throwaway dest such as "
            + STAGING_HINT
            + ")"
        )

    # --- source validation --------------------------------------------------
    manifest_src = source_root / "manifest.json"
    if not manifest_src.is_file():
        fail("source manifest not found: " + str(manifest_src))
    try:
        manifest = json.loads(manifest_src.read_text(encoding="utf-8"))
    except Exception as e:
        fail("source manifest unparseable (%s): %s" % (manifest_src, e))
    modules_dir = source_root / "modules"
    if not modules_dir.is_dir():
        fail("source modules dir not found: " + str(modules_dir))

    # Managed set: manifest.json + every modules/*.js in the source layout,
    # validated against the manifest module list (the snippets load exactly
    # the manifest-listed files; keep the two in lockstep).
    js_files = sorted(p.name for p in modules_dir.glob("*.js") if p.is_file())
    listed = []
    for m in manifest.get("modules") or []:
        f = (m or {}).get("file") or ""
        listed.append(f)
    for f in listed:
        name = pathlib.PurePosixPath(f.replace("\\", "/")).name
        if ("modules/" + name) != f.replace("\\", "/") or name not in js_files:
            fail(
                "manifest module file %r has no matching modules/%s in source"
                % (f, name)
            )
    listed_names = sorted(
        {pathlib.PurePosixPath(f.replace("\\", "/")).name for f in listed}
    )
    orphans = [n for n in js_files if n not in listed_names]
    if orphans:
        print(
            "NOTE: modules/*.js not listed in manifest (will still sync, loader will ignore them): %s"
            % ", ".join(orphans)
        )

    managed_rel = ["manifest.json"] + ["modules/" + n for n in js_files]

    # Refuse to sync a directory onto the source layout itself.
    if dest_root == source_root:
        fail("refusing --dest equal to the source layout root: " + str(dest_root))

    # --- plan ---------------------------------------------------------------
    plan = []  # (rel, src_path, dst_path, data, sha, action)
    for rel in managed_rel:
        src = source_root / rel
        if not src.is_file():
            fail("managed source file missing: " + str(src))
        data = src.read_bytes()
        sha = sha256_bytes(data)
        dst = dest_root / rel
        if dst.is_file():
            dst_sha = sha256_bytes(dst.read_bytes())
            action = "unchanged" if dst_sha == sha else "overwrite"
        else:
            action = "create"
        plan.append((rel, src, dst, data, sha, action))

    print("sync_patchmods plan")
    print(
        "  source:      %s (manifest version=%r stockPackage=%r modules=%s)"
        % (
            source_root,
            manifest.get("version"),
            manifest.get("stockPackage"),
            ", ".join(listed_names) or "(none)",
        )
    )
    print("  destination: %s" % dest_root)
    print(
        "  live install dir: %s%s"
        % (
            LIVE_INSTALL,
            "  <-- destination IS inside live install (--allow-live given)"
            if is_inside(dest_root, LIVE_INSTALL)
            else "",
        )
    )
    print(
        "  mode: %s"
        % (
            "APPLY (will write)"
            if args.apply
            else "DRY-RUN (no writes; pass --apply to write)"
        )
    )
    for rel, src, dst, data, sha, action in plan:
        print(
            "  %-28s -> %-28s %8d bytes sha256=%s %s"
            % (rel, rel, len(data), sha[:16] + "...", action.upper())
        )

    # Unknown destination files: preserved, never deleted. Managed-pattern
    # files in dest that are no longer in the source are also preserved
    # (reported only) -- this script deletes nothing, ever.
    preserved = []
    stale_managed = []
    if dest_root.is_dir():
        managed_set = set(managed_rel)
        for p in sorted(dest_root.rglob("*")):
            if not p.is_file():
                continue
            rel = p.relative_to(dest_root).as_posix()
            if rel in managed_set:
                continue
            if rel.startswith("modules/") and rel.endswith(".js"):
                stale_managed.append(rel)
            else:
                preserved.append(rel)
    for rel in preserved:
        print("  PRESERVE (unknown file, untouched): %s" % rel)
    for rel in stale_managed:
        print("  PRESERVE (modules/*.js not in source/manifest, untouched): %s" % rel)

    if not args.apply:
        print("DRY-RUN: no files written. Re-run with --apply to copy + SHA256-verify.")
        return

    # --- apply + verify -----------------------------------------------------
    for rel, src, dst, data, sha, action in plan:
        dst.parent.mkdir(parents=True, exist_ok=True)
        if action != "unchanged":
            dst.write_bytes(data)
    failures = []
    for rel, src, dst, data, sha, action in plan:
        if not dst.is_file():
            failures.append(rel + ": missing after copy")
            continue
        got = sha256_bytes(dst.read_bytes())
        ok = got == sha
        print("  VERIFY %s %s sha256=%s" % ("OK  " if ok else "FAIL", rel, got))
        if not ok:
            failures.append(rel + ": sha256 mismatch source=%s dest=%s" % (sha, got))
    if failures:
        print("SYNC FAILED (hash verification):")
        for f in failures:
            print("  - " + f)
        sys.exit(1)
    print(
        "SYNC OK: %d file(s) in %s hash-verified against %s (nothing deleted)"
        % (len(plan), dest_root, source_root)
    )


if __name__ == "__main__":
    main()
