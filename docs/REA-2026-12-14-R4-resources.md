# R4 resource export trial for PVZ

Base Studio ASAR d3105967, previous trial 88666658. The previous warm
builds took 9.078 and 9.118 seconds with 201 prefabs and 495 textures.
The first resource pass spent 3524 and 3574 ms in scene prefab export.
No bounding requests ran. The changes live in trial-resource.spec.json,
applied after trial-export and trial-prefab.

## Shipped execution paths

- In common~EGD, ExportPrefab updates variants via module 35624. The update
  can mutate children, unpack variants and purge stale entities. Export
  also assigns IDs, validates components and collects dependencies.
  CombineMeshes in editorview can switch the loaded scene before a Unity
  request. Keep all these operations in order. Synchronous prefab leaves
  now finish without allocating and awaiting an empty promise per child.
  Merge and combine calls still block traversal. The async public method
  remains available to ordinary scenes. No serialized prefab is reused.
- In pacPcklet, only unique Android, IOS and WebGL texture targets are
  eligible for parallel processing. Each writes its own platform directory.
  Await all results, then assemble in stock order. Metadata-only items
  retain their original handling. The two PVR implementations in editorview
  and common~GD share resize options only within one parallel group with
  matching source path, fingerprint, mipmap and size. Each platform still
  checks its own format, version, readable flag and output. Directory creation
  moves to the cache miss path. Module 74310 fingerprints size and mtime,
  so the existing limitation for same-size edits preserving mtime remains.
- buildMeshCombinedResources requests the Unity list once. Static meshes
  use Mesh2ColliderMesh.exe with separate input and output paths. Start up
  to four conversions together and consume their results in source order.
  Duplicate, ambiguous or overlapping mesh names force serial conversion.
  Pending jobs drain before return, including on an exception. The stock
  converter wrapper retains its own error reporting and file checks.

## Verification

The Node harness runs extracted methods with simulated dependencies,
including reordered completion, duplicate keys, tool rejection, validation
failure, serial execution and source or setting changes.

Native tool measurements on temporary copies, in milliseconds, with
alternating execution order. This excludes Unity, traversal and packaging.

| Work                                            | Sequential runs     | Parallel runs       | Output                                                           |
| ----------------------------------------------- | ------------------- | ------------------- | ---------------------------------------------------------------- |
| Two PVZ static mesh inputs                      | 380.6, 350.8, 377.9 | 160.9, 160.0, 206.0 | 12/12 exact matches                                              |
| One PNG encoded for ETC2, BC3 and ASTC at 64x64 | 142.9, 138.0, 125.2 | 49.6, 52.3, 56.3    | 18/18 payloads matched after excluding the 44-byte Studio header |

## Live comparison

Use the same scene, source revision and wrapper. Compare warm runs separately
from a first run and from a modified texture. Check visual output, colliders
and prefab references. Set FCC_TEXTURE_BATCH=1 or FCC_COLLIDER_BATCH=1
before starting Studio to serialize the corresponding work. These flags
do not undo other changes. Compare to the previous archive for full baseline.

In fc-trial-build.jsonl, the types field carries these detail records.

- prefab.stats includes variantMs, rootMs, slowestMs, entities, leaves and
  merge/combine calls and times. Merge and combine are nested in rootMs.
- texture.stats includes groups, parallel groups, platforms, failures,
  wallMs, pvrMs and readMs. Per-platform waits overlap. Use wallMs for
  elapsed group time. pvrMs includes validation and potential encoding.
- mesh.stats includes unityMs, parseMs, packMs, colliders, peak and waitMs.
  waitMs is inside packMs. The meshCombine span measures the whole phase.

No live build speedup is established by the isolated converter measurements.
