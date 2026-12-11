> **Historical snapshot** — tài liệu tại thời điểm ghi, không còn được cập nhật. Đường dẫn trong nội dung có thể đã cũ; xem docs/README.md để tới tài liệu hiện hành.

# regid-permutation — EditorGenSymbol.json ID assignment: editor vs compiler

Date: 2026-12-11. Research only; no editor/binary files were modified.
Scope: why PlantsVsZombiesFCC-ui-sync-qa (PVZ) symbol IDs appear to permute
while DigAPet appears stable, and what invariant a serve/fingerprint layer
should use.

## TL;DR verdict

- The editor assigns almost all IDs deterministically from already-persisted
  values (description IntValues, nsResourceIds, settings typeIDs). The one
  exception is deliberate: the resource-registration enums (ERes* static,
  EResKey* graph-map) and the Res graph ID are generated with Math.random()
  on every symbol generation. Those IDs are volatile by design.
- fccompile_external.real.exe (Go 1.21.13) does NOT rewrite
  EditorGenSymbol.json. It only reads it (-s flag / default
  ./Temp/UGCLanguage/editorGen/EditorGenSymbol.json), seeds a counter from
  NameSpace.UIDSeed, registers the editor IDs verbatim, and allocates new IDs
  for FCC-defined types with ++counter in parse order. No Go-map-iteration
  assignment was found; map ranges exist only when collecting already-numbered
  types for the precompile assembly.
- So a "permutation" between a compiled run and a later read of the live
  Temp/.../EditorGenSymbol.json is editor regeneration N+1 vs N, not a
  compiler rewrite. PVZ is dominated by the volatile ERes section
  (136 of 141 main enums) and its UI/HUD path consumes those IDs; DigAPet's
  stable sequential skeleton is much larger. The mechanism is
  project-independent: DigAPet ERes IDs rerandomize on the next
  GenerateEditorLib() too (only one independent DigAPet copy was preserved
  on disk, so byte-stability across generations could not be reproduced
  for DigAPet — see section 4).
- Safest guard: never pair compiled output with the live symbol file.
  Fingerprint = stable-section ID-map equality + ERes name/Items skeleton,
  plus a generation token = digest of the volatile ERes/Res ID-map recorded
  at compile time from the preserved symbol copy used for that compile.
  Serve only when the token matches the preserved copy. Canonical remap of
  ERes IDs by name is only safe if applied to the compiler input before
  compiling (compiled outputs embed the IDs).

## Artifacts examined

- Editor bundle: resources/app.asar.stock-d3105967 (stock asar,
  69,823,197 bytes). Editor chunk: js/editorview.fb057455.js (4,037,094
  bytes; offsets below are character offsets into this file). Supporting
  chunks: js/common~EGD.b50e4727.js (CustomTypeManager),
  js/common~GD.78a09702.js and js/editorview.fb057455.js (duplicate
  ResourceRegistrationHelper module), js/common~E.09b29c2c.js (static
  resource-enum symbol generation), js/1393.94758662.js (callback
  registration).
- Compiler: resources/LocalData/Utilities/UGCLanguage/release/
  fccompile_external.real.exe (11,980,288 bytes, sha256
  a5d003dd8319428d4a5c9630689c0b832ac875c9a058c5fa4bb6c8e72816c970,
  Go 1.21.13, module "command-line-arguments", packages fcg_parser/src
  and main). REA/Ghidra 12.2 via open_binary/search/analyze_function;
  24,372 procedures, image base 0x400000.
- Project symbols (current Temp copies + preserved experiment copies
  under _patch-sources/archive):
  - PVZ current: Temp/UGCLanguage/editorGen/EditorGenSymbol.json
    (131,033 bytes, NameSpace u61z4Fw9, UIDSeed 100010)
  - PVZ preserved: .../code-phase2/editorGen-good/EditorGenSymbol.json
    (129,163 bytes) and editorGen-bad (same IDs, Items stripped)
  - DigAPet current: Temp/UGCLanguage/editorGen/EditorGenSymbol.json
    (225,506 bytes, NameSpace G6zqWuSW, UIDSeed 100312)

## 1. Editor: how IDs are assigned (static JS)

### 1.1 GenerateSymbolFile() — js/editorview.fb057455.js @2151367 (method in EditorLibGenerator class HN)

