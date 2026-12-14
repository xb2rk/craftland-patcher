"""Summarize GameView HUD samples and inspect static UI hierarchy counts."""

import argparse
import json
import tempfile
from collections import Counter
from pathlib import Path


def tree(node):
    counts = Counter([node.get("_tag", {}).get("type", "?")])
    for child in node.get("children", []):
        counts.update(tree(child))
    return counts


def inventory(assets, limit):
    rows = []
    for path in assets.rglob("*.ui"):
        try:
            text = path.read_text(encoding="utf-8-sig")
            data = json.loads(text.partition('\n//"{FE:')[0])
            counts = tree(data)
            branches = [
                (sum(tree(c).values()), c.get("_entityName", "?"))
                for c in data.get("children", [])
            ]
            rows.append(
                (sum(counts.values()), str(path.relative_to(assets)), counts, branches)
            )
        except (ValueError, AttributeError, TypeError) as err:
            print("Skipped", path.name, err)
    for n, path, counts, branches in sorted(rows, reverse=True)[:limit]:
        print(
            path,
            n,
            "entities",
            counts["UITextEntity"],
            "text",
            counts["UIImageEntity"],
            "images",
            sorted(branches, reverse=True)[:4],
        )


def samples(path, limit):
    frames = []
    with path.open(encoding="utf-8") as stream:
        for line in stream:
            row = json.loads(line)
            if row["hidden"]:
                continue
            metrics = row["metrics"]
            if any(
                k in metrics
                for k in (
                    "client",
                    "clientV2",
                    "createHud",
                    "createByAsset",
                    "fromAsset",
                    "widget",
                    "bindWidget",
                    "bindPanel",
                )
            ):
                frames.append(row)
    print(len(frames), "visible frames with HUD activity. Inclusive timings overlap.")
    for row in sorted(frames, key=lambda f: f["gapMs"], reverse=True)[:limit]:
        print(
            row["ts"], row["pid"], row["frame"], row["gapMs"], "ms gap", row["metrics"]
        )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--assets", type=Path)
    parser.add_argument("--log", type=Path)
    parser.add_argument("--limit", type=int, default=12)
    args = parser.parse_args()
    if args.assets:
        inventory(args.assets, args.limit)
    if args.log or not args.assets:
        samples(
            args.log or Path(tempfile.gettempdir()) / "fc-game-ui.jsonl", args.limit
        )
