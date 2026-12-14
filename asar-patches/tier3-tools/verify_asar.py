import hashlib
import json
import pathlib
import struct

V2 = pathlib.Path(
    r"C:\Users\hoangtuan.ngo_ctv\AppData\Local\Temp\opencode\craftland-perf\subagents2\atlas-tier3\app.asar"
)
T1 = pathlib.Path(
    r"C:\Users\hoangtuan.ngo_ctv\AppData\Local\Temp\opencode\craftland-perf\subagents2\asar-patched\app.asar"
)
PATCHED = pathlib.Path(
    r"C:\Users\hoangtuan.ngo_ctv\AppData\Local\Temp\opencode\craftland-perf\subagents2\atlas-tier3\extracted\js\common~EGD.b50e4727.js"
)
EXTRACT_OUT = pathlib.Path(
    r"C:\Users\hoangtuan.ngo_ctv\AppData\Local\Temp\opencode\craftland-perf\subagents2\atlas-tier3\verify-extract\js\common~EGD.b50e4727.js"
)
EGD = "js/common~EGD.b50e4727.js"


def parse(path):
    raw = path.read_bytes()
    a, b, c, d = struct.unpack_from("<IIII", raw, 0)
    aligned = ((d + 3) // 4) * 4
    assert a == 4 and b == 8 + aligned and c == aligned + 4, (a, b, c, d, aligned)
    assert raw[16 + d : 16 + aligned] == b" " * (aligned - d), "pad not spaces"
    hdr = json.loads(raw[16 : 16 + d].decode("utf-8"))
    leaves = []

    def w(node, prefix):
        for k, v in node.get("files", {}).items():
            p = f"{prefix}/{k}" if prefix else k
            if "files" in v:
                w(v, p)
            else:
                leaves.append((p, v))

    w(hdr, "")
    base = 16 + aligned
    blobs = {}
    for p, v in leaves:
        s = base + int(v["offset"])
        blobs[p] = raw[s : s + int(v["size"])]
    return raw, hdr, leaves, blobs


raw2, h2, l2, b2 = parse(V2)
raw1, h1, l1, b1 = parse(T1)
print("pickle/header fields consistent: OK")
print(
    "leaf count v2",
    len(l2),
    "tier1",
    len(l1),
    "same order:",
    [p for p, _ in l2] == [p for p, _ in l1],
)
assert [p for p, _ in l2] == [p for p, _ in l1]
order = sorted(l2, key=lambda pv: int(pv[1]["offset"]))
contig = all(
    int(order[i][1]["offset"]) + int(order[i][1]["size"])
    == int(order[i + 1][1]["offset"])
    for i in range(len(order) - 1)
)
print(
    "v2 offsets contiguous:",
    contig,
    "total data end == filesize-base:",
    int(order[-1][1]["offset"]) + int(order[-1][1]["size"]),
)
patched = PATCHED.read_bytes()
print("EGD in v2 == patched chunk:", b2[EGD] == patched)
n2 = dict(l2)[EGD]
print(
    "EGD size v2",
    n2["size"],
    "offset v2",
    n2["offset"],
    "(tier1 offset",
    dict(l1)[EGD]["offset"],
    ")",
)
print(
    "EGD integrity hash match:",
    n2["integrity"]["hash"] == hashlib.sha256(patched).hexdigest(),
    n2["integrity"]["hash"],
)
blocks_ok = n2["integrity"]["blocks"] == [
    hashlib.sha256(patched[i : i + 4194304]).hexdigest()
    for i in range(0, len(patched), 4194304)
]
print(
    "EGD integrity blocks match:",
    blocks_ok,
    "blockSize",
    n2["integrity"]["blockSize"],
    "nblocks",
    len(n2["integrity"]["blocks"]),
)
othersame = all(b2[p] == b1[p] for p, _ in l2 if p != EGD)
print("all non-EGD blobs byte-identical to tier1:", othersame)
# integrity self-check for all leaves in v2 (hash field)
bad = []
for p, v in l2:
    if v.get("integrity", {}).get("hash") != hashlib.sha256(b2[p]).hexdigest():
        bad.append(p)
print("leaves whose integrity.hash mismatches blob:", bad[:5], "count", len(bad))
# changed header fields summary vs tier1
diffs = []
m1 = dict(l1)
m2 = dict(l2)
for p, _ in l2:
    if m1[p] != m2[p]:
        keys = [k for k in set(m1[p]) | set(m2[p]) if m1[p].get(k) != m2[p].get(k)]
        diffs.append((p, keys))
print(
    "header nodes differing from tier1:",
    diffs if len(diffs) < 4 else f"{len(diffs)} nodes (offset shifts + EGD)",
)
print("  EGD differing keys:", [k for k in m1[EGD] if m1[EGD].get(k) != m2[EGD].get(k)])
EXTRACT_OUT.parent.mkdir(parents=True, exist_ok=True)
EXTRACT_OUT.write_bytes(b2[EGD])
print("extracted EGD to", EXTRACT_OUT, "sha256", hashlib.sha256(b2[EGD]).hexdigest())
print("v2 size", len(raw2), "tier1 size", len(raw1), "delta", len(raw2) - len(raw1))
