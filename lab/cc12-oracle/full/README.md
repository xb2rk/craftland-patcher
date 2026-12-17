# CC12 full · Reconstructed FCG lexer+parser (ANTLR Go)

Full reconstruction of the vendor FCG grammar from two ground truths:

- **Lexer**: converted from the JS oracle's lexer ATN
  (`atn2lexer.js` — modes, actions, per-rule NFA→regex). Includes the
  vendor ASI design: tokens that can end a statement switch to MODE1,
  where `WS_NLSEMI`/`COMMENT_NLSEMI`/`LINE_COMMENT_NLSEMI` are hidden
  and `EOS` (newline/semicolon, back to default) / `OTHER` (empty)
  terminate. Exact patterns for the number/string literal families
  were hand-forced where ATN conversion exploded (see
  `FORCE_PATTERNS`/`FALLBACK_PATTERNS` in the converter).
- **Parser**: transpiled rule-by-rule from the generated JS
  `FCGParser` methods (`js2g4.js` — adaptivePredict switches,
  do-while/for/pre-test loops, sync guards, token-set matches,
  left-recursion for `expression`/`aliasStmt`). The `expression`
  rule text is imported from the validated spike grammar
  (`../spike/FCGSpikeParser.g4`). `statementList` has one documented
  override (non-nullable form, see js2g4.js).

Validation (PVZ corpus copy, 291 files .fcg/.fcc/.fcgt):

- Lexer: token stream identical to JS oracle on all files
  (type/text/channel/line/start; 1,044,834 tokens).
- Parser: canonical parse trees identical to JS oracle on all files
  (291/291), 0 parse errors; 3 mutated error fixtures also match
  error counts and recovery trees.
- DigAPet corpus (245 files) is **not** present on this machine —
  equivalence there is pending (see PHASE0.md residuals).

## Regenerate

Prereqs: Node, Java, Go. Env `SYNTAX_JS` = path to the extension's
`dist/server_syntax.js`; `ORACLE_PATCHED_JS` = patched bundle made by
`../oracle-dump.js` loader logic (see `oracle-treehash.js` header
usage in repo root lab README of spike). ANTLR jar 4.9.3:
<https://www.antlr.org/download/antlr-4.9.3-complete.jar>.

```powershell
# Lexer .g4 from ATN, then Go lexer (tokens file must sit in cwd for parser gen)
node atn2lexer.js FCGLexer.g4 lexer-rules-report.txt
java -jar antlr-4.9.3-complete.jar -Dlanguage=Go -package fcgfull FCGLexer.g4
Move-Item -Force fcg_lexer.go lexer/fcg_lexer.go

# Parser .g4 from JS generated parser, then Go parser
node js2g4.js FCGParser.g4 ../spike/FCGSpikeParser.g4
java -jar antlr-4.9.3-complete.jar -Dlanguage=Go -package fcgfull -o gen FCGParser.g4

# Equivalence driver vs JS oracle tree hashes
node oracle-treehash.js <corpusAssetsDir> <out.tsv>
go build -o fulltest.exe .
.\fulltest.exe <corpusAssetsDir> <out.tsv>
```

`gen/closingbracket.go` is handwritten (mirrors vendor
`FCGParserBase.closingBracket`); ANTLR generation does not overwrite
it. Go ANTLR runtime is vendored via replace to
`../spike/third_party/antlr` (antlr4 4.9.3, BSD).

## CC12.8 index/delta/invalidate (shadow)

`index.go` builds a declaration index on the recovered parser trees
and classifies member-level deltas between two project copies:

```powershell
go build -o fulltest.exe .
.\fulltest.exe index <dir>                          # JSON index
.\fulltest.exe delta <prevDir> <newDir>             # classified changes
.\fulltest.exe invalidate <prevDir> <newDir>        # changes + affected files + reasons
go test . -run "TestIndex|TestDelta" -count=1 -v    # synthetic unit tests
$env:FC_TEST_INDEX_ROOT="<PVZ Assets copy>"; go test . -run TestIndexCorpusSanity -v
```

See `docs/architecture/cc12/CC128.md` for scope, measured results and
known limits. Shadow-only; wrapper routing is untouched.

## Driver env helpers (debugging, off by default):
`FULL_SNIPPET` parses one in-memory sourceFile and prints errors+tree;
`FULL_CANON_OUT=<dir>` writes canonical trees per file.

## Project generation corpus

Use this opt-in test with the reviewed compiler, its library bundle and the
project's matching EditorGen. It copies scripts and EditorGen to a temporary
directory, compiles with the stock compiler, then runs the same graph,
assembly, dependency and ID gate as `TestGenerationCorpus`.

```powershell
$env:FC_PHASE3_PROJECT_ROOT = 'D:\Craftland Projects\Bee-Swarm'
go test -v -count=1 -run '^TestGenerationProjectCorpus$' .
```

Set `FC_TEST_COMPILER`, `FC_TEST_BUILTIN_DIR` and
`FC_TEST_BUILTIN_SYMBOL` to the paired toolchain. The default EditorGen
directory is `Temp/UGCLanguage/editorGen` under the project root.
`FC_PHASE3_EDITORGEN` can point to the matching EditorGen of a source
snapshot. `FC_PHASE3_GAP_REPORT=1` prints mismatched dependency identities,
property wire operands and caller summaries. A stock compile failure precedes
the parity gate and should be investigated against the chosen inputs.
