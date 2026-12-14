import hashlib
import os
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))
import build_all


class TestStockAsar(unittest.TestCase):
    def test_publish_backup_and_patched_live(self):
        with (
            tempfile.TemporaryDirectory() as tmp,
            patch.dict(os.environ, CRAFTLAND_STUDIO_DIR=tmp, CRAFTLAND_STOCK_ASAR=""),
        ):
            res = Path(tmp) / "resources"
            res.mkdir()
            self.assertIsNone(build_all.find_stock_asar(allow_missing=True))
            live = res / "app.asar"
            live.write_bytes(b"patched")
            with self.assertRaisesRegex(SystemExit, "original app.asar"):
                build_all.find_stock_asar(allow_missing=True)
            pin = hashlib.sha256(b"original").hexdigest()[:16]
            backup = res / f"app.asar.pre-{pin[:8]}"
            backup.write_bytes(b"original")
            os.environ["CRAFTLAND_STOCK_ASAR"] = str(live)
            with patch.object(build_all, "STOCK_SHA_PREFIX", pin):
                self.assertEqual(build_all.find_stock_asar(), backup.resolve())
                self.assertEqual(
                    build_all.find_stock_asar(allow_missing=True), backup.resolve()
                )
