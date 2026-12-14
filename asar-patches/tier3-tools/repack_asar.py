import copy
import hashlib
import json
import pathlib
import struct

BASE = pathlib.Path(
    r"C:\Users\hoangtuan.ngo_ctv\AppData\Local\Temp\opencode\craftland-perf\subagents2\asar-patched\app.asar"
)
PATCHED = pathlib.Path(
    r"C:\Users\hoangtuan.ngo_ctv\AppData\Local\Temp\opencode\craftland-perf\subagents2\atlas-tier3\extracted\js\common~EGD.b50e4727.js"
)
OUT = pathlib.Path(
    r"C:\Users\hoangtuan.ngo_ctv\AppData\Local\Temp\opencode\craftland-perf\subagents2\atlas-tier3\app.asar"
)
EGD_PATH = "js/common~EGD.b50e4727.js"
BLOCK = 4194304

raw = BASE.read_bytes()
fa, fb, fc, flen = struct.unpack_from("<IIII", raw, 0)
aligned0 = ((flen + 3) // 4) * 4
base0 = 16 + aligned0
hdr = json.loads(raw[16 : 16 + flen].decode("utf-8"))

leaves = []  # (path, node)


def walk(node, prefix):
    for k, v in node.get("files", {}).items():
        p = f"{prefix}/{k}" if prefix else k
        if "files" in v:
            walk(v, p)
        else:
            leaves.append((p, v))


walk(hdr, "")
assert all("offset" in v for _, v in leaves), "unexpected unpacked/link leaf"
order = sorted(leaves, key=lambda pv: int(pv[1]["offset"]))
# contiguity sanity
for i in range(len(order) - 1):
    assert int(order[i][1]["offset"]) + int(order[i][1]["size"]) == int(
        order[i + 1][1]["offset"]
    ), "non-contiguous tier1 layout"
blobs = {}
for p, v in order:
    s = base0 + int(v["offset"])
    blobs[p] = raw[s : s + int(v["size"])]
egd_old = blobs[EGD_PATH]
egd_new = PATCHED.read_bytes()
print(
    "EGD old size",
    len(egd_old),
    "new size",
    len(egd_new),
    "delta",
    len(egd_new) - len(egd_old),
)
print("EGD old sha256", hashlib.sha256(egd_old).hexdigest())
print("EGD new sha256", hashlib.sha256(egd_new).hexdigest())


def integrity(data):
    return {
        "algorithm": "SHA256",
        "hash": hashlib.sha256(data).hexdigest(),
        "blockSize": BLOCK,
        "blocks": [
            hashlib.sha256(data[i : i + BLOCK]).hexdigest()
            for i in range(0, len(data), BLOCK)
        ]
        or [hashlib.sha256(b"").hexdigest()],
    }


def build(replacements):
    h = copy.deepcopy(hdr)
    nodes = {}

    def w2(node, prefix):
        for k, v in node.get("files", {}).items():
            p = f"{prefix}/{k}" if prefix else k
            if "files" in v:
                w2(v, p)
            else:
                nodes[p] = v

    w2(h, "")
    off = 0
    data_parts = []
    for p, _v in order:
        data = replacements.get(p, blobs[p])
        nd = nodes[p]
        nd["size"] = len(data)
        nd["offset"] = str(off)
        if p in replacements:
            nd["integrity"] = integrity(data)
        data_parts.append(data)
        off += len(data)
    js = json.dumps(h, separators=(",", ":"), ensure_ascii=False).encode("utf-8")
    aligned = ((len(js) + 3) // 4) * 4
    pickle = struct.pack("<IIII", 4, 8 + aligned, aligned + 4, len(js))
    return pickle + js + b" " * (aligned - len(js)) + b"".join(data_parts)


# Self-test: unchanged repack must be byte-identical to tier1 app.asar
unchanged = build({})
print(
    "unchanged repack identical to tier1 app.asar:",
    unchanged == raw,
    "len",
    len(unchanged),
    "vs",
    len(raw),
)
assert unchanged == raw, (
    "repacker does not reproduce tier1 layout byte-for-byte; aborting"
)

out = build({EGD_PATH: egd_new})
OUT.write_bytes(out)
print("wrote", OUT, "size", len(out), "delta vs tier1", len(out) - len(raw))