Reconstructed from minified source (variable names as in bundle):

    GenerateSymbolFile(){
      const e=f.V.Get(V.B), t=f.V.Get(ni.Ol), a=f.V.Get(Z.Pw);
      this.TypeIdToEditorIdMap={Components:new Map,Enums:new Map,Events:new Map};
      const r=this.GenerateComponentsSymbol(),
            i=this.GenerateEventsSymbol(),
            n=this.GenerateGraphsSymbol(),
            o=this.GenerateEnumsSymbol(),
            s={Components:r,Events:i,Graphs:n,Enums:o},
            l={NameSpace:xN(e,a),
               FileSpaces:[{Path:co.jG.EditorGenLibName,Symbol:s}]};
      for(let c of e.RootPackageGFile){
        const e=t.FileName(c.path,false);
        if("ff"==e)continue;
        let a={Components:this.GenerateComponentsSymbol(e),
               Events:this.GenerateEventsSymbol(e),
               Graphs:this.GenerateGraphsSymbol(e),
               Enums:this.GenerateEnumsSymbol(e)};
        this.GenerateSymbolsFromECAD(a,e);
        l.FileSpaces.push({Path:e+".fcc",Symbol:a});
      }
      return JSON.stringify(l,null,2);
    }

Key points:
- No ID counter and no sorting here. FileSpaces order = main space first,
  then RootPackageGFile order (skipping the "ff" package). Both projects
  have the same 3 extra packages (wehss29x, BA9iBjOL, sQGQ0ldo).
- NameSpace comes from helper xN (same file @2127194):

      const xN=(e,t)=>{
        const a=t.CustomTypeManager.GetMaxTypeIdAsSeed()+1;
        return {Name:e.NamespaceId, ID:e.NamespaceIntId, UIDSeed:a};
      };

  i.e. UIDSeed = (max type ID currently known to CustomTypeManager) + 1.
  It is a lower-bound seed for the compiler's own allocator (section 2),
  not a per-symbol ID.
- TypeIdToEditorIdMap is reset at the start of every GenerateSymbolFile()
  and repopulated during the four Generate*Symbol() calls as
  Map<IntValue, editorTypeIdString> (Components/Enums/Events only; graphs
  are not entered). EditorLibGenerator.GetTypeIdToEditorIdMap() exposes it;
  UGCLanguageModule.GetLastSymbolFileIDCache() (@2179833) returns it
  for editor UI purposes (mapping compiler-message type IDs back to editor
  type names, e.g. TryOpenFileFromComplierMessage). It is in-memory only.

### 1.2 Components / Enums / Events: IDs are read, not assigned

GenerateComponentsSymbol(e) @2146396:

    GenerateComponentsSymbol(e=""){
      const t=f.V.Get(Z.Pw), a=t.CustomTypeManager.GetTypeSettings();
      let r=null,i="";
      e?(r=a?.OtherModuleTypeDefines?.[e],i=e+"00"):r=a?.TypeDefines;
      const n=t?.FCCCustomRegistrar?.CustomComponentFromFcc,
            o=Object.entries(r??{}).map(([e,t])=>{
        t.IsPartial||(e=i+e);
        const a=fn.wz.CurrentDescriptionFile.GetVarType(e);
        if(!a)return void console.error("Component "+e+" not found");
        if(n?.has(a.Name))return void console.log("[EditorLibGenerator] Skipping FCC component in symbol:",a.Name);
        const r=[];
        for(const i of t.PropDefines)if(i.propID>0){
          ...
          r.push({ID:n.IntValue, Name:GetScriptName(i.name,"prop",a.Name,i.label)});
        }
        this.TypeIdToEditorIdMap.Components.set(a.IntValue,e);
        const o=_n.rq.IsCustomComponentType(a),
              s=o?GetScriptName(a.Name,"component","",t.label):a.ScriptName;
        return {Name:s, ID:a.IntValue, Props:r};
      })).filter(e=>e);
      return o;
    }

- Iteration is Object.entries(TypeDefines) — JS object insertion order
  (order keys appear in the settings asset JSON), filtered, never sorted.
- ID = a.IntValue from CurrentDescriptionFile.GetVarType(editorId):
  a pre-existing integer attached to the ECA description type. The
  generator does not allocate it.
- Prop IDs likewise read from GetItem(e).IntValue (description items).

GenerateEnumsSymbol(e) @2147457 (same pattern for custom enums):

    const n=Object.entries(r??{}).map(([t,a])=>{
      t=i+t;
      const r=fn.wz.CurrentDescriptionFile.getType(t);
      if(!r)return void console.error("Enum "+t+" not found");
      const n=r.IntValue;
      if(n)return this.TypeIdToEditorIdMap.Enums.set(n,t),
        {Name:GetScriptName(r.Name,"enum","",a.label),ID:n,Items:[]};
      console.error("Enum "+t+" typeID is 0, ignore it");
    }).filter(e=>e),
    s=e?[]:o.GenerateResourceEnumSymbolInfo(),   // main space only
    l=[...n,...s];
    l.push({Name:GN.HP,ID:t.CustomTypeManager.GetNamedTypeID(GN.HP),Items:[]});
    ... customEconomyShops -> GN.nO, TagSetting -> GN.IA,
        physical layers -> GN.ew, visibility layers -> GN.l9,
        data tables -> GN.UU (each only if configured) ...
    const y=this.GenerateACStateEnumSymbol();
    return y?.length&&l.push(...y),l;

