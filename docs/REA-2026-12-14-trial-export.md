# DigAPet Studio export trial

The serve trace measured 22.445 s on build 2, including 11.055 s for the
first visit and 7.030 s for exportMainScene. These are pre-trial measurements.
The earlier cold compiler invocation had an unusable HUD symbol table.
Its trigger is unknown. Matching wrapper keys alone cannot establish that
the two cold invocations have interchangeable outputs.

## Reproduction

Run scripts/verify_all.py with a supported stock ASAR. The combined test
archive is asar-patches/out-spec2/app.verify.asar. Keep the same serve
wrapper, loader modules and project revision for both runs. Fully exit Studio
between runs so the new renderer inherits the process environment.

1. Start with FCC_SKIP_AUTO_COMPILE unset. Open, save, run twice and inspect
   %TEMP%/fc-trial-build.jsonl alongside wrapper logs. auto.open and auto.save
   record attempts, including ones the compiler may reject while busy.
2. If the unwanted invocation follows auto.save, set FCC_SKIP_AUTO_COMPILE=save
   for that Studio process. Use open only for auto.open. The experimental
   both setting suppresses both. Verify the corresponding skip event appears.
   The editor may delay diagnostics or enum updates. Check these, manual
   compile, changed scripts, HUD bindings and scene contents before adoption.
   Unset the variable and restart to restore automatic compilation.
3. Compare cold runs with equivalent empty caches separately from warm runs.
   Check compiler exits, storage decisions and restored registration tokens.
   Compare several warm builds including a texture edit and a scene edit.

## Scope

The trial-export spec targets editorview.fb057455 and common~EGD.b50e4727.
Resource visitation still uses the live collector in its original order.
File progress callbacks are spaced by 50 ms with a final pending update.
visit.types has a types array of [fileType, count, elapsedMs] per visit.
The event itself has near-zero duration. Use visit for total wall time.
Non-file entries are outside the counters.

scene.variant and scene.tree measure successful variant traversal and
entity export inside exportScene, which also handles sublevels. Correlate
by timestamps with exportMainScene. Empty child lists and empty offline
combine queues skip async calls. Entity errors propagate to the caller.
No resource bytes, IDs or scene outputs are reused between builds.

