"""Shadow-parity report: align v2 shadow decisions with v1 executor verdicts.

Reads shadow-log.jsonl (v1 executor, project trail) and shadow-v2.jsonl
(v2 shadow decisions) from the wrapper cache root, filters to records at or
after --since (HH:MM:SS), pairs them sequentially per key12, classifies each
side into verdict families, and reports agreement plus divergences.

Families: hit / pass / full / delegate. v1 PASS has no shadow prediction
(shadow never iso-compiles) and is counted as equiv, excluded from the
agreement denominator. Pairing is order-based within each key12 group;
count mismatches are reported as slack, not hidden.

Usage:
  python tools/parity_report.py [--since 18:30:00] [--cache-root DIR]
"""

import argparse
import json
import pathlib
import sys

FULL = {
    "baseline-stored",
    "gate-blocked",
    "full-stored",
    "full-nostore",
    "lock-timeout-fallback",
    "hash-incomplete",
    "store-failed",
}


def fam_v1(verdict):
    if verdict == "HIT":
        return "hit"
    if verdict == "PASS":
        return "pass"
    if verdict == "delegate-direct":
        return "delegate"
    if verdict.startswith("fallback-"):
        return "full"
    if verdict in FULL:
        return "full"
    return "unknown:" + str(verdict)


def fam_v2(would):
    if would == "HIT":
        return "hit"
    if would == "delegate-direct":
        return "delegate"
    if would and (would.startswith("fallback-") or would in FULL):
        return "full"
    return "unknown:" + str(would)


def load(path):
    out = []
    if not path.exists():
        return out
    for line in path.read_text(encoding="utf-8", errors="replace").splitlines():
        line = line.strip()
        if not line:
            continue
        try:
            out.append(json.loads(line))
        except Exception:
            pass
    return out


def ts_of(rec):
    ts = str(rec.get("ts", ""))
    # v1: "HH:MM:SS"; v2: RFC3339 with date prefix - extract time part.
    if "T" in ts:
        return ts.split("T", 1)[1][:8]
    return ts[:8]


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument(
        "--since", default="00:00:00", help="HH:MM:SS lower bound (same day)"
    )
    ap.add_argument("--cache-root", default=None)
    a = ap.parse_args()
    root = (
        pathlib.Path(a.cache_root)
        if a.cache_root
        else pathlib.Path.home() / "AppData" / "Local" / "craftland-fccompile-cache"
    )
    v1 = [
        r
        for r in load(root / "shadow-log.jsonl")
        if ts_of(r) >= a.since and r.get("wrapper") != "2.0.0-shadow"
    ]
    v2 = [
        r
        for r in load(root / "shadow-v2.jsonl")
        if ts_of(r) >= a.since and r.get("mode") == "shadow"
    ]

    def key12(r):
        return str(r.get("key12") or str(r.get("key", ""))[:12])

    from collections import defaultdict

    g1, g2 = defaultdict(list), defaultdict(list)
    for r in v1:
        g1[key12(r)].append(r)
    for r in v2:
        g2[key12(r)].append(r)
    keys = sorted(set(g1) | set(g2))
    paired = agree = equiv = 0
    divergences = []
    for k in keys:
        a1, a2 = g1.get(k, []), g2.get(k, [])
        n = min(len(a1), len(a2))
        if len(a1) != len(a2):
            divergences.append((k, "COUNT", f"v1={len(a1)} v2={len(a2)}"))
        for i in range(n):
            paired += 1
            f1, f2 = (
                fam_v1(a1[i].get("verdict")),
                fam_v2(a2[i].get("wouldVerdict") or a2[i].get("verdict")),
            )
            if f1 == "pass":
                equiv += 1
                continue
            if f1 == f2:
                agree += 1
            else:
                divergences.append(
                    (
                        ts_of(a1[i]) + " " + k,
                        a1[i].get("verdict"),
                        a2[i].get("wouldVerdict"),
                        ",".join(a2[i].get("reasons") or []),
                    )
                )
    denom = paired - equiv
    pct = (100.0 * agree / denom) if denom else 0.0
    print(
        f"window since={a.since} v1={len(v1)} v2shadow={len(v2)} paired={paired} equivPASS={equiv}"
    )
    print(f"agreement: {agree}/{denom} = {pct:.1f}%")
    for d in divergences[:40]:
        print(" DIVERGE:", d)
    if len(divergences) > 40:
        print(f" ... and {len(divergences) - 40} more")
    return 0


if __name__ == "__main__":
    sys.exit(main())
