"""Read-only Craftland release audit. Never modifies or uploads a package."""

import argparse
import base64
import csv
import gzip
import hashlib
import json
from collections import Counter
from pathlib import Path
from zipfile import ZipFile

MARKERS = (
    b"GameApp.fc-u73.wasm",
    b"GameApp.fc-u11.wasm",
    b"[U73]",
    b"GameApp.fc-u7.wasm",
    b"EditorApp.fc-u5.wasm",
    b"fc-game-ui.jsonl",
    b"FCC_GAME_PROFILE",
    b"__fcGameProfile",
    b"fc_ms_createHud",
    b"\0asm\x01\0\0\0",
)


def clean(data, name):
    if any(marker in data for marker in MARKERS):
        raise ValueError(f"unexpected profiler or WASM in {name}")


def varint(data, pos):
    n = 0
    for shift in range(0, 70, 7):
        b = data[pos]
        pos += 1
        n |= (b & 127) << shift
        if b < 128:
            return n, pos
    raise ValueError("invalid varint")


def level(path):
    raw = path.read_bytes()
    clean(raw, path.name)
    body = None
    pos = 0
    while pos < len(raw):
        tag, pos = varint(raw, pos)
        value, pos = varint(raw, pos)
        if not tag or tag & 7 not in (0, 2):
            raise ValueError(f"unsupported envelope in {path.name}")
        if tag & 7 == 2:
            end = pos + value
            if end > len(raw):
                raise ValueError(f"truncated {path.name}")
            if tag == 18:
                if body is not None:
                    raise ValueError("duplicate level payload")
                body = gzip.decompress(raw[pos:end])
            pos = end
    if not body:
        raise ValueError(f"empty {path.name}")
    clean(body, path.name)
    return raw + body


def catalog(path):
    with path.open(encoding="utf-8-sig", newline="") as f:
        rows = list(csv.DictReader(f))
    if not rows:
        raise ValueError("empty package catalog")
    for row in rows:
        if (
            not all(row[k] for k in ("Type", "UUID", "Package"))
            or int(row["Size"]) < 0
            or len(base64.b64decode(row["SHA1"], validate=True)) != 20
        ):
            raise ValueError(f"bad asset record {row['UUID']}")
    return rows


def audit_zip(path, packages):
    with ZipFile(path) as z:
        files = [f.filename for f in z.infolist() if not f.is_dir()]
        if len(files) != len(set(files)):
            raise ValueError("duplicate ZIP member")
        entries = json.loads(z.read("manifest.json"))["filelist"]
        names = {entry["path"] for entry in entries}
        if (
            not names
            or len(names) != len(entries)
            or names != set(files) - {"manifest.json"}
        ):
            raise ValueError("manifest/ZIP file set mismatch")
        for e in entries:
            name = e["path"]
            data = z.read(name)
            clean(name.encode(), name)
            clean(data, name)
            if (
                len(data) != e["size"]
                or base64.b64encode(hashlib.sha1(data).digest()).decode() != e["sha1"]
            ):
                raise ValueError(f"size/hash mismatch {name}")
        print("ZIP members verified", len(names))
        for package in packages:
            root = "packages/" + package + "/"
            parts = {n[len(root) :] for n in names if n.startswith(root)}
            if not parts or (
                ".AutoPlatformed_" in package
                and not {"WebGL", "Android", "Ios"} <= parts
            ):
                raise ValueError(
                    f"missing package/platform or different export {package}"
                )


def audit(project, archive=None, baseline=None):
    if (project / "UI-PROBE-DO-NOT-PUBLISH.txt").exists():
        raise ValueError(
            "Diagnostic project copy. Use the original project for Release."
        )
    temp = project / "Temp"
    rows = catalog(temp / "PackageHistory/last_release.prl.csv")
    print("Assets", dict(Counter(r["Type"] for r in rows)))
    packages = {r["Package"] for r in rows}
    if baseline:
        ids = {(r["Type"], r["UUID"]) for r in rows}
        removed = {(r["Type"], r["UUID"]) for r in catalog(baseline)} - ids
        if removed:
            raise ValueError(
                f"review {len(removed)} removed assets, sample {sorted(removed)[:3]}"
            )
    levels = [
        level(temp / "Release" / name)
        for name in ("FEUserLevelData.bytes", "FEUserLevelData_Client.bytes")
    ]
    missing = [p for p in packages if not any(p.encode() in data for data in levels)]
    if missing:
        raise ValueError(f"package references missing {missing}")
    print("Release envelopes and package references verified", len(packages))
    if archive:
        audit_zip(archive, packages)
    else:
        print(
            "ZIP unchecked. Pass --zip from this export to check file hashes and platforms."
        )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("project", type=Path)
    parser.add_argument("--zip", type=Path)
    parser.add_argument(
        "--baseline", type=Path, help="previous known-good release PRL CSV"
    )
    args = parser.parse_args()
    audit(args.project, args.zip, args.baseline)