- Custom enum IDs again = description getType(t).IntValue, in
  Object.entries(enumDefines) insertion order. Zero IDs are dropped.
- Resource enums (section 1.4) are spliced after custom enums, main
  FileSpace only (s is empty for package spaces).
- The appended named enums (EPhase, ECustomShop, ETag, EPhysicalLayer,
  EVisibilityLayer, EDataTable, plus AC-state enums EACState*) get IDs from
  CustomTypeManager.GetNamedTypeID(name), in the fixed code order above.
  These named enums are appended for EVERY FileSpace (main + each package),
  which is why EPhase etc. repeat identically in all 4 FileSpaces.

GenerateEventsSymbol(e) @2150355 (same pattern):

    return e&&(i=r.__otherModuleEvents[e]),
      i?Object.entries(i).map(([e,a])=>{
        let r=a.enitityType+"::"+t+a.key;      // t = module prefix
        const i=fn.wz.CurrentDescriptionFile.GetEventDefine(r);
        return i?(this.TypeIdToEditorIdMap.Events.set(i.IntValue,r),
          {ID:i.IntValue,Name:GetScriptName(i.Name,"event","",i.Label)})
          :(console.error("Event "+e+" not found"),null);
      }).filter(e=>e):[];

GenerateGraphsSymbol(e) @2150845 (same pattern):

    const r=t.FilterByGFileType(void 0,Y.QL), i=t.FilterByGFileType(void 0,Y.aV),
          n=[...r,...i].map(t=>{
      ... if package prefix mismatch return null ...
      const o=(0,RN.s)().GetGraphID(t.gfile), ...
      return {ID:o,Name:l,Props:c,Funcs:d};}));
    if(!e){ n.push(...e2.GenerateResourceGraphSymbolInfo()) }
    return n.filter(e=>e);

GetGraphID lives in module 71717 (common~EGD @3012885 and duplicates):
getECAGraphID(e){return e.nsResourceId} for ECA graphs (persisted
per-file string ID, stable); ScriptIDAdapter.GetScriptID(e) for .fcg.
GenerateSymbolsFromECAD(a,e) (@2142765) additionally appends, per package,
cached description.ecad events/components/enums with their IntValues.

### 1.3 Where the pre-existing IntValues come from (CustomTypeManager, common~EGD)

CustomTypeManager (class Aa @1484016):

    constructor(){this.__usedTypeIds=new Set,this.__startTypeId=_r.VI,
      this.__maxTypeId=0,this.__namedTypeIds=new Map}
    LoadAllSettings(){
      ... GetSetting for type/enum/event assets (create if missing) ...
      this.__typeSettingAsset.FixScriptTypeIds(this);
      this.__enumSettingAsset.FixScriptTypeIds(this);
      this.__eventSettingAsset.FixScriptTypeIds(this);
    }
    Use(e){return !!this.__usedTypeIds.has(e)||
      (this.__usedTypeIds.add(e),e>this.__maxTypeId&&(this.__maxTypeId=e),!1)}
    GetMaxTypeIdAsSeed(){if(this.__maxTypeId>0)return this.__maxTypeId;
      if(!this.__usedTypeIds)return this.__startTypeId;
      let e=this.__startTypeId; for(const t of this.__usedTypeIds)t>e&&(e=t);
      return this.__maxTypeId=e,e}
    GenerateNewID(){while(this.__usedTypeIds.has(this.__startTypeId))this.__startTypeId++;
      let e=this.__startTypeId++; return this.__usedTypeIds.add(e),e>this.__maxTypeId&&(this.__maxTypeId=e),e}
    GetNamedTypeID(e,t){return this.__namedTypeIds.has(e)?this.__namedTypeIds.get(e):
      (t?this.Use(t)&&(t=this.GenerateNewID()):t=this.GenerateNewID(),
       this.__namedTypeIds.set(e,t),t)}

