"""Generate specs/loader.spec.json from snippets/*.js (v2 asar-loader prototype).

Attribution / conventions: spec JSON shape ({id,title,risk,files:[{path,
replacements:[{find,replace,count}]}]}) and exact-count anchor semantics are
copied from asar-patches/tools/build_asar.py + lib/asar_io.py conventions.
The original builder/specs are NOT modified by this script. Re-running it
regenerates the spec deterministically from the readable snippet sources --
edit snippets/*.js, re-run this, then re-run tools/verify_anchors.py.

Anchors (design doc docs/history/audits/v2-asar-loader.md sections 4.2/4.3, Appendix B):
  M1  background.js head:              (()=>{var __webpack_modules__={199:(e,t,n)=>{
  R1  js/editorview.fb057455.js head:  (()=>{var e={106:(e,t,a)=>{
Each replacement prepends the loader snippet and keeps the original anchor
verbatim. Gameview/index R1 anchors are intentionally NOT in this prototype
spec (see README.md migration checklist / blockers).
"""

import json
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parent

ANCHORS = [
    {
        "path": "background.js",
        "find": "(()=>{var __webpack_modules__={199:(e,t,n)=>{",
        "snippet": "snippets/main-loader.js",
        "label": "M1 main-process head",
    },
    {
        "path": "js/editorview.fb057455.js",
        "find": "(()=>{var e={106:(e,t,a)=>{",
        "snippet": "snippets/renderer-loader.js",
        "label": "R1 editorview entry head",
    },
]


def main():
    files = []
    for a in ANCHORS:
        snippet_path = ROOT / a["snippet"]
        if not snippet_path.exists():
            sys.exit("ERROR: snippet not found: " + str(snippet_path))
        snippet = snippet_path.read_text(encoding="utf-8").strip()
        if not snippet:
            sys.exit("ERROR: empty snippet: " + str(snippet_path))
        files.append(
            {
                "path": a["path"],
                "replacements": [
                    {
                        "find": a["find"],
                        "replace": snippet + ";" + a["find"],
                        "count": 1,
                    }
                ],
            }
        )
        print(
            a["label"]
            + ": "
            + a["path"]
            + " <- "
            + a["snippet"]
            + " ("
            + str(len(snippet))
            + " chars)"
        )
    spec = {
        "id": "loader",
        "title": "v2 asar-loader bootstrap (M1 background head + R1 editorview head, fail-safe)",
        "risk": "medium",
        "files": files,
    }
    out = ROOT / "specs" / "loader.spec.json"
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(
        json.dumps(spec, indent=2, ensure_ascii=False) + "\n", encoding="utf-8"
    )
    print("wrote " + str(out) + " (" + str(out.stat().st_size) + " bytes)")


if __name__ == "__main__":
    main()
