"use strict";

const assert = require("node:assert/strict");
const { execFile, fork } = require("node:child_process");
const crypto = require("node:crypto");
const fs = require("node:fs");
const path = require("node:path");
const { monitorEventLoopDelay, performance } = require("node:perf_hooks");
const { promisify } = require("node:util");
const { gzipSync } = require("node:zlib");

const exec = promisify(execFile);
const platformNames = ["Android", "IOS", "WebGL"];
const platformDir = (platform) => (platform === "IOS" ? "Ios" : platform);
const yieldLoop = () => new Promise(setImmediate);

function rendererMethods(extracted) {
  const dir = path.join(extracted, "js");
  const name = fs.readdirSync(dir).find((file) => /^common~\.[^.]+\.js$/.test(file));
  assert(name, "Pass the extracted directory of a verified trial ASAR");
  const bundle = fs.readFileSync(path.join(dir, name), "utf8");
  function section(from, to) {
    const start = bundle.indexOf(from);
    assert.notEqual(start, -1, from);
    const end = bundle.indexOf(to, start);
    assert(end > start, to);
    return bundle.slice(start, end);
  }
  const code = section("async pacTexture(e,t,fc,probe)", "async pacAudio(") +
    section("loadPacItemInternal(e,t,i,a,fcBytes)", "Prepare(e,t,i,a)");
  assert(code.includes("FCC_TEXTURE_READ_PROFILE"), "Texture profiler is absent");
  return code;
}

function textureFiles(root, limit) {
  const cache = path.join(root, "Cache");
  const groups = [];
  for (const entry of fs.readdirSync(cache, { withFileTypes: true })) {
    if (!entry.isDirectory()) continue;
    const files = platformNames.map((p) =>
      path.join(cache, entry.name, platformDir(p), entry.name + ".pvr"));
    const sizes = files.map((f) => fs.statSync(f, { throwIfNoEntry: false })?.size || 0);
    if (sizes.every(Boolean)) {
      groups.push({ id: entry.name, files, bytes: sizes.reduce((sum, n) => sum + n, 0) });
    }
  }
  groups.sort((a, b) => a.bytes - b.bytes || a.id.localeCompare(b.id));
  const count = Math.min(groups.length, limit);
  assert(count > 0, "No complete PVR groups in " + cache);
  return Array.from({ length: count }, (_, index) => groups[Math.floor(index * groups.length / count)]);
}

function textureHost(code, root, files, fromMemory) {
  const deps = {
    Ke: { CurrentProjectFolder: root, GetFullPath: (source) => source },
    He: { JoinPath: path.join, ExistsSync: fs.existsSync, ReadFileSync: fs.readFileSync },
    T: { ot: async () => true },
    r: { i: { EUGCResourceType: { Texture2D: 3 }, UGCResourcePackageItem: class {} } },
    process: { env: { FCC_TEXTURE_READ_PROFILE: "1" } },
    require: () => ({
      promises: fromMemory ? {
        async open(file) {
          await yieldLoop();
          const payload = files.get(path.normalize(file));
          assert(payload, file);
          return {
            async readFile() { await yieldLoop(); return payload; },
            async close() { await yieldLoop(); },
          };
        },
      } : fs.promises,
    }),
  };
  const Host = new Function(...Object.keys(deps), "return class {" + code + "}")(...Object.values(deps));
  const host = new Host();
  Object.assign(host, { __fcPreviewResource: true, addCustomRsource() {}, readableTexture: new Set() });
  return host;
}

