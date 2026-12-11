> **Historical snapshot** — tài liệu tại thời điểm ghi, không còn được cập nhật. Đường dẫn trong nội dung có thể đã cũ; xem docs/README.md để tới tài liệu hiện hành.

# Ghidra findings - fccompile_external.real.exe (2026-12-11)

Method:
- Ghidra 12.2 headless (D:/Program Files/ghidra_12.2_PUBLIC/support/analyzeHeadless.bat),
  JDK 25. REA provider still rejects installs below 12.2 and picks the older
  sibling install; direct headless use bypasses that gate. The 12.1.4 folder was
  renamed to x_ghidra_12.1.4_PUBLIC (reversible) while testing discovery.
- Auto-analysis completed (231s). Exported pseudocode for 32 functions matching
  GenPreCompileAssembly, ExportMessage2File, ExportCodeFile, BuildIdentifierCache,
  FCGCompiler, TopologicalSort, CompileSchedule, Regist into a scratch
  functions.c (162KB, not committed; regenerate with the ExportFunctions script).

Findings:
1. No REGISTERATION string anywhere in the decompiled target functions.
   The registration suffix is not derived inside the compiler; it arrives as
   part of editor-generated graph definitions and is treated as opaque data.
   Any suffix-derivation reverse engineering belongs to the editor JS minting
   code (gfile/graph ID generation in editorview/GD chunks), not this binary.
2. Nondeterminism is structural: GenPreCompileAssembly (1131 lines of
   pseudocode) contains 3 runtime.mapiterinit loops; BuildIdentifierCache has
   2; _TopologicalSort has 2 plus one sort call. ID allocation order therefore
   varies per generation by design; no environment setting can fix that.
3. ExportMessage2File / ExportCodeFile are small (118 / 64 lines) with no
   hash or map-iteration logic - consistent with the metadata finding that
   outputs are written unconditionally every run.
4. No new optimisation lever was found inside the compiler: single-threaded
   execution (0 newproc from project packages, confirmed statically and by the
   GOMAXPROCS bench), repeated parse phases are architectural.
   The wrapper incremental path remains the correct optimisation layer.
