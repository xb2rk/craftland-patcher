"""Publish built artifacts to the live Studio install with backup and hash verification (dry-run by default)."""
# Publish built artifacts to the live Studio install (backup + hash verify). Dry-run unless --execute.
# Usage: python scripts/publish_live.py [--what wrapper|asar|both] [--execute]
import hashlib, json, pathlib, shutil, subprocess, sys
ROOT = pathlib.Path(__file__).resolve().parent.parent
STUDIO_RES = pathlib.Path(r"C:\Users\hoangtuan.ngo_ctv\AppData\Local\Programs\Craftland Studio\resources")
RELEASE_DIR = STUDIO_RES / "LocalData" / "Utilities" / "UGCLanguage" / "release"
def sha256(p):
    """Return the SHA-256 hex digest of a file."""
    return hashlib.sha256(pathlib.Path(p).read_bytes()).hexdigest()
def running(image):
    """Report whether a process image is currently running."""
    r = subprocess.run(["tasklist", "/FI", f"IMAGENAME eq {image}", "/NH"], capture_output=True, text=True, errors="replace")
    return image in (r.stdout or "")
def main():
    """Publish wrapper and/or asar according to --what, honouring --execute."""
    what = "both"
    execute = "--execute" in sys.argv
    for a in sys.argv[1:]:
        if a.startswith("--what="):
            what = a.split("=", 1)[1]
    ver = (ROOT / "VERSION").read_text(encoding="utf-8").strip()
    man = json.loads((ROOT / "releases" / f"v{ver}.json").read_text(encoding="utf-8"))
    print(f"publish v{ver} what={what} execute={execute}")
    if what in ("wrapper", "both"):
        target = RELEASE_DIR / "fccompile_external.exe"
        src = ROOT / "archive/v1-wrapper" / "fccompile_wrapper.exe"
        want = man["artifacts"]["fccompile_wrapper"]["sha256"]
        assert sha256(src) == want, "wrapper binary does not match release manifest (rebuild first)"
        if running("fccompile_external.exe"):
            raise SystemExit("fccompile is running now; aborting wrapper publish")
        print(f" wrapper: {sha256(target)[:12]} -> {want[:12]} (park as fccompile_external_v910ref.exe if needed)")
        if execute:
            park = RELEASE_DIR / "fccompile_external_v910ref.exe"
            if not park.exists():
                shutil.copy2(str(target), str(park))
            shutil.copy2(str(src), str(target))
            assert sha256(target) == want
            print(" wrapper installed:", sha256(target))
    if what in ("asar", "both"):
        target = STUDIO_RES / "app.asar"
        src = ROOT / "asar-patches" / "out-spec2" / "app.final4.asar"
        want = man["artifacts"]["app_asar_final4"]["sha256"]
        assert src.exists() and sha256(src) == want, "asar final3 does not match release manifest (rebuild first)"
        if running("Craftland Studio.exe"):
            raise SystemExit("Studio is running; close it completely before publishing app.asar")
        print(f" asar: {sha256(target)[:12]} -> {want[:12]}")
        if execute:
            bak = STUDIO_RES / f"app.asar.pre-{sha256(target)[:8]}"
            if not bak.exists():
                shutil.copy2(str(target), str(bak))
            shutil.copy2(str(src), str(target))
            assert sha256(target) == want
            print(" asar installed:", sha256(target), "previous backed up to", bak.name)
    if not execute:
        print("dry-run only; add --execute to install")
if __name__ == "__main__":
    main()
