"""Verify GIF/HUD outcomes after an asar swap.

Counts HUD creation failures and atlas PVR fetches in FE logs at/after a
given time, checks the PVR file state for the PVZ GIF atlas, and summarises
wrapper shadow verdicts in the same window. Exit 0 iff HUD failures == 0.

Usage:
  python tools/verify_gif_hud.py --since 18:40:00 [--project PVZ|DigAPet]
"""

import argparse
import hashlib
import json
import pathlib
import sys
from collections import Counter


def log_ts(line):
    # FE log lines start with "[YYYY-MM-DD HH:MM:SS.mmm]"
    if len(line) > 20 and line[0] == "[" and line[1:5].isdigit():
        return line[1:20]
    return ""


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--since", default="18:40:00", help="HH:MM:SS on 2026-12-11")
    ap.add_argument("--project", default="PVZ", choices=["PVZ", "DigAPet"])
    a = ap.parse_args()
    since_full = "2026-12-11 " + a.since
    fe = pathlib.Path.home() / "AppData" / "Roaming" / "FE" / "logs"
    hud = 0
    hud_first = ""
    pvr_loads = 0
    for lf in sorted(fe.iterdir()):
        if not lf.is_file() or "2026_12_11" not in lf.name:
            continue
        for line in lf.read_text(encoding="utf-8", errors="replace").splitlines():
            ts = log_ts(line)
            if not ts or ts < since_full:
                continue
            if "Failed to create CustomUI" in line or "HudAssetID is empty" in line:
                hud += 1
                if not hud_first:
                    hud_first = ts + " " + line[:160]
            if "merged_image.pvr" in line and "load cache" in line:
                pvr_loads += 1
    proj = (
        pathlib.Path(r"D:\Craftland Projects\PlantsVsZombiesFCC-ui-sync-qa")
        if a.project == "PVZ"
        else pathlib.Path(r"D:\Craftland Projects\DigAPet")
    )
    pvr = (
        proj
        / "Cache"
        / "Atlas"
        / "a-an28uud65d5-mwly49ni-ns9japuir5"
        / "WebGL"
        / "merged_image.pvr"
    )
    print("window since:", since_full, "project:", a.project)
    print("HUD failures in window:", hud)
    if hud_first:
        print(" first:", hud_first)
    print("PVR load-cache fetches in window:", pvr_loads)
    if pvr.exists():
        print(
            "PVR file: exists",
            pvr.stat().st_size,
            "bytes sha16:",
            hashlib.sha256(pvr.read_bytes()).hexdigest()[:16],
        )
    else:
        print("PVR file: MISSING (editor will regenerate on GIF material creation)")
    cache = pathlib.Path.home() / "AppData" / "Local" / "craftland-fccompile-cache"
    verdicts = Counter()
    for name in ("shadow-log.jsonl", "shadow-v2.jsonl"):
        p = cache / name
        if not p.exists():
            continue
        for line in p.read_text(encoding="utf-8", errors="replace").splitlines():
            try:
                r = json.loads(line)
            except Exception:
                continue
            ts = str(r.get("ts", ""))
            t = ts.split("T", 1)[1][:8] if "T" in ts else ts[:8]
            if t >= a.since:
                verdicts[str(r.get("verdict"))] += 1
    print("wrapper verdicts in window:", dict(verdicts))
    ok = hud == 0
    print(
        "RESULT:", "PASS (zero HUD failures)" if ok else "FAIL (HUD failures present)"
    )
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())