TypeSettings asset FixScriptTypeIds(manager) (@717007, same shape for
enum/event assets):

    FixScriptTypeIds(e){
      for(let t in this.TypeDefines){let i=this.TypeDefines[t];
        i.typeID>0&&i.typeID>=d.VI&&i.typeID<=p&&e.Use(i.typeID)&&(i.typeID=0);
        for(let t of i.PropDefines)
          t.propID>0&&e.Use(t.propID)&&(t.propID=0);}
      for(let t in this.TypeDefines){let i=this.TypeDefines[t];
        i.typeID||(i.typeID=e.GenerateNewID());
        for(let t of i.PropDefines)t.propID||(t.propID=e.GenerateNewID());}}

So custom typeIDs are allocated once with GenerateNewID() (monotonic
counter from __startTypeId, skipping used IDs; behaviourally the 100000
range — PVZ named IDs start at 100001, DigAPet ECustomShop is 100000),
persisted in the ProjectSettings assets, and merely re-registered by
Use() on each load. Duplicates/out-of-range values are zeroed and
reassigned in object-key order. Because persisted IDs survive, this is
stable across sessions unless the settings object key order changes
(asset rewritten with different insertion order for not-yet-numbered
entries) — the only editor-side source of sequential-ID churn, and it
only affects entries that were missing IDs at load time.

GetNamedTypeID results are cached only in the in-memory __namedTypeIds
Map (not persisted in the settings assets examined). Across editor
launches they are re-allocated in first-call order (GenerateNewID
skipping the used-set built by FixScriptTypeIds). In practice the
first-call order is the fixed append order in GenerateEnumsSymbol plus
any earlier UI-driven calls, which is why PVZ shows 100001..100005 and
DigAPet 100000/100284/100285/100301/100302/100309 consistently in the
preserved copies. This is a latent (not observed) permutation risk.

UIDSeed therefore equals max(used type IDs)+1 at generation time:
PVZ 100010, DigAPet 100312 in the current copies. It tells the compiler
where its own allocation counter may start without colliding with
editor-owned IDs.

### 1.4 The volatile section: resource enums + Res graph (Math.random)

Two independent random generators, both in the ResourceRegistration
helper (class in common~GD @859102ff and duplicated in
editorview @3301734ff; wrapper GenerateResourceEnumSymbolInfo /
GenerateResourceGraphSymbolInfo in editorview @2186003):

(a) Static resource enums ERes* (negative IDs, with Items):
    GenerateSymbolTableResourceEnumInfo() in common~E @152011:

        const o=()=>-1*Math.floor(1e6*Math.random()),
              r=(t,i)=>{const s=i(t),
                r=s.Values.map(((e,t)=>({Name:s.Keys[t].StringValue,Value:x(e)})));
                n.push({ID:o(),Name:e.GenerateResourceStaticEnumName(t.scriptName),Items:r})};
        this.resourceModule.getAllConfiguredTypes().forEach(...r(t,...)...),
        r(e.sceneData,this.ExportScene.bind(this)),
        r(e.uiData,this.ExportUI.bind(this));
        ... scene-child and ui-child enums likewise with ID:o() ...

    Registered as callback via RegisterGenStaticEnumSymbol in
    js/1393.94758662.js @125900 (RegisterResourceEnumSymbolGenerator):
    t.RegisterGenStaticEnumSymbol(()=>e.GenerateSymbolTableResourceEnumInfo()).

(b) Graph-map key enums EResKey* (positive IDs, empty Items):
    GenerateGraphMapEnumSymbol() in common~GD @860560:

        const e=[],t=()=>Math.floor(1e6*Math.random());
        this.getExportResources().forEach(n=>{
          const r=this.mapGfileTypeToAsideData(n.id);
          r&&e.push({Name:this.GenerateResourceGraphEnumName(r.scriptName),ID:t(),Items:[]})});
        ... sceneData.children and uiData.children likewise with ID:t() ...

    GenerateSymbolTableEnumInfo() returns [...staticCallback(), ...graphMap()].

(c) Res graph ID (string, session-scoped):
    at module load: k.resourceGraphId=
      "EDITOR_GEN_RESOURCE_REGISTERATION_ID"+Math.random().toString(36).substr(2,9)
    GenerateSymbolTableGraphInfo() emits
      [{ID:e(resourceGraphId),Name:"Res",Props:[...],Funcs:[]}]
    appended to Graphs for the main space only.

Consequences: on EVERY GenerateSymbolFile() call, every ERes* ID is a
fresh negative random in (-1e6,0], every EResKey* ID is a fresh random
in [0,1e6), with collision probability ~n^2/2e6 per generation
(n=68..85 per family, so collisions across the two families/regenerations
are expected eventually; within one generation a collision would alias
two resource types). The Res graph ID changes once per editor launch.
Names, order, and Items (resource child names/values) are deterministic.

