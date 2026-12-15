"use strict";
// Behavioral test for the freeze-guard module with a real fs under a
// counting wrapper. Mirrors test_compile_dedupe.js conventions:
// check(name, cond) lines, exit 1 on any failure.
const fs = require("fs");
const os = require("os");
const path = require("path");

const failures = [];
function check(name, cond) {
  console.log(name + "=" + cond);
  if (!cond) failures.push(name);
}
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

const marked = new Set();
function makeApi(ctx, fsImpl) {
  return {
    ctx: ctx || "renderer",
    has: (id) => marked.has(id),
    mark: (id) => marked.add(id),
    log: () => {},
    fs: fsImpl,
  };
}

const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "freeze-guard-"));
const missing = path.join(tmp, "not-there.yet");
const present = path.join(tmp, "here.txt");
fs.writeFileSync(present, "x");

const mod = require("../../runtime/modules/freeze-guard.js");
const api = makeApi("renderer", fs);
mod(api);
const wrapped = fs.existsSync;
const stats = wrapped.__patchmodFreezeGuard;
check("S0 installed", !!stats);

// S1: hot polling loop on a missing path collapses to ~1 underlying call.
stats.underlying = 0;
stats.cacheHits = 0;
const t0 = Date.now();
let allFalse = true;
for (let i = 0; i < 20000; i++) {
  if (wrapped(missing) !== false) allFalse = false;
}
const elapsed = Date.now() - t0;
check("S1 polling collapsed underlying<=2", allFalse && stats.underlying <= 2);
check("S1 polling fast elapsed<2000ms", elapsed < 2000);
console.log(
  "S1 detail underlying=" +
    stats.underlying +
    " cacheHits=" +
    stats.cacheHits +
    " elapsedMs=" +
    elapsed,
);

// S2: file created inside the TTL window is detected after expiry.
fs.writeFileSync(missing, "now");
check("S2 still false inside TTL", wrapped(missing) === false);
sleep(90).then(() => {
  check("S2 detected after TTL", wrapped(missing) === true);

  // S3: positive results are never cached (deletion seen immediately).
  stats.underlying = 0;
  wrapped(present);
  wrapped(present);
  check("S3 positives pass through underlying=2", stats.underlying === 2);
  fs.unlinkSync(present);
  check("S3 deletion seen immediately", wrapped(present) === false);

  // S4: _patchmods paths are never cached.
  const pm = path.join(tmp, "_patchmods", "missing.json");
  stats.underlying = 0;
  stats.cacheHits = 0;
  wrapped(pm);
  wrapped(pm);
  wrapped(pm);
  check("S4 patchmods passthrough underlying=3", stats.underlying === 3 && stats.cacheHits === 0);

  // S5: non-string paths pass through.
  stats.underlying = 0;
  const bufPath = Buffer.from(missing);
  check("S5 buffer path works", wrapped(bufPath) === true && stats.underlying === 1);

  // S6: reinstall is idempotent (same wrapper, no double wrap).
  mod(api);
  check("S6 single wrap", fs.existsSync === wrapped);

  // S7: non-renderer context does not install.
  const fs2 = { existsSync: fs.existsSync };
  const orig2 = fs2.existsSync;
  mod(makeApi("main", fs2));
  check("S7 main ctx untouched", fs2.existsSync === orig2);

  // Studio's duplicate-name probe must not mask a subsequent write.
  const art = path.join(tmp, "aSsEtS", "Art");
  fs.mkdirSync(art, { recursive: true });
  const sprite = path.join(art, "icon_effect_diamond.png");
  for (const dest of [sprite, sprite + ".meta", path.join(tmp, "outside.meta")]) {
    check("S8 absent " + path.basename(dest), !wrapped(dest));
    fs.copyFileSync(missing, dest);
    check("S8 visible immediately " + path.basename(dest), wrapped(dest));
    fs.unlinkSync(dest);
  }

  console.log(
    failures.length ? "FREEZE-GUARD FAILURES: " + failures.join(",") : "HARNESS-FREEZE-GUARD DONE",
  );
  process.exit(failures.length ? 1 : 0);
});
