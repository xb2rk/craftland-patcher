"use strict";
// Behavioral test for startup-cache main module (loader replacement
// for the startup-cache static spec). Uses the global Response from
// Node >= 18 fetch API, mirroring Electron main.
const pathMod = require("path");
const mod = require("../../runtime/modules/startup-cache.js");
const failures = [];
function check(name, cond) {
  console.log(name + "=" + cond);
  if (!cond) failures.push(name);
}
let mtime = 999;
let statMode = "asar";
const fakeFs = {
  statSync: (p) => {
    if (statMode === "throw") throw new Error("statfail");
    if (statMode === "asar" && p.includes("app.asar")) return { size: 100, mtimeMs: mtime };
    if (statMode === "local" && p.includes("LocalData")) return { size: 100, mtimeMs: mtime };
    throw new Error("ENOENT " + p);
  },
};
let registered = null;
const marked = new Set();
const api = {
  ctx: "main",
  fs: fakeFs,
  path: pathMod,
  resourcesPath: "/res",
  localDataDir: "/res/LocalData",
  has: (id) => marked.has(id),
  mark: (id) => marked.add(id),
  log: () => {},
  onProtocolWrap: (fn) => {
    registered = fn;
  },
};
mod(api);
check(
  "S0 wrapper registered and marked",
  typeof registered === "function" && marked.has("startup-cache"),
);
let calls = 0;
const handler = async () => {
  calls++;
  return new Response("BODY" + calls, {
    status: 200,
    headers: { "Content-Type": "text/javascript" },
  });
};
const wrapped = registered(handler);
async function main() {
  const r1 = await wrapped({ url: "app://./js/x.js", method: "GET" });
  check("S1 miss calls handler", calls === 1 && (await r1.text()) === "BODY1");
  const r2 = await wrapped({ url: "app://./js/x.js", method: "GET" });
  check("S2 hit skips handler and body intact", calls === 1 && (await r2.text()) === "BODY1");
  mtime = 1000;
  const r3 = await wrapped({ url: "app://./js/x.js", method: "GET" });
  check("S3 stat change re-reads", calls === 2 && (await r3.text()) === "BODY2");
  statMode = "throw";
  const r4 = await wrapped({ url: "app://./js/x.js", method: "GET" });
  check("S4 stat throw delegates uncached", calls === 3 && (await r4.text()) === "BODY3");
  statMode = "asar";
  const r5 = await wrapped({ url: "app://./js/x.js", method: "POST" });
  check("S5 non-GET delegates", calls === 4 && (await r5.text()) === "BODY4");
  let calls500 = 0;
  const wrapped500 = registered(async () => {
    calls500++;
    return new Response("ERR", { status: 500 });
  });
  await wrapped500({ url: "app://./js/y.js", method: "GET" });
  await wrapped500({ url: "app://./js/y.js", method: "GET" });
  check("S6 non-200 not cached", calls500 === 2);
  statMode = "local";
  mtime = 555;
  let localCalls = 0;
  const wrappedLocal = registered(async () => {
    localCalls++;
    return new Response("LOCAL" + localCalls, { status: 200 });
  });
  const a = await wrappedLocal({ url: "app://./StreamingAssets/webgl/x.js", method: "GET" });
  const b = await wrappedLocal({ url: "app://./StreamingAssets/webgl/x.js", method: "GET" });
  check(
    "S7 LocalData candidate caches",
    localCalls === 1 && (await a.text()) === "LOCAL1" && (await b.text()) === "LOCAL1",
  );
  const marked2 = new Set();
  const apiWrongCtx = Object.assign({}, api, {
    ctx: "renderer",
    has: (id) => marked2.has(id),
    mark: (id) => marked2.add(id),
    onProtocolWrap: () => {
      throw new Error("must not register");
    },
  });
  let threw = false;
  try {
    mod(apiWrongCtx);
  } catch (_) {
    threw = true;
  }
  check("S8 non-main ctx no-op", !threw && !marked2.has("startup-cache"));
  if (failures.length) {
    console.log("FAILURES: " + failures.join(","));
    process.exit(1);
  }
  console.log("DONE");
}
main();
