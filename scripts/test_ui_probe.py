import tempfile
import unittest
from contextlib import redirect_stdout
from io import StringIO
from pathlib import Path

from j7_frames import gaps, present
from report_game_ui import markers
from stage_ui_probe import instrument
from audit_release import audit


class UIProbeTests(unittest.TestCase):
    def test_android_latency(self):
        _, rows = present(
            "16666666\n1 40000000 2\n1 20000000 2\n1 40000000 2\n0 0 0\n1 9223372036854775807 2"
        )
        self.assertEqual(list(gaps(20000000, rows)), [(40000000, 20.0)])
        with self.assertRaises(ValueError):
            present("permission denied")

    def test_clock_domains(self):
        with tempfile.TemporaryDirectory() as d:
            log = Path(d) / "FE.log"
            log.write_text(
                "[U73] client create Wallet 1700000000000 1700000000019\n[U73] server show Inventory 12 99\n[U73] server clones Inventory 2 3,8;10,19;"
            )
            report = StringIO()
            with redirect_stdout(report):
                events = markers(log, None)
            self.assertEqual(events, [(1700000000000, 1700000000019, "Wallet")])
            self.assertIn("14 ms", report.getvalue())
            (Path(d) / "UI-PROBE-DO-NOT-PUBLISH.txt").touch()
            with self.assertRaisesRegex(ValueError, "Diagnostic"):
                audit(Path(d))

    def test_preload(self):
        with self.assertRaisesRegex(ValueError, "WarmHeavy"):
            instrument("    wait WarmHeavyUIs()", "Server_HudManager")


if __name__ == "__main__":
    unittest.main()
