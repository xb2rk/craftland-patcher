// Ambient declarations for the host APIs the loader snippets and
// modules touch inside the Electron editor process. These exist so
// `tsc --checkJs` (see tsconfig.json at the repo root) can type-check
// the plain-JS loader sources without a build step: the shipped
// files stay plain JavaScript, deployed verbatim into _patchmods.

// The electron package is provided by the host runtime, not npm.
declare module "electron" {
  const electron: any;
  export = electron;
}

declare namespace NodeJS {
  interface Process {
    // Electron extension: directory containing the app.asar.
    resourcesPath: string;
  }
}

interface Console {
  // FE logger extensions installed by the FE log Init (common~EGD
  // logger module): queueing log methods whose entries reach the FE
  // log file (types info/warn/error). Plain console.log queue
  // entries (type "log") are dropped by the FE transport, so code
  // that must land in the file routes through userLog when present.
  // Absent before Init runs; always check defensively.
  userLog(...args: any[]): void;
  userLogWarning(...args: any[]): void;
  userLogError(...args: any[]): void;
}

/**
 * The `api` object the bootstrap snippets hand to every external
 * module (`module.exports = function (api) { ... }`). Renderer and
 * main snippets populate different subsets; unknown fields are
 * tolerated via the index signature, mirroring the fail-safe
 * contract (a missing capability must never throw into module code
 * that checks defensively, and modules check before use).
 */
interface PatchmodApi {
  /** "main" or "renderer". */
  ctx: string;
  /** Snippet loader version (currently 1). */
  loaderVersion: number;
  /** stockPackage recorded from the _patchmods manifest, or null. */
  stockPackage: string | null;
  /** Parsed _patchmods manifest object, or null before load. */
  manifest: any;
  /** Global object of the host context. */
  globalThis?: any;
  /** Webpack require function (renderer only, after capture). */
  wr?: any;
  /** Node fs module when available. */
  fs?: any;
  /** Node path module when available. */
  path?: any;
  /** Electron ipcRenderer (renderer only). */
  ipcRenderer?: any;
  /** Electron module (main context only). */
  electron?: any;
  /** process.resourcesPath of the host, or null. */
  resourcesPath: string | null;
  /** LocalData dir derived from the _patchmods dir, or null. */
  localDataDir: string | null;
  /** Absolute _patchmods directory, or null before resolution. */
  modulesDir: string | null;
  /** Original console functions captured before warn-off patching. */
  origConsole?: {
    warn: (...args: any[]) => void;
    log: (...args: any[]) => void;
    error: (...args: any[]) => void;
  };
  /** Log routing helper: log(moduleId, message). */
  log?: (id: string, msg: string) => void;
  /** True when the module id is already loaded. */
  has?: (id: string) => boolean;
  /** Mark a module id as loaded. */
  mark?: (id: string) => void;
  /** Renderer: require a webpack module by id (throws when unavailable). */
  requireModule?: (id: any) => any;
  /** Renderer: run fn(module) when the webpack module registers. */
  whenModule?: (id: any, fn: (m: any) => void, timeoutMs?: number) => boolean | void;
  /** Main: register a protocol handler wrapper. */
  onProtocolWrap?: (fn: (h: any) => any) => void;
  /** Main: compose registered protocol wrappers around a handler. */
  wrapProtocol?: (h: any) => any;
  [key: string]: any;
}
