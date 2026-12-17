"use strict";
const fs = require("fs"),
  path = require("path"),
  crypto = require("crypto");
const { instrument } = require("./profile_editor_wasm");
const sourceHash = "b2ef54b75b61bfa57202c9bada33429f35bf3935baa4ee54bd51aea745c089b9";
// OB56 retarget (2026-12-16): subset of OB55 labels re-identified by name in OB56 symbols; remaining OB55 labels were not re-identifiable by name in the OB56 symbol tables (trial worktree, pending full re-derivation).
const targets = {
  152686: "createWidget",
};
if (require.main === module) {
  const studio =
    process.env.CRAFTLAND_STUDIO_DIR ||
    path.join(process.env.LOCALAPPDATA, "Programs/Craftland Studio");
  const input = path.join(studio, "resources/LocalData/GameApp/Build/GameApp.wasm");
  const dst = path.resolve(__dirname, "../../out/asar/GameApp.fc-u11.wasm");
  const out = instrument(fs.readFileSync(input), sourceHash, targets, true, true);
  fs.mkdirSync(path.dirname(dst), { recursive: true });
  fs.writeFileSync(dst, out);
  console.log(dst, crypto.createHash("sha256").update(out).digest("hex"));
}
module.exports = { sourceHash, targets };
