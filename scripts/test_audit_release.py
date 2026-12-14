import base64
import gzip
import hashlib
import json
import tempfile
import unittest
from pathlib import Path
from zipfile import ZipFile

from audit_release import audit_zip, level


class ReleaseTests(unittest.TestCase):
    def setUp(self):
        root = tempfile.TemporaryDirectory()
        self.addCleanup(root.cleanup)
        self.path = Path(root.name) / "fixture"

    def test_package(self):
        name = "packages/example/Client"
        data = b"sample"
        record = {
            "path": name,
            "sha1": base64.b64encode(hashlib.sha1(data).digest()).decode(),
            "size": len(data),
        }
        for actual in [data, b"broken", b"GameApp.fc-u7.wasm"]:
            with ZipFile(self.path, "w") as z:
                z.writestr("manifest.json", json.dumps({"filelist": [record]}))
                z.writestr(name, actual)
            if actual == data:
                audit_zip(self.path, {"example"})
                with self.assertRaisesRegex(ValueError, "missing package"):
                    audit_zip(self.path, {"missing"})
            else:
                with self.assertRaisesRegex(ValueError, "mismatch|unexpected profiler"):
                    audit_zip(self.path, {"example"})

    def test_envelope(self):
        for value in [b"level", b"fc_ms_createHud"]:
            payload = gzip.compress(value)
            raw = bytes([8, 16, 18, len(payload)]) + payload
            self.path.write_bytes(raw)
            if value == b"level":
                self.assertTrue(level(self.path).endswith(value))
            else:
                with self.assertRaisesRegex(ValueError, "unexpected profiler"):
                    level(self.path)
            self.path.write_bytes(raw[:-1])
            with self.assertRaisesRegex(ValueError, "truncated"):
                level(self.path)


if __name__ == "__main__":
    unittest.main()
