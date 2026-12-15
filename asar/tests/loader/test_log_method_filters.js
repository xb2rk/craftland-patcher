"use strict";
const failures = [];
function check(name, cond) {
  console.log(name + "=" + cond);
  if (!cond) failures.push(name);
}
function finish() {
  if (failures.length) {
    console.log("FAILURES: " + failures.join(","));
    process.exit(1);
  }
  console.log("DONE");
}

// Behavioral test for log-method-filters module (loader replacement
// for the HandleLogMsg replacements of the log-noise static spec).
const mod = require("../../runtime/modules/log-method-filters.js");
let calls = [];
class Bridge {
  HandleLogMsg(e) {
    calls.push(e);
    return "ok";
  }
}
function makeApi(ctx, exportsObj, marked) {
  return {
    ctx: ctx,
    manifest: { modules: [] },
    has: (id) => marked.has(id),
    mark: (id) => marked.add(id),
    log: () => {},
    whenModule: (id, fn) => {
      fn(exportsObj);
      return true;
    },
  };
}
const marked = new Set();
mod(makeApi("renderer", { sy: Bridge }, marked));
const inst = new Bridge();
const origRef = Bridge.prototype.HandleLogMsg;
check("L0 marked after install", marked.has("log-method-filters"));
calls = [];
check(
  "L1 missing locKey dropped",
  inst.HandleLogMsg({ locKey: "missing script x" }) === undefined && calls.length === 0,
);
check(
  "L2 Missing case-insensitive dropped",
  inst.HandleLogMsg({ locKey: "Script Missing" }) === undefined && calls.length === 0,
);
check(
  "L3 referenced script dropped",
  inst.HandleLogMsg({ locKey: "referenced script gone" }) === undefined && calls.length === 0,
);
check(
  "L4 locParams is missing dropped",
  inst.HandleLogMsg({ locKey: "loc", locParams: "asset is missing" }) === undefined &&
    calls.length === 0,
);
check(
  "L5 normal message passes",
  inst.HandleLogMsg({ locKey: "hello", locParams: "p" }) === "ok" && calls.length === 1,
);
check("L6 undefined locKey passes", inst.HandleLogMsg({}) === "ok" && calls.length === 2);
calls = [];
mod(makeApi("renderer", { sy: Bridge }, new Set()));
check("L7 second install branded no-op", Bridge.prototype.HandleLogMsg === origRef);
class Bridge2 {
  HandleLogMsg(e) {
    return "ok2";
  }
}
mod(makeApi("main", { sy: Bridge2 }, new Set()));
check("L8 non-renderer ctx no-op", new Bridge2().HandleLogMsg({ locKey: "missing" }) === "ok2");
finish();
