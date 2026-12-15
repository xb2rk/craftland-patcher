# R4.1 and R1.5 trial

## Prefabs

In common~EGD.b50e4727, pacItem loads the prefab and CollectRelyOns
sets a shared ReliesCollect set. UI and scene traversal must stay serial.
After scene export the optional buildBoundingBox branch clones the variant,
resets its pose and requests RequestBoundingBox. In common~E.09b29c2c
Request uses a unique reqId and pendingRequests map. The response updates
the original prefab, which 1393.94758662 later reads via __BoundingBox.

The trial bounds in-flight jobs to four per visit. Repeated references to
the same object flush prior work. The final flush also runs on a traversal
error. The Node harness tests reordered responses, a rejected request,
UI bypass, partial batches, serial mode and early abort. Unity concurrency
and actual request frequency need a live run.

For a serial comparison set FCC_PREFAB_BATCH=1 before starting Studio.
Compare warm builds with the same project revision. Inspect prefab.stats
in fc-trial-build.jsonl under types. requests counts bounding calls,
prepareMs covers cloning and serialization, waitMs measures time blocked
draining jobs (includes preparation in serial mode). uiMs and sceneMs
include dependency collection. Use visit for wall time including final
drain. Check prefab bounds and resource errors. If requests is zero,
batching cannot accelerate that build. No cross-build cache was added.

## Compiler HIT

copyTreeWithRemap applies equal-length registration substitutions in the
destination write for both editorGen and compiled. Existing HIT gates,
token restore and manifest validation remain. The legacy regRemapFiles
log counts substitutions.

Set FCC_TEST_COPY_SNAPSHOT to a snapshot directory, then run
`go test -run TestSnapshotCopyParity -v -count=1` in wrapper.
The benchmark compares the shared tree copier followed by a separate
remap against a fused copy with a synthetic equal-length ID. It alternates
order and checks bytes in temporary directories outside timed sections.

| PVZ round | Separate ms | Fused ms |
| --------- | ----------: | -------: |
| 1         |       664.5 |    688.5 |
| 2         |       693.1 |    634.3 |
| 3         |      1224.7 |   1101.0 |
| 4         |      1174.8 |    861.9 |

All four rounds matched with 188 substitutions. This excludes compiler
startup, gates, cleanup and the Studio build. Recheck on live data.
