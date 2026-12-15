"use strict";
// _proto-scan: shared host-class lookup for patchmod modules (not a
// manifest module; synced verbatim, loaded only via relative require
// from sibling modules). Bundled editor code minifies export keys and
// renumbers webpack module ids between Studio releases, but method
// names on prototypes survive. Modules therefore bind by scanning a
// required module's exports for a prototype (or singleton instance)
// that owns the named method, using the numeric module id only as a
// manifest-configurable hint. The builder's signature registry
// (signatures.json) verifies the hint against each new stock, so a
// renumbered id fails the build instead of silently not loading.

/**
 * Collect candidate values from a webpack module exports object:
 * the object itself, its default export, each own enumerable value,
 * and each nested value's default export (namespace interop shapes).
 * @param {any} exportsObj
 * @returns {any[]}
 */
function candidates(exportsObj) {
  const out = [];
  const seen = new Set();
  const push = (v) => {
    if (v === null || (typeof v !== "object" && typeof v !== "function")) return;
    if (seen.has(v)) return;
    seen.add(v);
    out.push(v);
  };
  push(exportsObj);
  try {
    push(exportsObj.default);
  } catch (_) {}
  let keys = [];
  try {
    keys = Object.keys(exportsObj);
  } catch (_) {
    return out;
  }
  for (const k of keys) {
    let v;
    try {
      v = exportsObj[k];
    } catch (_) {
      continue;
    }
    push(v);
    try {
      push(v && v.default);
    } catch (_) {}
  }
  return out;
}

/**
 * Find an owner object whose method property can be wrapped: a class
 * prototype when a candidate is a constructor function, otherwise a
 * singleton instance exposing the method directly. Returns null when
 * no candidate owns the method (callers must no-op to stock).
 * @param {any} exportsObj
 * @param {string} methodName
 * @returns {{owner: any, ctor: any} | null}
 */
function findMethodOwner(exportsObj, methodName) {
  for (const cand of candidates(exportsObj)) {
    try {
      if (
        typeof cand === "function" &&
        cand.prototype &&
        typeof cand.prototype[methodName] === "function"
      ) {
        return { owner: cand.prototype, ctor: cand };
      }
    } catch (_) {}
  }
  for (const cand of candidates(exportsObj)) {
    try {
      if (typeof cand === "object" && typeof cand[methodName] === "function") {
        return { owner: cand, ctor: null };
      }
    } catch (_) {}
  }
  return null;
}

/**
 * Wrap owner[methodName] exactly once (branded). makeWrapper(orig)
 * returns the replacement function. Returns true when installed.
 * @param {any} owner
 * @param {string} methodName
 * @param {string} brand
 * @param {(orig: any) => any} makeWrapper
 * @returns {boolean}
 */
function wrapOnce(owner, methodName, brand, makeWrapper) {
  const orig = owner[methodName];
  if (typeof orig !== "function") return false;
  if (orig.__patchmodBrand === brand) return false;
  const wrapped = makeWrapper(orig);
  if (typeof wrapped !== "function") return false;
  wrapped.__patchmodBrand = brand;
  wrapped.__patchmodOrig = orig;
  owner[methodName] = wrapped;
  return true;
}

module.exports = { candidates, findMethodOwner, wrapOnce };
