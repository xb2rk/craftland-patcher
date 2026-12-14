"""Compare Studio bind bursts with PVZ assets. Times inside a call can overlap."""

import argparse
import json
from pathlib import Path

from report_game_ui import tree

FIELDS = (
    "bindWidget",
    "emptyData",
    "imageData",
    "labelData",
    "layoutData",
    "buttonData",
    "bindPanel",
    "profileBind",
)


def signature(assets, name):
    (path,) = assets.rglob(name + ".ui")
    data = json.loads(path.read_text(encoding="utf-8-sig").partition('\n//"{FE:')[0])
    counts = tree(data)
    return (
        sum(counts.values()) - 1,
        counts["UIEmptyEntity"],
        counts["UIImageEntity"],
        counts["UITextEntity"],
        counts["UILayoutEntityV2"],
        counts["UIButtonEntity"],
        0,
        counts["UIProfileEntity"],
    )


def match(row, board, hint):
    m = row["metrics"]
    keys = FIELDS if row["schema"] == 111 else FIELDS[:-1]
    observed = tuple(m.get(k, [0])[0] for k in keys)
    for n in range(1, 4):
        for h in (0, 1):
            if (
                observed
                == tuple(n * a + h * b for a, b in zip(board, hint))[: len(keys)]
            ):
                return f"{n} board + {h} hint candidate"
    return ""


def report(log, assets):
    board, hint = [
        signature(assets, n) for n in ("LeaderboardIngameUI", "HintDirection")
    ]
    print(FIELDS, board, hint)
    for line in log.open(encoding="utf8"):
        try:
            row = json.loads(line)
        except ValueError:
            continue
        if row.get("schema") not in (73, 111) or row.get("hidden"):
            continue
        m = row["metrics"]
        candidate = match(row, board, hint)
        if not candidate and row["schema"] == 73:
            continue
        if row["gapMs"] < 33 and not any(
            k in m
            for k in (
                "bindWidget",
                "spriteChanged",
                "spriteCallback",
                "entityCreated",
                "atlasLoaded",
                "requestSprite",
            )
        ):
            continue
        spans = [v[4] for v in m.values() if len(v) >= 6]
        origin = min(spans, default=0)
        print(
            row["ts"],
            row["pid"],
            row["frame"],
            row["gapMs"],
            candidate,
            "heap capacity",
            row.get("heapBytes"),
            "calls/inclusive/self/peak/start/end ms",
        )
        for k, v in sorted(m.items(), key=lambda item: item[1][2], reverse=True):
            if v[1] >= 1 or k in (
                "bindWidget",
                "profileBind",
                "receive",
                "sync",
                "entityCreated",
                "propertyChanged",
                "requestSprite",
                "delayedSprite",
                "spriteCallback",
                "applySprite",
                "atlasLoaded",
                "setSprite",
                "gcStep",
            ):
                print(" ", k, *v[:4], *(round(t - origin, 2) for t in v[4:6]))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("log", type=Path)
    parser.add_argument("assets", type=Path)
    args = parser.parse_args()
    report(args.log, args.assets)
