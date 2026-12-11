"""Build release artifacts (wrapper + asar candidate) and write releases/<version>.json."""
# Build all release artifacts from repo sources and write the release manifest.
# Usage: python scripts/build_all.py [--skip-asar] [--skip-wrapper]
import hashlib, json, pathlib, subprocess, sys
from datetime import datetime, timezone

ROOT = pathlib.Path(__file__).resolve().parent.parent
STUDIO_RES = pathlib.Path(r"C:\Users\hoangtuan.ngo_ctv\AppData\Local\Programs\Craftland Studio\resources")
RELEASE_DIR = STUDIO_RES / "LocalData" / "Utilities" / "UGCLanguage" / "release"

def sha256(p):
    """Return the SHA-256 hex digest of a file."""
    return hashlib.sha256(pathlib.Path(p).read_bytes()).hexdigest()

def run(args, cwd):
    """Run a command in cwd, exiting the script on failure."""
    print("$", " ".join(str(a) for a in args), flush=True)
    r = subprocess.run([str(a) for a in args], cwd=str(cwd))
    if r.returncode != 0:
        raise SystemExit(f"command failed ({r.returncode}): {args}")
    return r

def find_stock_asar():
    """Locate the stock app.asar (backup preferred) by its pinned SHA-256 prefix."""
    for cand in (STUDIO_RES / "app.asar.stock-d3105967", STUDIO_RES / "app.asar"):
        if cand.exists() and sha256(cand).startswith("d3105967bad905d2"):
            return cand
    raise SystemExit("stock app.asar (sha d3105967...) not found; see docs/UPDATE-STUDIO.md")

def main():
    """Build the enabled artifacts and update the release manifest."""
    version = (ROOT / "VERSION").read_text(encoding="utf-8").strip()
    manifest = {"version": version, "built_at": datetime.now(timezone.utc).isoformat(),
                "artifacts": {}, "stock": {}, "rollback": {}}
    if "--skip-wrapper" not in sys.argv:
        wdir = ROOT / "archive/v1-wrapper"
        run(["go", "build", "-trimpath", "-ldflags", f"-s -w -X main.wrapperVersion={version}",
             "-o", "fccompile_wrapper.exe", "."], wdir)
        exe = wdir / "fccompile_wrapper.exe"
        manifest["artifacts"]["fccompile_wrapper"] = {"file": "archive/v1-wrapper/fccompile_wrapper.exe", "sha256": sha256(exe)}
        print("wrapper:", manifest["artifacts"]["fccompile_wrapper"]["sha256"])
    if "--skip-asar" not in sys.argv:
        stock = find_stock_asar()
        manifest["stock"]["app_asar"] = {"file": stock.name, "sha256": sha256(stock)}
        adir = ROOT / "asar-patches"
        out = adir / "out-spec2" / "app.candidate.asar"
        run([sys.executable, "tools/build_asar.py", "--base", stock,
             "--exclude", "cache-server-v2", "--out", out], adir)
        manifest["artifacts"]["app_asar_" + out.stem.replace("app.", "")] = {"file": "asar-patches/out-spec2/" + out.name, "sha256": sha256(out)}
        print("asar candidate:", sha256(out))
    real = RELEASE_DIR / "fccompile_external.real.exe"
    if real.exists():
        manifest["stock"]["fccompile_real"] = {"file": real.name, "sha256": sha256(real)}
    manifest["rollback"] = {"wrapper_park": "fccompile_external_v" + version.replace(".", "") + ".exe",
                            "asar_stock_backup": "app.asar.stock-d3105967"}
    rel_dir = ROOT / "releases"
    rel_dir.mkdir(parents=True, exist_ok=True)
    rel_path = rel_dir / f"v{version}.json"
    rel_path.write_text(json.dumps(manifest, indent=2) + chr(10), encoding="utf-8")
    print("wrote", rel_path)

if __name__ == "__main__":
    main()
