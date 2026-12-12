"""Shared app.asar parse/build helpers for the patch toolchain.

Byte-level behaviour is copied from the proven repack logic of the legacy
builders (archive/legacy-builders/build_combined_asar.py):
header pickle <IIII (4, 8+aligned, aligned+4, len)>, header JSON dumped
with separators=(",", ":") / ensure_ascii=False, 0x00 padding up to
4-byte alignment, leaf offsets/sizes rewritten in place, and SHA256
integrity (4 MiB blocks) written only for replaced leaves.  Repacking a
stock asar with no replacements reproduces it byte-for-byte.

Public API:
  parse_asar(data) -> (header, leaves)
  build_asar(header, order, blobs, replacements) -> bytes
  integrity(data) -> {"algorithm": "SHA256", "hash": ..., "blockSize": ...,
                      "blocks": [...]}
Plus small helpers used by tools/build_asar.py and the tests:
  data_base(data), leaf_order(leaves), extract_blobs(data, leaves),
  apply_text_replacements(data, replacements), verify_unchanged(data, ...).
"""

import copy
import hashlib
import json
import struct

__all__ = [
    "BLOCK",
    "integrity",
    "parse_asar",
    "build_asar",
    "data_base",
    "leaf_order",
    "extract_blobs",
    "apply_text_replacements",
    "verify_unchanged",
]

BLOCK = 4194304


def integrity(data):
    """Build the ASAR integrity block (SHA-256 over 4MiB blocks) for a payload."""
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


def _align4(n):
    """Round n up to a multiple of 4 (asar header alignment)."""
    return ((n + 3) // 4) * 4


def data_base(data):
    """Offset at which file data starts: 16-byte preamble + padded header JSON."""
    if len(data) < 16:
        raise ValueError(f"asar too small: {len(data)} byte(s), need at least 16")
    _fa, _fb, _fc, flen = struct.unpack_from("<IIII", data, 0)
    return 16 + _align4(flen)


def _walk_leaves(node, prefix, out):
    """Flatten the header tree into (path, node) leaves in declaration order."""
    for k, v in node.get("files", {}).items():
        p = f"{prefix}/{k}" if prefix else k
        if "files" in v:
            _walk_leaves(v, p, out)
        else:
            out[p] = v


def parse_asar(data):
    """Parse asar bytes -> (header, leaves).

    header is the decoded header JSON object; leaves maps each file
    path (slash-joined) to its header leaf node (size/offset/...), in
    header order.  Raises ValueError on a malformed header or a
    non-contiguous leaf layout (unpacked leaves without offset/size are
    rejected, matching the proven builder).
    """
    if len(data) < 16:
        raise ValueError(f"asar too small: {len(data)} byte(s), need at least 16")
    _fa, _fb, _fc, flen = struct.unpack_from("<IIII", data, 0)
    if 16 + flen > len(data):
        raise ValueError(
            f"truncated asar header: header JSON ends at {16 + flen}, file is {len(data)} bytes"
        )
    header = json.loads(data[16 : 16 + flen].decode("utf-8"))
    if not isinstance(header, dict):
        raise ValueError("asar header must be a JSON object")
    leaves = {}
    _walk_leaves(header, "", leaves)
    if not all("offset" in v and "size" in v for v in leaves.values()):
        raise ValueError("unexpected leaf w/o offset/size")
    order = sorted(leaves.items(), key=lambda pv: int(pv[1]["offset"]))
    for i in range(len(order) - 1):
        if int(order[i][1]["offset"]) + int(order[i][1]["size"]) != int(
            order[i + 1][1]["offset"]
        ):
            raise ValueError("non-contiguous layout at " + order[i][0])
    return header, leaves


def leaf_order(leaves):
    """Leaf paths sorted by stock offset (the layout order used by build_asar)."""
    return [p for p, _v in sorted(leaves.items(), key=lambda pv: int(pv[1]["offset"]))]


def extract_blobs(data, leaves):
    """Slice each leaf's bytes out of asar data -> {path: bytes}."""
    base0 = data_base(data)
    blobs = {}
    for p, v in leaves.items():
        s = base0 + int(v["offset"])
        blobs[p] = data[s : s + int(v["size"])]
    return blobs


def build_asar(header, order, blobs, replacements):
    """Serialize header + file blobs into asar bytes.

    order is the leaf layout order: an iterable of paths ((path, node)
    pairs are also accepted).  blobs maps path -> stock bytes;
    replacements maps path -> patched bytes (SHA256 integrity is written
    only for these leaves).  header itself is not mutated.
    """
    paths = [p if isinstance(p, str) else p[0] for p in order]
    h = copy.deepcopy(header)
    nodes = {}
    _walk_leaves(h, "", nodes)
    off = 0
    parts = []
    for p in paths:
        data = replacements.get(p, blobs[p])
        nd = nodes[p]
        nd["size"] = len(data)
        nd["offset"] = str(off)
        if p in replacements:
            nd["integrity"] = integrity(data)
        parts.append(data)
        off += len(data)
    js = json.dumps(h, separators=(",", ":"), ensure_ascii=False).encode("utf-8")
    aligned = _align4(len(js))
    pickle = struct.pack("<IIII", 4, 8 + aligned, aligned + 4, len(js))
    return pickle + js + bytes([0]) * (aligned - len(js)) + b"".join(parts)


def apply_text_replacements(data, replacements):
    """Apply find/replace/count replacements to UTF-8 data -> new bytes.

    Each find must occur exactly count times (default 1) in the
    current text; replacements apply sequentially (cumulative).  Raises
    ValueError on an empty find or a count mismatch.
    """
    txt = data.decode("utf-8")
    for r in replacements:
        find = r["find"]
        replace = r["replace"]
        expected = int(r.get("count", 1))
        if not find:
            raise ValueError("empty 'find'")
        c = txt.count(find)
        if c != expected:
            raise ValueError(
                f"expected {expected} occurrence(s), got {c} for: {find[:90]!r}"
            )
        txt = txt.replace(find, replace, expected)
    return txt.encode("utf-8")


def verify_unchanged(data, header=None, order=None, blobs=None):
    """Self-test: repacking data with no replacements reproduces it exactly."""
    if header is None:
        header, leaves = parse_asar(data)
        if order is None:
            order = leaf_order(leaves)
        if blobs is None:
            blobs = extract_blobs(data, leaves)
    return build_asar(header, order, blobs, {}) == data