### 1.5 What triggers regeneration

GenerateEditorLib() (ugclanguage module, editorview @2182854) writes
EditorGenLib.fcc (+ per-package .fcc) via GenerateHeaderFile() and then
EditorGenSymbol.json via GenerateSymbolFile(). Callers found:
- CompileInternal (@2175926): deletes Temp/UGCLanguage/compiled and
  .../editorGen directories, recreates them, awaits GenerateEditorLib(),
  then spawns the compiler with -s .../editorGen/EditorGenSymbol.json.
  Every editor compile therefore rerandomizes the ERes section.
- Resource-registration dialog submit (@1749219) and the batch-save
  registration flow (@2483844ff): BatchSaveSetting(...) then
  GenerateEditorLib() (with rollback on failure). Saving resource
  registration (e.g. UI types) rewrites the symbol file outside a compile.
- Lazy init during .fcg processing (@2171228):
  return a.hasUGCLanguageKindFiles()||a.GenerateEditorLib(), ...

## 2. Compiler: fccompile_external.real.exe (Go, REA/Ghidra 12.2)

Binary: PE x86_64, image base 0x400000, Go 1.21.13
(command-line-arguments build; packages fcg_parser/src, fcg_parser/src/parser,
fcg_parser/src/message, main). REA open_binary + search_strings /
search_procedures + analyze_function (complete) on the functions below.
Note on addressing: VA = file_offset + 0x400A00 (.text raw ptr 0x600);
an initial +0x400000 assumption produced one false LEA hit in
flag.(*FlagSet).parseOne, discarded after assembly verification.

String evidence (raw byte search + REA search_strings):
- "EditorGenSymbol.json": exactly 1 occurrence in the whole image, inside
  the single literal "./Temp/UGCLanguage/editorGen/EditorGenSymbol.json"
  (file offset 0x5EE4A2, VA 0x9EEEA2). Its only code reference (verified
  LEA scan, calibrated against the known UIDSeed reference) is in
  main.init.0 (0x893DA0, main.go:22) — the flag-package default value
  for -s. REA xrefs to the literal VA: none (Go rodata blobs are not
  Ghidra-defined strings here; do not read that as absence).
- "UIDSeed": exactly 1 occurrence (VA 0x9DBFB4); exactly 1 code xref,
  0x83792A inside LoadSymbolFile. No other function references the
  string — there is no second, write-side use of the key in code.
- "ERes" / "EResKey": 0 occurrences. The compiler never constructs
  resource-enum names; they arrive verbatim from the symbol JSON /
  EditorGenLib.fcc text.

### 2.1 LoadSymbolFile — 0x837460, fcg_parser/src/CompileHelper.go:16 (read-only)

Pseudocode essentials (Ghidra, REA evidence ev_434f7f4b...):
- Builds candidate paths: cwd/EditorGenSymbol.json, else
  exeDir/EditorGenSymbol.json (GetExecFilePath), plus
  cwd/<-s value> if the -s global (DAT_00F2E4F8 len / DAT_00F2E4F0 ptr)
  is set; IsExist checks; log.Fatalln "LoadSymbolFile failed, file not
  found: ..." if the -s path is missing.
- For each candidate: ReadJsonFile(path) into map[string]interface{};
  NameSpace.Name -> global string (0xF2E480), NameSpace.ID (float64 ->
  int) -> 0xF82BF8, NameSpace.UIDSeed (float64 -> int) -> counter global
  0xF054C8, clamped up to floor global 0xF054C0, and snapshot copy
  0xF054D0 := 0xF054C8. (Assembly @0x83792A..0x83797C confirms:
  LEA RCX,[UIDSeed]; MOV EDI,7; mapaccess; CVTTSD2SI; MOV [0xF054C8],RDX;
  CMP/MOV floor clamp; MOV [0xF054D0],RDX.)
- FileSpaces must exist else log.Fatal
  "[Error_InvalidSymbolFile] The symbol file parsing failed: %v:\n%v".
  Each entry: PathRedirectToCompilerBasePath(Path, symbolFilePath) ->
  global map[path]Symbol (verbatim interface{}), in JSON order.
- No writes, no marshaling, no ID changes in this function.

### 2.2 The compiler allocator: GenCustomUID — 0x85CAE0, FCBaseCompiler.go:72

    int64 (*FCBaseCompiler).GenCustomUID(self){
      DAT_00F054C8 = DAT_00F054C8 + 1;
      return DAT_00F054C8;
    }

