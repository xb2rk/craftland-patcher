import tempfile
import unittest
from contextlib import redirect_stdout
from io import StringIO
from pathlib import Path

from j7_frames import gaps, present
from report_game_ui import markers
from report_u11 import match
from stage_ui_probe import boards, instrument


class UIProbeTests(unittest.TestCase):
    def test_board_gap(self):
        source = "      wait CreateBoard(boardIndex)\n    CreateCustomUI(out var boardUI, nil, EResUI.LeaderboardIngameUI)"
        self.assertNotIn("WaitForMillisecond", boards(source, 0))
        self.assertIn("WaitForMillisecond(250)", boards(source, 250))
        with self.assertRaises(ValueError):
            boards(source, -1)
        with self.assertRaises(ValueError):
            boards(source + source, 250)

    def test_signature(self):
        board = (65, 13, 17, 23, 1, 0, 0, 11)
        hint = (2, 0, 2, 0, 0, 0, 0, 0)
        row = {
            "schema": 73,
            "metrics": {
                "bindWidget": [197],
                "emptyData": [39],
                "imageData": [53],
                "labelData": [69],
                "layoutData": [3],
            },
        }
        self.assertTrue(match(row, board, hint))
        row["schema"] = 111
        self.assertFalse(match(row, board, hint))
        row["metrics"]["profileBind"] = [33]
        self.assertTrue(match(row, board, hint))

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
            # The diagnostic-project rejection moved to the Go audit
            # suite (internal/audit TestAuditRejectsDiagnosticProject)
            # when audit_release.py was ported to crafttool.

    def test_preload(self):
        with self.assertRaisesRegex(ValueError, "WarmHeavy"):
            instrument("    wait WarmHeavyUIs()", "Server_HudManager")


if __name__ == "__main__":
    unittest.main()
