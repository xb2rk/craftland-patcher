"""Stdlib unittest suite for the asar patch tooling.

Covers tools/lib/asar_io.py (parse/build/integrity/replacements against an
in-memory fake asar of a few KB: header JSON + 3 files) and
tools/validate_specs.py (spec validation, incl. duplicate ids).

Run:  python tests/test_asar_tooling.py -v
  or: python -m unittest discover -s tests -p "test_*.py" -v
"""

import hashlib
import json
import os
import pathlib
import struct
import subprocess
import sys
import tempfile
import unittest

HERE = pathlib.Path(__file__).resolve().parent
REPO = HERE.parent
TOOLS_DIR = REPO / "tools"
if str(TOOLS_DIR) not in sys.path:
    sys.path.insert(0, str(TOOLS_DIR))

# TOOLS_DIR must be on sys.path before these imports.
import validate_specs  # noqa: E402
from lib.asar_io import (  # noqa: E402
    BLOCK,
    apply_text_replacements,
    build_asar,
    extract_blobs,
    integrity,
    leaf_order,
    parse_asar,
    verify_unchanged,
)


def _align4(n):
    """Round n up to a multiple of 4 (mirrors asar header alignment)."""
    return ((n + 3) // 4) * 4


def make_fake_asar():
    """Hand-build a small asar (header JSON + 3 files) without the lib's help."""
    a = b"alpha ANCHOR omega\n" + b"padding-line\n" * 200
    b = b"function x(){return 'ANCHOR';}\n" * 80
    c = bytes(range(256)) * 12
    header = {
        "files": {
            "a.txt": {"size": len(a), "offset": "0"},
            "js": {"files": {"b.js": {"size": len(b), "offset": str(len(a))}}},
            "c.bin": {"size": len(c), "offset": str(len(a) + len(b))},
        }
    }
    js = json.dumps(header, separators=(",", ":"), ensure_ascii=False).encode("utf-8")
    aligned = _align4(len(js))
    pickle = struct.pack("<IIII", 4, 8 + aligned, aligned + 4, len(js))
    raw = pickle + js + bytes([0]) * (aligned - len(js)) + a + b + c
    blobs = {"a.txt": a, "js/b.js": b, "c.bin": c}
    return raw, blobs, header


class AsarIoTests(unittest.TestCase):
    def setUp(self):
        """Prepare temp dirs and a synthetic asar fixture."""
        self.raw, self.blobs, _hdr = make_fake_asar()
        self.header, self.leaves = parse_asar(self.raw)
        self.order = leaf_order(self.leaves)
        self.parsed_blobs = extract_blobs(self.raw, self.leaves)

    def test_parse_and_extract_blobs(self):
        """Parsing a synthetic asar yields the declared leaves and contents."""
        self.assertEqual(set(self.leaves), {"a.txt", "js/b.js", "c.bin"})
        self.assertEqual(self.order, ["a.txt", "js/b.js", "c.bin"])
        self.assertEqual(self.parsed_blobs, self.blobs)

    def test_build_unchanged_byte_identical(self):
        """Rebuilding without replacements reproduces the input byte-for-byte."""
        rebuilt = build_asar(self.header, self.order, self.parsed_blobs, {})
        self.assertEqual(rebuilt, self.raw)
        self.assertTrue(verify_unchanged(self.raw))
        # build_asar must not mutate the caller's header
        self.assertEqual(self.header["files"]["a.txt"]["offset"], "0")

    def test_apply_replacement_correct_anchor(self):
        """A replacement with the correct anchor applies exactly once."""
        new_a = apply_text_replacements(
            self.blobs["a.txt"],
            [
                {
                    "find": "alpha ANCHOR omega",
                    "replace": "alpha PATCHED omega",
                    "count": 1,
                }
            ],
        )
        self.assertIn(b"alpha PATCHED omega", new_a)
        self.assertNotIn(b"alpha ANCHOR omega", new_a)
        out = build_asar(self.header, self.order, self.parsed_blobs, {"a.txt": new_a})
        _h2, leaves2 = parse_asar(out)
        blobs2 = extract_blobs(out, leaves2)
        self.assertEqual(blobs2["a.txt"], new_a)
        self.assertEqual(blobs2["js/b.js"], self.blobs["js/b.js"])
        self.assertEqual(blobs2["c.bin"], self.blobs["c.bin"])

    def test_count_mismatch_rejected(self):
        """A replacement whose anchor count differs is rejected."""
        cases = [
            # ANCHOR occurs 80x in b.js, spec says 1
            (
                self.blobs["js/b.js"],
                [{"find": "ANCHOR", "replace": "X", "count": 1}],
                "expected 1 occurrence(s), got 80",
            ),
            # find absent although count says 1
            (
                self.blobs["a.txt"],
                [{"find": "no-such-anchor", "replace": "X", "count": 1}],
                "expected 1 occurrence(s), got 0",
            ),
            # empty find
            (
                self.blobs["a.txt"],
                [{"find": "", "replace": "X", "count": 1}],
                "empty 'find'",
            ),
        ]
        for data, repls, needle in cases:
            with self.subTest(needle=needle):
                with self.assertRaises(ValueError) as ctx:
                    apply_text_replacements(data, repls)
                self.assertIn(needle, str(ctx.exception))

    def test_integrity_written_for_replaced_file_only(self):
        """Integrity blocks are written for replaced files only."""
        new_a = apply_text_replacements(
            self.blobs["a.txt"],
            [
                {
                    "find": "alpha ANCHOR omega",
                    "replace": "alpha PATCHED omega",
                    "count": 1,
                }
            ],
        )
        out = build_asar(self.header, self.order, self.parsed_blobs, {"a.txt": new_a})
        _h2, leaves2 = parse_asar(out)
        integ = leaves2["a.txt"].get("integrity")
        self.assertIsNotNone(integ)
        self.assertEqual(integ["algorithm"], "SHA256")
        self.assertEqual(integ["hash"], hashlib.sha256(new_a).hexdigest())
        self.assertEqual(integ["blockSize"], BLOCK)
        self.assertEqual(integ["blocks"], [hashlib.sha256(new_a).hexdigest()])
        self.assertEqual(integ, integrity(new_a))
        self.assertNotIn("integrity", leaves2["js/b.js"])
        self.assertNotIn("integrity", leaves2["c.bin"])

    def test_integrity_blocks_split(self):
        """Integrity hashes cover 4MiB blocks (plus the empty-file case)."""
        data = b"x" * (BLOCK + 10)
        integ = integrity(data)
        self.assertEqual(len(integ["blocks"]), 2)
        self.assertEqual(integ["blocks"][0], hashlib.sha256(data[:BLOCK]).hexdigest())
        self.assertEqual(integ["blocks"][1], hashlib.sha256(data[BLOCK:]).hexdigest())


def _valid_spec(sid="demo-spec"):
    """Return a minimal valid spec dict for tests."""
    return {
        "id": sid,
        "title": "Demo spec",
        "risk": "low",
        "files": [
            {
                "path": "a.txt",
                "replacements": [{"find": "foo", "replace": "bar", "count": 1}],
            }
        ],
    }


def _write_spec(dirpath, name, obj):
    """Write a spec dict as JSON under the specs directory."""
    (pathlib.Path(dirpath) / name).write_text(json.dumps(obj), encoding="utf-8")


class ValidateSpecsTests(unittest.TestCase):
    def test_valid_spec_passes(self):
        """A minimal valid spec passes validation."""
        with tempfile.TemporaryDirectory() as tmp:
            _write_spec(tmp, "demo.spec.json", _valid_spec())
            self.assertEqual(validate_specs.validate_specs_dir(tmp), [])

    def test_duplicate_id_rejected(self):
        """Duplicate spec ids are rejected by the validator."""
        with tempfile.TemporaryDirectory() as tmp:
            _write_spec(tmp, "one.spec.json", _valid_spec("dup-id"))
            _write_spec(tmp, "two.spec.json", _valid_spec("dup-id"))
            errors = validate_specs.validate_specs_dir(tmp)
            self.assertTrue(
                any("duplicate" in e and "dup-id" in e for e in errors),
                f"expected a duplicate-id error, got: {errors}",
            )

    def test_same_find_in_different_files_allowed(self):
        """Identical find strings in different files remain valid."""
        spec = _valid_spec()
        spec["files"] = [
            {
                "path": "a.txt",
                "replacements": [{"find": "foo", "replace": "bar", "count": 1}],
            },
            {
                "path": "b.txt",
                "replacements": [{"find": "foo", "replace": "bar", "count": 1}],
            },
        ]
        with tempfile.TemporaryDirectory() as tmp:
            _write_spec(tmp, "demo.spec.json", spec)
            self.assertEqual(validate_specs.validate_specs_dir(tmp), [])

    def test_empty_find_duplicate_find_and_bad_count_rejected(self):
        """Empty find, duplicate find in one file, and count<1 are rejected."""
        bad_specs = {
            "empty find": {
                "id": "s1",
                "title": "t",
                "risk": "low",
                "files": [
                    {
                        "path": "a.txt",
                        "replacements": [{"find": "", "replace": "x", "count": 1}],
                    }
                ],
            },
            "duplicate find": {
                "id": "s2",
                "title": "t",
                "risk": "low",
                "files": [
                    {
                        "path": "a.txt",
                        "replacements": [
                            {"find": "foo", "replace": "x", "count": 1},
                            {"find": "foo", "replace": "y", "count": 1},
                        ],
                    }
                ],
            },
            "count zero": {
                "id": "s3",
                "title": "t",
                "risk": "low",
                "files": [
                    {
                        "path": "a.txt",
                        "replacements": [{"find": "foo", "replace": "x", "count": 0}],
                    }
                ],
            },
            "missing title": {
                "id": "s4",
                "risk": "low",
                "files": [
                    {
                        "path": "a.txt",
                        "replacements": [{"find": "foo", "replace": "x", "count": 1}],
                    }
                ],
            },
        }
        for name, spec in bad_specs.items():
            with self.subTest(case=name), tempfile.TemporaryDirectory() as tmp:
                _write_spec(tmp, "bad.spec.json", spec)
                self.assertNotEqual(validate_specs.validate_specs_dir(tmp), [], name)

    def test_cli_exit_codes(self):
        """CLI exits nonzero on invalid spec and zero on valid input."""
        env = dict(os.environ)
        env["PYTHONDONTWRITEBYTECODE"] = "1"
        script = str(TOOLS_DIR / "validate_specs.py")
        with tempfile.TemporaryDirectory() as tmp:
            _write_spec(tmp, "ok.spec.json", _valid_spec("ok-id"))
            good = subprocess.run(
                [sys.executable, script, "--specs-dir", tmp],
                capture_output=True,
                text=True,
                encoding="utf-8",
                env=env,
            )
            self.assertEqual(good.returncode, 0, good.stdout + good.stderr)
            self.assertIn("OK", good.stdout)
            _write_spec(tmp, "dup.spec.json", _valid_spec("ok-id"))
            bad = subprocess.run(
                [sys.executable, script, "--specs-dir", tmp],
                capture_output=True,
                text=True,
                encoding="utf-8",
                env=env,
            )
            self.assertEqual(bad.returncode, 1, bad.stdout + bad.stderr)
            self.assertIn("duplicate", bad.stdout)


if __name__ == "__main__":
    unittest.main(verbosity=2)