Pre-increment of the UIDSeed-seeded global. Direct CALL xrefs are absent
because callers reach it through interface dispatch (and inlined
copies): ~20 sites reference 0xF054C8 in pairs (load/inc/store),
e.g. (*AliasCompilerHelper).GetAlias @0x819FE0 (AliasCompilerHelper.go:84)
and (*FCCompiler).EnterDefineFuncPointType @0x862120 (FCCompiler.go:179),
both with 0 map-iteration calls in their bodies. Allocation order is
therefore declaration-encounter (ANTLR Enter*) order during parsing —
deterministic for a fixed input file set/order — not Go map order.

### 2.3 LoadFCCSymbol — 0x823E00, AssemblyData.go:1715 (register verbatim)

(*AssemblyData).LoadFCCSymbol(*FCCFileInfo), ~10 KB body. It walks the
Symbol map sections (keys observed in pseudocode: Enums/ID/Name/Items/
Value, Components/Props/APIs, Events, Graphs/Funcs) and registers them
into AssemblyData caches (cf. (*AssemblyData).AddSymbolCache in pclntab).
No reference to the UIDSeed globals, no mapiternext, no Marshal/WriteFile:
editor IDs (including random ERes IDs) are stored verbatim and later used
for type resolution (e.g. CompileTypeNodeTypeID @pclntab).

### 2.4 GenPreCompileAssembly — 0x8967A0, main.go:293 (collect, filter by seed)

Contains 3× runtime_mapiterinit/mapiternext range loops and reads the
seed snapshot 0xF054D0 twice: if (seedSnapshot <= nodeID) then treat
EnumTypeTreeNode / ComponentTypeTreeNode as compiler-generated and emit
UGCType{ID: existing node ID, Name: ...} into the precompile assembly.
I.e. the snapshot is a threshold separating editor-owned IDs (< seed,
registered from the symbol file) from FCC-defined IDs allocated by
GenCustomUID (>= seed). Map iteration here only orders an already-numbered
collection in the output; it does not assign IDs. No GenCustomUID calls,
no WriteFile/Marshal in this function.

### 2.5 Does the compiler rewrite EditorGenSymbol.json? No (in .real.exe)

Binary-wide write-path audit:
- os.WriteFile (0x4D9040) code callers: exactly 2 sites —
  fcg_parser/src.ExportMessage2File @0x873900 (FileHelper.go:123;
  proto-marshal -> os.Stat/os.Remove/os.WriteFile(path,data,0666),
  generic compiled-output exporter; callers @0x896480, @0x897718 in
  GenPreCompileAssembly and @0x8988B1 in main.FCGCompiler) and
  main.FCGCompiler @0x8986C0 (main.go:449; json.MarshalIndent of
  UGCGraphDataV2 -> os.WriteFile(fmt.Sprintf("%v/%v.%v", outDir, name,
  "json")) — per-graph JSON, not the symbol file).
