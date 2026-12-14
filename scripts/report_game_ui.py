"""Summarize GameView HUD samples and inspect static UI hierarchy counts."""

import argparse
import json
import re
import tempfile
from collections import Counter
from pathlib import Path


def tree(node):
    counts = Counter([node.get("_tag", {}).get("type", "?")])
    for child in node.get("children", []):
        counts.update(tree(child))
    return counts


def descendants(node):
    yield node
    for child in node.get("children", []):
        yield from descendants(child)


def clone_cost(path, data):
    spec = {
        "InventoryUI.ui": ("ItemNode0", 11),
        "SeedShopUI2.ui": ("ShopGrid_Layout", 4),
    }
    if path.name not in spec:
        return
    key, n = spec[path.name]
    found = [v for v in descendants(data) if v.get("_entityName") == key]
    if len(found) != 1:
        return
    node = found[0]
    if key == "ShopGrid_Layout":
        if not node.get("children"):
            return
        node = node["children"][0]
    size = sum(tree(node).values())
    print(
        path.name,
        "baseline slots: template",
        size,
        "nodes x",
        n,
        "additional clones =",
        size * n,
        "extra nodes if copied in full",
    )


def inventory(assets, limit):
    rows = []
    for path in assets.rglob("*.ui"):
        try:
            text = path.read_text(encoding="utf-8-sig")
            data = json.loads(text.partition('\n//"{FE:')[0])
            counts = tree(data)
            clone_cost(path, data)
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


def markers(path, assets):
    names = {}
    if assets:
        source = (assets / "Scripts/Contracts/CustomEnum.fcc").read_text(
            encoding="utf8"
        )
        enum = source.split("enum UIType {", 1)[1].split("}", 1)[0]
        names = {
            number: name for name, number in re.findall(r"(\w+)\s*=\s*(\d+)", enum)
        }
    rows = []
    for match in re.finditer(
        r"\[U73\] (client|server) (\w+) ([\w.]+) (\d+) ([\d,;]+)",
        path.read_text(encoding="utf8", errors="replace"),
    ):
        side, stage, key, a, b = match.groups()
        name = names.get(key, key)
        if stage == "clones":
            pairs = re.findall(r"(\d+),(\d+);", b)
            print(
                side,
                name,
                stage,
                a,
                "slots",
                sum(int(y) - int(x) for x, y in pairs),
                "ms",
                len(pairs),
                "attempts",
            )
        else:
            print(side, name, stage, a, int(b) - int(a), "ms")
            if side == "client":
                rows.append((int(a), int(b), name))
    return rows


def samples(path, limit, events=()):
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
                    "cloneApi",
                    "cloneWidget",
                    "cloneInternal",
                    "cloneEntity",
                    "cloneHud",
                    "cloneData",
                )
            ):
                frames.append(row)
    print(
        len(frames),
        "visible HUD samples. Metrics = calls, inclusive ms, optional self ms excluding other measured children.",
    )
    for row in sorted(frames, key=lambda f: f["gapMs"], reverse=True)[:limit]:
        nearby = sorted(
            {
                name
                for start, end, name in events
                if start <= row["ts"] and end >= row["ts"] - row["gapMs"]
            }
        )
        print(
            row["ts"],
            row["pid"],
            row["frame"],
            row["gapMs"],
            "ms gap",
            "overlapping client labels",
            nearby,
            row["metrics"],
        )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--assets", type=Path)
    parser.add_argument(
        "--markers", type=Path, help="FE log from an instrumented test copy"
    )
    parser.add_argument("--log", type=Path)
    parser.add_argument("--limit", type=int, default=12)
    args = parser.parse_args()
    if args.assets:
        inventory(args.assets, args.limit)
    events = markers(args.markers, args.assets) if args.markers else []
    if args.log or not (args.assets or args.markers):
        samples(
            args.log or Path(tempfile.gettempdir()) / "fc-game-ui.jsonl",
            args.limit,
            events,
        )
