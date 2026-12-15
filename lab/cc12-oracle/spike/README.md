# CC12 spike · ANTLR Go parser recovered from the JS generated parser

Phase 2 spike for the generic-frontend investment (see
`docs/architecture/cc12/PHASE0.md`). This is a **lab spike**, not the
vendor grammar and not production code: only the `expression` fragment
is reconstructed; `type_`, `statementList` and operand sub-forms
(`listV`/`tupleV`/`mapV`/`locStrV`) are stubs marked SPIKE.

## Result

Driver compares normalized operator shapes against the JS oracle on
80 real expressions extracted from `BigDecimal.fcg`:

```text
TOTAL 80 pass=80 parseErr=0 shapeMismatch=0
```

## Regenerate

Prereqs: Node, Java, Go, network (ANTLR jar download once).

```powershell
# 1. Grammar (token map in token-map.json, patterns in gen-grammar.js)
node gen-grammar.js                      # writes FCGSpikeLexer.g4 + FCGSpikeParser.g4

# 2. ANTLR 4.9.3 (https://www.antlr.org/download/antlr-4.9.3-complete.jar)
#    Lexer first (produces .tokens in cwd), then parser into gen/.
java -jar antlr-4.9.3-complete.jar -Dlanguage=Go -package fcgspike FCGSpikeLexer.g4
java -jar antlr-4.9.3-complete.jar -Dlanguage=Go -package fcgspike -o gen FCGSpikeParser.g4
Move-Item -Force fcgspike_lexer.go lexer/
Move-Item -Force FCGSpikeLexer.tokens .

# 3. Run the equivalence driver (fixtures.json: {text, shape} from the JS oracle)
go build -o spike.exe .
.\spike.exe fixtures.json
```

## Provenance

- Token numbers/literals: extracted from
  `craftlandstudio.ffugclanguage-1.11.1/dist/server_syntax.js`
  (sha256 `63727018…9f8`) — FCGParser statics + lexer vocabulary.
- Go ANTLR runtime: vendored from antlr/antlr4 tag 4.9.3
  (`third_party/antlr`, BSD — see `ANTLR-LICENSE.txt`); go.mod replace
  points at it. The vendor binary uses runtime commit `cd8f367`
  (CC12.3) — 4.9.3 is the paired release for the 4.9.3 tool.
- Fixture shapes: JS oracle (`../oracle-dump.js`) over
  `BigDecimal.fcg` from the PVZ corpus, normalized by operator
  precedence structure only (primary internals collapse to atoms).