- encoding/json.Marshal (0x4F4A20) application caller: exactly 1 —
  fcg_parser/src.writeCompileEvent @0x861040 (FCCompileEvent.go:276;
  Marshal(CompileEvent) -> os.OpenFile("Temp/UGCLanguage/compileEvents/
  <date>.jsonl", O_CREATE|O_APPEND|O_WRONLY) -> File.Write). Not symbol data.
- os.OpenFile application caller is the same writeCompileEvent.
  search_procedures found no *WriteSymbol*/*SaveSymbol*/*DumpSymbol*
  function in fcg_parser/src or main (only LoadSymbolFile, LoadFCCSymbol,
  AddSymbolCache exist by name).

Conclusion: in fccompile_external.real.exe there is no code path that
writes EditorGenSymbol.json. The file the compiler reads via -s is
produced solely by the editor's GenerateEditorLib(). (Prior wrapper
audits describing "-s as compiler output" reflect the editor
orchestration around the spawn — CompileInternal deletes and regenerates
editorGen immediately before invoking the compiler, and registration
saves regenerate it afterwards — not a write inside .real.exe. The
non-.real shim/wrapper was out of scope and was not examined.)

## 3. Empirical comparison (preserved copies)

Current PVZ Temp symbol (main FileSpace): Components 4 (IDs 14,41,164,165
— builtin description types), Events 1 (100007), Graphs 1 (Res, random
suffix), Enums 141 = 68 ERes* static (all negative, with Items) +
68 EResKey* (all positive, empty Items) + 5 named (EPhase 100001, ETag
100002, EPhysicalLayer 100003, EVisibilityLayer 100004, EDataTable 100005).
Package FileSpaces contain only the same 5 named enums (+1 stable ECA
graph in BA9iBjOL). UIDSeed 100010.

Current DigAPet Temp symbol (main): Components 43 (custom 100002..),
Events 112 (100159..100310), Graphs 2 (1 ECA stable + Res random),
Enums 247 = ~71 custom (100107..) + 85 ERes* (negative) + 85 EResKey*
(positive) + 6 named (ECustomShop 100000, EPhase 100284, ETag 100285,
EPhysicalLayer 100301, EVisibilityLayer 100302, EDataTable 100309).
UIDSeed 100312.

Pairwise (name->ID per FileSpace/section):
- PVZ current vs preserved editorGen-good: 161 common symbols, 135 differ
  — 134 ERes-family enums + the Res graph ID. The other 26 (all
  Components, the Event, all named enums in all FileSpaces, the BA9iBjOL
  graph) are identical. ID sets of the ERes sections are disjoint
  (fresh random draws), not a permutation of a fixed set.
- editorGen-good vs editorGen-bad: identical ID map (bad = same
  generation with Items stripped) — consistent with a single editor
  generation preserved twice.
- Three fc-exp preserved copies (g1/g2/g3) are byte-identical
  (sha256 prefix 60b30050d074) — consistent with copies of one input
  generation passed through; they do not evidence a compiler rewrite.

## 4. Why PVZ permutes in practice while DigAPet appeared stable

The rerandomization mechanism (section 1.4) is project-independent:
both projects carry ERes/EResKey/Res entries and both regenerate on
every editor CompileInternal and on every resource-registration save.
Three project-specific factors explain the observed difference:

1. Composition. PVZ's symbol is 96% volatile section (136/141 main
   enums are ERes/EResKey; its only custom content is 4 builtin
   components, 1 event, 5 named enums). Any byte- or ID-sensitive
   fingerprint over PVZ is therefore dominated by random values.
   DigAPet's sequential skeleton (43 components, 112 events, ~71 custom
   enums, named enums) is large, so skeleton/ID-map checks pass and the
   ERes churn is easy to miss if the fingerprint normalizes or ignores
   the ERes range. (Caveat: only ONE independent DigAPet generation was
   found on disk; raw byte-stability of DigAPet across two real
   GenerateEditorLib() calls is contradicted by the code and should not
   be assumed.)
2. Workflow triggers. PVZ-qa work is UI/resource-registration-heavy:
   dialog submits and batch saves call GenerateEditorLib() outside
   compiles (section 1.5), so the live Temp symbol frequently diverges
   from the symbol generation the last compile consumed. DigAPet work
   (logic/components/enums) touches those paths far less, and its
   preserved test copies were typically taken from a single generation.
3. Runtime dependence. PVZ's failing path (HUD/CustomUI creation) is
   exactly a consumer of the ERes section: resource enum IDs and the Res
   graph are baked into compiled output at compile time (section 2.3).
   DigAPet's hot paths (components/events) use the stable sequential IDs.

Package count is NOT the differentiator: both projects have the same 3
extra root packages with near-empty symbols. Project size/async load
order likewise does not enter the ERes generators at all (pure
Math.random per generation); async completion order can only affect the
latent GetNamedTypeID first-call ordering (section 1.3), which was
stable in all preserved copies.

### HUD failure hypothesis (inference, consistent with symptom)

EditorGenLib.fcc declares the Res graph variables as
Map<EResKeyX, ...> over the static EResX enums; the compiler copies the
symbol's ERes/EResKey IDs into compiled assemblies. If artifacts compiled
against generation N are served together with a live symbol (or a later
regeneration) N+1, every ERes-keyed resource lookup misses — for UI/HUD
resources this surfaces as empty asset IDs ("HudAssetID is empty",
CustomUI creation failing for all UI types) while non-resource systems
(components/events/logic, stable IDs) keep working. This matches the
reported PVZ symptom pattern; it was not runtime-verified in this pass.

## 5. Recommended fingerprint / serve invariant

Treat EditorGenSymbol.json as two coupled parts with different lifetimes:

1. Stable skeleton (safe to fingerprint across generations):
   - Per FileSpace/section: sorted name set for Components/Events/Graphs/
     Enums, with the name->ID map for all non-ERes entries (including
     named enums EPhase/ETag/... and AC-state enums).
   - ERes*/EResKey* entries: name set + Items (Name,Value) pairs only —
     never their IDs.
   - NameSpace.Name/ID (not UIDSeed alone: UIDSeed changes whenever any
     custom type is added, by design).
2. Volatile generation token (must match exactly for pairing):
   - sha256 over the sorted (Name,ID) pairs of ERes*, EResKey*, and the
     Res graph ID, computed from the exact symbol file handed to the
     compiler for a given compile, stored with that compile's outputs.
   - Serve invariant: compiled outputs may be served only with the
     preserved symbol copy whose token matches. Never read the live
     Temp/.../EditorGenSymbol.json as the companion of previously
     compiled output — CompileInternal deletes/regenerates it on every
     editor compile and registration saves rewrite it asynchronously.