function atlasFiles(root, limit) {
  const dir = path.join(root, "Cache", "Atlas");
  const rows = fs.readdirSync(dir, { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .map((entry) => {
      const file = path.join(dir, entry.name, "merged_image.png");
      return { file, bytes: fs.statSync(file, { throwIfNoEntry: false })?.size || 0 };
    }).filter(({ bytes }) => bytes > 0)
    .sort((a, b) => b.bytes - a.bytes || a.file.localeCompare(b.file));
  assert(rows.length, "No merged atlas PNGs");
  return rows.slice(0, limit);
}

async function textureTrial(fixture, mode) {
  const stats = { platforms: 0, pvrMs: 0, readMs: 0, failures: 0 };
  const host = textureHost(fixture.code, fixture.root, fixture.buffers, mode === "ram");
  const blobs = [];
  let yieldAt = performance.now() + 16;
  for (const group of fixture.groups) {
    const tex = { fileId: group.id, nsResourceId: group.id, path: group.id + ".png" };
    blobs.push(...await Promise.all(platformNames.map((p) => host.pacTexture(tex, p, stats))));
    if (performance.now() >= yieldAt) {
      await yieldLoop();
      yieldAt = performance.now() + 16;
    }
  }
  assert.equal(stats.asyncReads, fixture.groups.length * platformNames.length);
  assert.equal(stats.readProfile.errors, 0);
  return { stats, blobs: blobs.map(({ Data }) => Data) };
}

const atlasFlags = {
  Android: ["-flip", "y", "-f", "ETC2_RGBA,UBN", "-q", "etcfast"],
  IOS: ["-flip", "y", "-f", "ASTC_6x6,UBN,sRGB"],
  WebGL: ["-flip", "y", "-f", "BC3,UBN,sRGB"],
};

async function atlasTrial(fixture, parallelism) {
  const target = fs.mkdtempSync(path.join(fixture.scratch, "atlas-"));
  const stats = { hash: 0, pvr: 0, pvrProcessSum: 0, packProxy: 0, saveProxy: 0 };
  const jobs = [];
  for (const [index, { file }] of fixture.atlas.entries()) {
    const start = performance.now();
    crypto.createHash("sha256").update(fs.readFileSync(file)).digest();
    stats.hash += performance.now() - start;
    for (const p of platformNames) {
      jobs.push({ p, file, out: path.join(target, index + "-" + p + ".pvr") });
    }
  }
  const start = performance.now();
  let next = 0;
  async function convert() {
    while (next < jobs.length) {
      const job = jobs[next++];
      const tool = path.join(fixture.pvr, job.p === "Android" ? "PVRTexToolCLI_etc2.exe" : "PVRTexToolCLI.exe");
      const begin = performance.now();
      const result = await exec(tool, ["-i", job.file, "-o", job.out, ...atlasFlags[job.p]], {
        windowsHide: true, cwd: fixture.pvr,
      });
      assert(!/Error:/i.test(result.stdout + result.stderr) && fs.existsSync(job.out), "PVR conversion failed");
      stats.pvrProcessSum += performance.now() - begin;
    }
  }
  await Promise.all(Array.from({ length: parallelism }, convert));
  stats.pvr = performance.now() - start;
  const blobs = [];
  for (const job of jobs) {
    let t = performance.now();
    const bytes = fs.readFileSync(job.out);
    const zipped = gzipSync(bytes);
    const payload = zipped.length + 8 < bytes.length ? zipped : bytes;
    stats.packProxy += performance.now() - t;
    t = performance.now();
    fs.writeFileSync(job.out + ".payload", payload);
    stats.saveProxy += performance.now() - t;
    blobs.push(bytes);
  }
  return { stats, blobs };
}

async function worker(job) {
  const fixture = job.type === "texture" ? {
    root: job.root,
    groups: textureFiles(job.root, job.limit),
    code: rendererMethods(job.extracted),
  } : {
    atlas: atlasFiles(job.root, job.limit), pvr: job.pvr, scratch: job.scratch,
  };
  if (job.type === "texture") {
    fixture.buffers = new Map(fixture.groups.flatMap(({ files }) =>
      files.map((file) => [path.normalize(file), fs.readFileSync(file)])));
  }
  process.send({ ready: true });
  process.once("message", async ({ time }) => {
    try {
      await new Promise((resolve) => setTimeout(resolve, Math.max(0, time - Date.now())));
      const idle = monitorEventLoopDelay({ resolution: 1 });
      idle.enable();
      await new Promise((resolve) => setTimeout(resolve, 3));
      const start = performance.now();
      const beganAt = Date.now();
      const cpuStart = process.cpuUsage();
      const eluStart = performance.eventLoopUtilization();
      const { stats, blobs } = job.type === "texture"
        ? await textureTrial(fixture, job.mode)
        : await atlasTrial(fixture, job.mode === "serial" ? 1 : 3);
      const wallMs = performance.now() - start;
      const cpu = process.cpuUsage(cpuStart);
      const eventLoop = performance.eventLoopUtilization(eluStart);
      await new Promise((resolve) => setTimeout(resolve, 3));
      idle.disable();
      const hash = crypto.createHash("sha256");
      for (const bytes of blobs) hash.update(bytes);
      process.send({
        project: job.project, mode: job.mode, type: job.type, execution: job.execution,
        round: job.round, start: beganAt, wallMs, cpuMs: (cpu.user + cpu.system) / 1000,
        loopP99Ms: idle.percentile(99) / 1e6, loopMaxMs: idle.max / 1e6,
        utilization: eventLoop.utilization, count: blobs.length, stats, hash: hash.digest("hex"),
      });
      process.disconnect();
    } catch (error) {
      console.error(error);
      process.exit(1);
    }
  });
}

async function execute(jobs) {
  const ready = [];
  const results = [];
  const children = jobs.map((job) => {
    const child = fork(__filename, ["--child", JSON.stringify(job)], {
      stdio: ["ignore", "inherit", "inherit", "ipc"], windowsHide: true,
    });
    let readyDone, readyFail;
    ready.push(new Promise((resolve, reject) => { readyDone = resolve; readyFail = reject; }));
    results.push(new Promise((resolve, reject) => {
      child.on("message", (message) => message.ready ? readyDone() : resolve(message));
      child.once("error", (error) => { readyFail(error); reject(error); });
      child.once("exit", (code) => {
        if (code !== 0) {
          const error = new Error(job.project + " worker exited " + code);
          readyFail(error);
          reject(error);
        }
      });
    }));
    return child;
  });
  const finished = Promise.all(results);
  finished.catch(() => {});
  try {
    await Promise.all(ready);
    const time = Date.now() + 100;
    for (const child of children) child.send({ time });
    return await finished;
  } catch (error) {
    for (const child of children) if (child.exitCode === null) child.kill();
    throw error;
  }
}

async function main() {
  if (process.argv[2] === "--child") return worker(JSON.parse(process.argv[3]));
  const config = JSON.parse(fs.readFileSync(process.argv[2], "utf8").replace(/^\uFEFF/, ""));
  const specs = [
    { type: "texture", modes: ["files", "ram"], limit: config.textureGroups || 96, rounds: config.textureRounds || 3 },
    { type: "atlas", modes: ["serial", "pool3"], limit: config.atlasPages || 2, rounds: config.atlasRounds || 2 },
  ];
  fs.mkdirSync(config.scratch, { recursive: true });
  const hashes = new Map();
  for (const spec of specs) {
    if (config.type && config.type !== spec.type) continue;
    for (let round = 0; round < spec.rounds; round++) {
      const modes = round % 2 ? [...spec.modes].reverse() : spec.modes;
      const executions = round % 2 ? ["overlap", "solo"] : ["solo", "overlap"];
      for (const execution of executions) for (const mode of modes) {
        const jobs = Object.entries(config.projects).map(([project, root]) => ({
          project, root, mode, execution, round, type: spec.type, limit: spec.limit,
          extracted: config.extracted, pvr: config.pvr, scratch: config.scratch,
        }));
        const outputs = execution === "overlap" ? await execute(jobs) : [];
        if (execution === "solo") for (const job of jobs) outputs.push(...await execute([job]));
        for (const row of outputs) {
          const key = row.project + ":" + spec.type;
          if (hashes.has(key)) assert.equal(row.hash, hashes.get(key), key + " output differs");
          hashes.set(key, row.hash);
          console.log(JSON.stringify(row));
        }
      }
    }
  }
}

main().catch((error) => { console.error(error); process.exitCode = 1; });
