Posting order: paste Message 1 (opener) first, then one category per message in the same thread.
Message 1 is the symptom summary. Messages 2-6 each cover one category:
what we did, why, our approach, measured result, and what we're asking the team to check/fix.

--- Message 1 (opener) ---

o/ Hi guys,

Currently, the editor and compiler are slow or bug for me and the team. For example:
Every Run in editor takes around 30s or more depends on the project and even nothing changed when I am tweaking the UIs or scene, it has to full compile which is annoying.
Opening the editor import the audio every time, while other assets like mesh,... etc is correctly cached, but audio is not?
Editing UI and save caused it to run the compiler.
Alt+Tab out of editor after pressed "Run" sometimes caused it to stuck at Build until you open the Editor window again.
0% loading in the client
Editing code or just Alt+Tab sometimes just caused the Editor not responding and we have to kill task.

As such, I spent the past few days trying to optimize some of these from my side. I split what I did into a few categories below (wrapper, app.asar patches, runtime modules, WASM profiling). For each category I explain what it does, why I needed it, my approach, and what I hope the team can check or fix at the source.

--- Message 2 (Wrapper) ---

First, the wrapper around the compiler:
- What it is: a Go program that sits in front of fccompile_external.real.exe. The editor calls the wrapper instead, and the wrapper either serves the result itself or delegates to the real compiler.
- Why I needed it: every Run full-compiles (~30s on my PVZ project, 282 graphs) even when nothing changed. And I can't even cache by ID, because the IDs change every compile (I compiled the same project twice: type IDs different for 101/101 names, events 131/131, props 14/14). It looks like the compile order depends on Go map iteration in _TopologicalSort.
- My approach: snapshot cache + incremental merge outside the compiler. If nothing changed, it serves the stored output (~0.5-1.3s, byte-identical, no compiler spawn). If I edited a little, it recompiles only the changed graphs (~3s, verified equal to full compile output). It also handles the race where the editor rewrites EditorGenSymbol.json around spawn time (file missing/half-written), by waiting for it to be stable and rechecking after compile.
- What I'm asking the team: (1) Can the ID allocation be deterministic? Even sorting the tie-break in _TopologicalSort would make output reproducible and my whole remapping layer unnecessary. (2) Is an official incremental mode planned (--incremental with previous output)? That would replace my merge engine for everyone. (3) Can EditorGenSymbol be written atomically and keep ERes IDs stable when registration didn't change? That would remove the wait/recheck hacks after UI saves.

--- Message 3 (app.asar patches) ---

Second, the app.asar patches (25 specs, exact string replacements on the stock ASAR, fail-closed if Studio updates change the anchors):
- What they do: parallelize scene resource loading (mesh, mesh2collider, bus, atlas, PVR crunch), skip atlas repacking when content is unchanged (atlas-skip, tier3), load scenes copy-on-write with gzip stash, and stop Chromium from throttling the renderer when the window is inactive (no-throttle).
- Why: scene load reads mesh/collider/bus one by one (bottleneck), unchanged atlases still re-encode PNG/PVR because the GetSaved() guard is unreliable for cache-loaded instances, and Alt+Tab during a build can freeze progress until the window is focused again.
- My approach: each spec is a precise find/count replacement, gated by anchor lint + signature dispositions + duplicate scan before writing, so a wrong patch can never silently apply. Measured: zero atlas/audio re-imports in my final test sessions when content is unchanged; builds keep going in the background with no-throttle.
- What I'm asking the team: (1) Can the "atlas changed?" decision be by content hash, and scene resources loaded in parallel in the editor itself? (2) Can the renderer stay active while a build/compile is running, so Alt+Tab doesn't stall it at Build?

--- Message 4 (runtime modules in _patchmods) ---

Third, the runtime loader modules (_patchmods, loaded by a small bootstrap in app.asar; a DISABLE file turns everything off instantly):
- What they do: compile-dedupe coalesces the editor's 3 compiler spawns per save+Run into 1 (after the symbol is ready); cache-uptodate fast-paths the up-to-date check by mtime; startup-cache caches install files read via app://; log-method-filters / warn-off filter internal logs; freeze-guard and read-probe guard internal paths.
- Why: I measured 3 spawns per save+Run, the size+mtime check re-importing audio on every editor open, install files being read from disk on every app:// request, and one log channel (type-2 dispatch) going straight to console.warn bypassing all filters — 7,429 "is missing!" lines in one day of FE logs.
- My approach: work around each at runtime without rebuilding the ASAR. Measured: spawns 3 → 1; zero audio re-imports when unchanged; log spam went to 0 after blocking at console.warn (the only choke point that covers both DevTools and the FE log file).
- What I'm asking the team: (1) Can the editor spawn the compiler once per save+Run, after symbol generation finishes? (2) Can the up-to-date check use a content hash stored in .meta, so unchanged audio doesn't re-import every open? (3) Is there a level/category for that log channel, and can missing-resource logs be grouped by resource instead of repeating thousands of times?

--- Message 5 (WASM profiling) ---

Fourth, the WASM profiling copies:
- What I did: I built timing-only copies of the pinned EditorApp.wasm and GameApp.wasm (verified by source SHA-256). The hot functions (transform accessors like localPosition/localScale, entity init functions, load, etc.) get measuring bodies appended at free function-table indices — public indices and signatures stay identical, so existing calls don't change. I also have a small inspector that decodes direct calls from GameApp.wasm using its symbols, and refuses unknown instructions instead of scanning raw bytes.
- Why: without Studio sources or perf counters, I can't see where time goes inside the editor/game WASM modules, so I can't tell which functions are actually hot.
- What I'm asking the team: is there an official way to profile these modules (symbols, perf counters, or a profile build per release)? Right now my copies break on every Studio update because they're pinned to one source hash. Even a published list of hot functions per build would help.

--- Message 6 (still open questions) ---

There are also two things I still don't understand, so mostly I'm asking here:
- 0% loading in the client: sometimes the client stays at 0% and never enters. I optimized scene loading on my side (parallel resources, copy-on-write), so loading is faster in general, but this stuck-at-0% still happens and I have no fix for it. Is this a known issue? Is there a log or metric I should collect when it happens?
- Editor not responding: sometimes when editing code or Alt+Tab-ing, the editor freezes and I have to kill the task. On my side I added a freeze-guard module and the no-throttle patch, and it happens less often now, but it still happens. Is there a known freeze case when switching windows or editing code? If yes, is there a dump/log the team wants me to capture next time?

--- Message 7 (closing) ---

That's all from me. The wrapper/app.asar/runtime work above is what I did these past days to optimize from my side — measured on PVZ (282 graphs) and DigAPet (245 graphs) with the real compiler. I'm happy to share the projects, logs and measurements for any item, and to retire my workarounds for the ones the team fixes at the source. Thank you guys for checking!