3. Optional hardening (changes compile inputs, not just serving):
   canonicalize ERes IDs by name before invoking the compiler
   (e.g. ID := deterministic hash(name) mapped into the negative /
   positive ranges the editor uses), rewriting both the -s input and
   the preserved served copy identically. This makes the volatile
   section reproducible across generations. It is NOT valid as a
   post-hoc remap of already-compiled outputs, whose embedded IDs
   cannot be rewritten by symbol-side normalization.
4. Guard the latent risks: assert the ERes/EResKey ID sets within one
   generation are collision-free and disjoint from the sequential range,
   and flag any change in the stable name->ID map (not just names) as a
   hard mismatch — sequential-ID churn (FixScriptTypeIds reassignment,
   GetNamedTypeID first-call reordering) should be loud, not fingerprinted away.

## 6. Function/address reference

Editor (stock asar js/editorview.fb057455.js unless noted):
- xN (NameSpace/UIDSeed helper) @2127194; TypeIdToEditorIdMap init @2127916
- GenerateComponentsSymbol @2146396; GenerateEnumsSymbol @2147457;
  GenerateEventsSymbol @2150355 area; GenerateGraphsSymbol @2150845;
  GenerateSymbolFile @2151367; GenerateSymbolsFromECAD @2142765
- GenerateEditorLib @2182854; CompileInternal @2175926;
  registration-dialog caller @1749219; batch-save caller @2483844
- GenerateResourceEnumSymbolInfo/GraphSymbolInfo wrappers @2186003/@2186107
- ResourceRegistrationHelper (duplicate module) @3301734-3303593:
  GenerateSymbolTableEnumInfo, GenerateGraphMapEnumSymbol (Math.random t()),
  resourceGraphId module-load random
- js/common~E.09b29c2c.js: GenerateSymbolTableResourceEnumInfo @152011
  (o=()=>-1*Math.floor(1e6*Math.random()))
- js/common~EGD.b50e4727.js: CustomTypeManager class Aa @1484016
  (GenerateNewID/GetMaxTypeIdAsSeed/GetNamedTypeID), FixScriptTypeIds @717007
- js/1393.94758662.js: RegisterResourceEnumSymbolGenerator @125900

Compiler (fccompile_external.real.exe, REA/Ghidra 12.2):
- main.init.0 @0x893DA0 (main.go:22) — -s default "./Temp/UGCLanguage/editorGen/EditorGenSymbol.json"
- fcg_parser/src.LoadSymbolFile @0x837460 (CompileHelper.go:16) — read-only; UIDSeed -> 0xF054C8, clamp floor 0xF054C0, snapshot 0xF054D0
- (*FCBaseCompiler).GenCustomUID @0x85CAE0 (FCBaseCompiler.go:72) — ++0xF054C8
- (*AssemblyData).LoadFCCSymbol @0x823E00 (AssemblyData.go:1715) — verbatim registration
- main.GenPreCompileAssembly @0x8967A0 (main.go:293) — seed-threshold filter, 3 map ranges
- ExportMessage2File @0x873900 (FileHelper.go:123); main.FCGCompiler @0x8986C0 (main.go:449);
  writeCompileEvent @0x861040 (FCCompileEvent.go:276) — the only WriteFile/Marshal sites; none touches the symbol file

## 7. Limitations

- REA/Ghidra worked (no fallback needed); Go pclntab names were used for
  search, then verified by decompilation. Ghidra-defined-string xrefs to
  Go rodata literals are incomplete, so the write-back conclusion rests
  on the combination of (a) exhaustive os.WriteFile/json.Marshal caller
  enumeration, (b) the single LEA-verified reference to the symbol path
  literal (flag default), and (c) absence of any *Symbol* writer in the
  pclntab name inventory. A write via an unenumerated API
  (e.g. os.Create+bufio, for which search_procedures found no procedure)
  cannot be 100% excluded statically; behaviourally, preserved
  editor/compilation copies in section 3 are consistent with no rewrite.
- The _r.VI constant (CustomTypeManager.__startTypeId initial value)
  was not located by name in the chunks searched; the 100000-range start
  is inferred from observed allocations (100000/100001) and FixScriptTypeIds
  bounds (d.VI..p, values not pinned).
- No live editor or compiler run was performed (per task constraints);
  HUD causality in section 4 is an inference from ID flow, not a runtime trace.
- The non-.real wrapper/shim binary was not examined.
