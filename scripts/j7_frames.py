"""Read Android SurfaceFlinger presentation times. No root, no device writes."""

import argparse
import json
from pathlib import Path
import shlex
import subprocess
import time


def present(raw):
    lines = raw.strip().splitlines()
    if not lines or not lines[0].strip().isdigit():
        raise ValueError(
            "No SurfaceFlinger latency data. Verify layer name and device access."
        )
    refresh = int(lines[0])
    rows = set()
    for line in lines[1:]:
        cols = line.split()
        if len(cols) == 3 and cols[1].isdigit():
            stamp = int(cols[1])
            if 0 < stamp < 2**63 - 1:
                rows.add(stamp)
    return refresh, sorted(rows)


def gaps(last, stamps):
    for stamp in stamps:
        if stamp <= last:
            continue
        if last:
            yield stamp, round((stamp - last) / 1e6, 3)
        last = stamp


def capture(query, layer, seconds, output, label=""):
    command = "--latency " + shlex.quote(layer)
    refresh, existing = present(query(command))
    last = max(existing, default=0)
    end = time.monotonic() + seconds
    count = 0
    peak = 0
    with output.open("x", encoding="utf8") as f:

        def emit(row):
            print(json.dumps(row), file=f, flush=True)

        emit(
            {
                "start": time.time_ns() // 1000000,
                "refreshNs": refresh,
                "layer": layer,
                "label": label,
            }
        )
        print("Capturing", label, "for", seconds, "seconds", flush=True)
        while time.monotonic() < end:
            time.sleep(0.35)
            _, rows = present(query(command))
            if not rows:
                continue
            # A non-overlapping ring may have lost samples. Never turn that
            # interval into a false measured stall.
            if last and last not in rows and rows[-1] > last:
                emit({"discontinuity": True, "observedMs": time.time_ns() // 1000000})
                last = 0
            for stamp, delta in gaps(last, rows):
                emit(
                    {
                        "presentNs": stamp,
                        "gapMs": delta,
                        "observedMs": time.time_ns() // 1000000,
                    }
                )
                count += 1
                peak = max(peak, delta)
            last = max(last, rows[-1])
    if not count:
        raise SystemExit("No new presented frames. Check the selected SurfaceView.")
    print(count, "intervals, worst gap", peak, "ms")


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--serial")
    p.add_argument("--adb", default="adb")
    p.add_argument(
        "--layer", help="exact SurfaceView layer. Omit to list available layers"
    )
    p.add_argument("--seconds", type=int, default=60)
    p.add_argument(
        "--label", default="", help="One action per capture, e.g. Inventory-first"
    )
    p.add_argument("--out", type=Path, default=Path("j7-frames.jsonl"))
    a = p.parse_args()
    cmd = [a.adb] + (["-s", a.serial] if a.serial else [])

    def query(args):
        return subprocess.check_output(
            cmd + ["shell", "dumpsys SurfaceFlinger " + args],
            timeout=8,
            encoding="utf8",
            errors="replace",
        )

    layers = query("--list").splitlines()
    if not a.layer:
        print("\n".join(layers))
    elif a.layer not in layers or not 1 <= a.seconds <= 600:
        p.error("Choose an exact layer and 1–600 seconds")
    else:
        capture(query, a.layer, a.seconds, a.out, a.label)
