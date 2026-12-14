"""Build locally, check the pinned Studio version and optionally install."""

import argparse
import json
import shutil
import subprocess
import sys

from publish_live import ROOT, running, sha256, studio_dir


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--execute", action="store_true")
    args = parser.parse_args()
    version = (ROOT / "VERSION").read_text().strip()
    release = ROOT / "releases" / f"v{version}.json"
    pin = json.loads(release.read_text())
    if args.execute and running("Craftland Studio.exe"):
        raise SystemExit("Close Craftland Studio before installing.")
    out = ROOT / "asar-patches/out-spec2"
    py = [sys.executable, "-X", "utf8"]
    subprocess.run(
        py + ["scripts/build_all.py", "--mode", "serve", "--local-manifest"],
        cwd=ROOT,
        check=True,
    )
    local = json.loads((out / release.name).read_text())
    for key in ("app_asar_candidate", "fccompile_wrapper"):
        if local["artifacts"][key]["sha256"] != pin["artifacts"][key]["sha256"]:
            raise SystemExit(
                f"{key} differs from release. Check Go version, Studio stock and checkout."
            )
    profiles = []
    for app, suffix in (("Editor", "u5"), ("Game", "u11")):
        wasm = studio_dir() / f"resources/LocalData/{app}App/Build/{app}App.wasm"
        if not wasm.is_file():
            continue
        profile = out / f"{app}App.fc-{suffix}.wasm"
        target = wasm.with_name(profile.name)
        subprocess.run(
            ["node", f"asar-patches/tools/profile_{app.lower()}_wasm.js"],
            cwd=ROOT,
            check=True,
        )
        if target.exists() and sha256(target) != sha256(profile):
            raise SystemExit(f"Existing profile differs: {target}")
        profiles.append((profile, target))
    subprocess.run(
        py
        + ["scripts/publish_live.py", "--local-manifest"]
        + (["--execute"] if args.execute else []),
        cwd=ROOT,
        check=True,
    )
    if args.execute:
        for profile, target in profiles:
            if not target.exists():
                shutil.copyfile(profile, target)
            if sha256(profile) != sha256(target):
                raise SystemExit(f"Profile verification failed: {target}")


if __name__ == "__main__":
    main()
