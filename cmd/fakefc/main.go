// fake-compiler: deterministic stand-in for fccompile_external.real.exe.
//
// Mimics the real compiler CLI (-i/-o/-e/-s/-g/-bnd/-d) closely enough for
// wrapper v2 tests: reads .fcg sources from -i, writes compiled/ blobs +
// ScriptManifest.json and editorGen/ (EditorGenLib.fcc + EditorGenSymbol.json).
// All nondeterminism/failure modes are env-driven (FAKE_*; FCC_FAKE_* accepted
// as fallback prefix). See README.md for the full matrix.
package main

import (
	crand "crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	mrand "math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const regIDPrefix = "EDITOR_GEN_RESOURCE_REGISTERATION_ID"
const fakeVersion = "1.13.1-fake"
const usageText = "Usage: fccompile_external.real.exe -i <in> -o <out> -e <editorGen> -s <symbol> -g -bnd <boundary> [-d]\n"

func main() { os.Exit(run()) }

// ---------- env config ----------

type fakeConfig struct {
	mode          string // ok | stream-error-once | fail | slow
	rawMode       string
	syntaxStyle   bool // fail mode: emit a syntax-error style message
	symbolMode    string
	modeValid     bool
	symbolValid   bool
	logPath       string
	statePath     string
	sessionSuffix string // raw FAKE_SESSION_SUFFIX value
	symbolDelayMS int64
	sleepMS       int64
	warnTokens    []string
	exitCode      int
	exitSet       bool
	idDrift       bool
	driftSeed     int64 // effective seed, valid only when idDrift
	scPoison      bool  // FAKE_SC_POISON: inject a sentinel literal into StringCollection.json
	logicTypes    int   // FAKE_LOGIC_TYPES: unnamed logic types (IDs >= 100000) emitted per graph, generation-local allocation
	shuffle       bool  // FAKE_SHUFFLE: shuffle VarDef order per graph (map-iteration nondeterminism stand-in)
	appendNamed   int   // FAKE_APPEND_NAMED: extra VarDefs with the stable named TypeID 5 (appended-member stand-in for M2 tests)
	renameAppend  bool  // FAKE_RENAME_APPEND: appended VarDefs carry renamed%d names (rename-edit stand-in; IDs unchanged)
}

// envVal reads FAKE_<name>, falling back to FCC_FAKE_<name> (design-doc prefix).
func envVal(name string) string {
	if v, ok := os.LookupEnv("FAKE_" + name); ok {
		return v
	}
	return os.Getenv("FCC_FAKE_" + name)
}

func envInt(name string) (int64, bool) {
	s := strings.TrimSpace(envVal(name))
	if s == "" {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

func parseDriftSeed(raw string) int64 {
	raw = strings.TrimSpace(raw)
	if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return n
	}
	// Non-numeric seeds are hashed so any string is a usable seed.
	sum := sha256.Sum256([]byte(raw))
	return int64(binary.BigEndian.Uint64(sum[:8]))
}

func freshDriftSeed() int64 {
	var b [8]byte
	if _, err := crand.Read(b[:]); err != nil {
		sum := sha256.Sum256([]byte(fmt.Sprintf("%d-%d", time.Now().UnixNano(), os.Getpid())))
		return int64(binary.BigEndian.Uint64(sum[:8]) & uint64(1<<63-1))
	}
	return int64(binary.BigEndian.Uint64(b[:]) & uint64(1<<63-1))
}

func loadConfig() fakeConfig {
	cfg := fakeConfig{mode: "ok", rawMode: "ok", symbolMode: "good", modeValid: true, symbolValid: true}
	raw := strings.ToLower(strings.TrimSpace(envVal("MODE")))
	if raw != "" {
		cfg.rawMode = raw
	}
	switch raw {
	case "", "ok":
		cfg.mode = "ok"
	case "stream-error-once", "stream-error": // alias accepted
		cfg.mode = "stream-error-once"
	case "fail":
		cfg.mode = "fail"
	case "syntax-error": // alias of fail with syntax-style stderr
		cfg.mode = "fail"
		cfg.syntaxStyle = true
	case "slow":
		cfg.mode = "slow"
	default:
		cfg.modeValid = false
	}
	sym := strings.ToLower(strings.TrimSpace(envVal("SYMBOL_MODE")))
	if sym != "" {
		cfg.symbolMode = sym
	}
	switch cfg.symbolMode {
	case "good", "missing", "truncated", "empty-eres":
	default:
		cfg.symbolValid = false
	}
	cfg.logPath = envVal("LOG")
	cfg.sessionSuffix = envVal("SESSION_SUFFIX")
	if v, ok := envInt("SYMBOL_DELAY_MS"); ok {
		cfg.symbolDelayMS = v
	}
	if v, ok := envInt("SLEEP_MS"); ok {
		cfg.sleepMS = v
	} else if cfg.mode == "slow" {
		if v, ok := envInt("SLOW_MS"); ok {
			cfg.sleepMS = v
		} else {
			cfg.sleepMS = 2000
		}
	}
	if v, ok := envInt("EXIT"); ok {
		cfg.exitCode = int(v)
		cfg.exitSet = true
	}
	cfg.statePath = envVal("STATE")
	if cfg.statePath == "" {
		exe, err := os.Executable()
		dir := "."
		if err == nil {
			dir = filepath.Dir(exe)
		}
		cfg.statePath = filepath.Join(dir, "fakecompiler-state.json")
	}
	switch strings.ToLower(strings.TrimSpace(envVal("ID_DRIFT"))) {
	case "1", "true", "yes", "on":
		cfg.idDrift = true
	}
	switch strings.ToLower(strings.TrimSpace(envVal("SC_POISON"))) {
	case "1", "true", "yes", "on":
		cfg.scPoison = true
	}
	if n, ok := envInt("LOGIC_TYPES"); ok && n > 0 {
		cfg.logicTypes = int(n)
	}
	if n, ok := envInt("APPEND_NAMED"); ok && n > 0 {
		cfg.appendNamed = int(n)
	}
	switch strings.ToLower(strings.TrimSpace(envVal("RENAME_APPEND"))) {
	case "1", "true", "yes", "on":
		cfg.renameAppend = true
	}
	switch strings.ToLower(strings.TrimSpace(envVal("SHUFFLE"))) {
	case "1", "true", "yes", "on":
		cfg.shuffle = true
	}
	if cfg.idDrift {
		if rawSeed := strings.TrimSpace(envVal("DRIFT_SEED")); rawSeed != "" {
			cfg.driftSeed = parseDriftSeed(rawSeed)
		} else {
			cfg.driftSeed = freshDriftSeed()
		}
	}
	warnRaw := envVal("WARN_FILES")
	if warnRaw != "" {
		for _, tok := range strings.FieldsFunc(warnRaw, func(r rune) bool { return r == ';' || r == ',' }) {
			if t := strings.TrimSpace(tok); t != "" {
				cfg.warnTokens = append(cfg.warnTokens, t)
			}
		}
	}
	return cfg
}

// ---------- invocation log + state ----------

type fakeState struct {
	StreamErrorsSeen int `json:"streamErrorsSeen"`
	Invocations      int `json:"invocations"`
}

func loadState(path string) fakeState {
	var s fakeState
	b, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	_ = json.Unmarshal(b, &s)
	return s
}

func saveState(path string, s fakeState) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0o755)
	}
	b, err := json.Marshal(s)
	if err == nil {
		_ = os.WriteFile(path, b, 0o644)
	}
}

func appendLog(cfg fakeConfig, args []string, cwd, suffix string, exit int) {
	if cfg.logPath == "" {
		return
	}
	sum := sha256.Sum256([]byte(strings.Join(args, "\x00")))
	rec := map[string]any{
		"ts":            time.Now().UTC().Format(time.RFC3339Nano),
		"args":          args,
		"argsHash":      hex.EncodeToString(sum[:]),
		"cwd":           cwd,
		"mode":          cfg.rawMode,
		"symbolMode":    cfg.symbolMode,
		"sessionSuffix": suffix,
		"idDrift":       cfg.idDrift,
		"exit":          exit,
	}
	if cfg.idDrift {
		rec["driftSeed"] = cfg.driftSeed
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return
	}
	if dir := filepath.Dir(cfg.logPath); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0o755)
	}
	f, err := os.OpenFile(cfg.logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return // log failure must never fail a compile
	}
	_, _ = f.Write(append(b, '\n'))
	_ = f.Close()
}

// ---------- CLI parsing ----------

type cli struct {
	vals map[string]string
	has  map[string]bool
}

// parseArgs returns ("", cli, "") normally, or an action "version"/"help",
// or an error message.
func parseArgs(args []string) (string, cli, string) {
	out := cli{vals: map[string]string{}, has: map[string]bool{}}
	valueFlags := map[string]bool{"-i": true, "-o": true, "-e": true, "-s": true, "-bnd": true, "-agent": true, "-session": true, "-elog": true}
	boolFlags := map[string]bool{"-d": true, "-g": true, "-k": true, "-m": true, "-beta": true, "-c": true}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "-h", "--help", "-help":
			return "help", out, ""
		case "-ver", "-version", "--version":
			return "version", out, ""
		}
		if strings.HasPrefix(a, "-") && strings.Contains(a, "=") {
			eq := strings.Index(a, "=")
			if fname := a[:eq]; valueFlags[fname] {
				out.vals[fname] = a[eq+1:]
				out.has[fname] = true
				continue
			}
		}
		if valueFlags[a] {
			if i+1 >= len(args) {
				return "", out, "missing value for " + a
			}
			out.vals[a] = args[i+1]
			out.has[a] = true
			i++
			continue
		}
		if boolFlags[a] {
			out.has[a] = true
			continue
		}
		if strings.HasPrefix(a, "-") {
			return "", out, "unknown flag: " + a
		}
		return "", out, "unexpected argument: " + a
	}
	return "", out, ""
}

func resolvePath(cwd, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(cwd, filepath.FromSlash(p))
}

func run() int {
	args := os.Args[1:]
	cwd, _ := os.Getwd()
	cfg := loadConfig()
	suffixUsed := ""
	state := loadState(cfg.statePath)
	stateTouched := false
	finish := func(code int) int {
		if stateTouched {
			saveState(cfg.statePath, state)
		}
		appendLog(cfg, args, cwd, suffixUsed, code)
		return code
	}

	action, parsed, perr := parseArgs(args)
	switch action {
	case "version":
		fmt.Fprintln(os.Stdout, fakeVersion)
		return finish(0)
	case "help":
		fmt.Fprint(os.Stderr, usageText)
		return finish(1)
	}
	if perr != "" {
		fmt.Fprintln(os.Stderr, "fake-compiler: "+perr)
		return finish(1)
	}
	for _, f := range []string{"-i", "-o", "-e", "-s"} {
		if parsed.vals[f] == "" {
			fmt.Fprintln(os.Stderr, "fake-compiler: missing required flag "+f)
			fmt.Fprint(os.Stderr, usageText)
			return finish(1)
		}
	}
	if !cfg.modeValid {
		fmt.Fprintf(os.Stderr, "fake-compiler: unknown FAKE_MODE=%q\n", cfg.rawMode)
		return finish(2)
	}
	if !cfg.symbolValid {
		fmt.Fprintf(os.Stderr, "fake-compiler: unknown FAKE_SYMBOL_MODE=%q\n", cfg.symbolMode)
		return finish(2)
	}

	state.Invocations++
	stateTouched = true
	if cfg.mode == "stream-error-once" && state.StreamErrorsSeen >= 1 {
		cfg.mode = "ok" // already failed once for this state file
	}
	if cfg.mode == "stream-error-once" {
		state.StreamErrorsSeen++
		fmt.Fprintln(os.Stderr, "new file stream error: fake stream failure (FAKE_MODE=stream-error-once)")
		return finish(1)
	}
	if cfg.sleepMS > 0 {
		time.Sleep(time.Duration(cfg.sleepMS) * time.Millisecond)
	}

	outAbs := resolvePath(cwd, parsed.vals["-o"])
	egenAbs := resolvePath(cwd, parsed.vals["-e"])
	symbolAbs := resolvePath(cwd, parsed.vals["-s"])
	if info, err := os.Stat(symbolAbs); err == nil && info.IsDir() {
		symbolAbs = filepath.Join(symbolAbs, "EditorGenSymbol.json")
	}
	egenSymbolAbs := filepath.Join(egenAbs, "EditorGenSymbol.json")

	incoming, _ := os.ReadFile(symbolAbs)
	if len(incoming) == 0 && symbolAbs != egenSymbolAbs {
		incoming, _ = os.ReadFile(egenSymbolAbs)
	}
	suffixUsed = resolveSuffix(cfg, incoming)
	regID := regIDPrefix + suffixUsed

	sources := discover(cwd, parsed.vals["-i"], map[string]bool{".fcg": true})
	contracts := discover(cwd, parsed.vals["-i"], map[string]bool{".fcc": true, ".fcgt": true})

	if cfg.mode == "fail" {
		if cfg.syntaxStyle && len(sources) > 0 {
			fmt.Fprintf(os.Stderr, "error: %s: fake syntax error\n", sources[0].display)
		} else if cfg.syntaxStyle {
			fmt.Fprintln(os.Stderr, "error: fake syntax error")
		} else {
			fmt.Fprintln(os.Stderr, "error: fake compile failed (FAKE_MODE=fail)")
		}
		code := 1
		if cfg.exitSet {
			code = cfg.exitCode
		}
		return finish(code)
	}

	emitWarnings(cfg, sources)

	if err := os.MkdirAll(outAbs, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "fake-compiler: cannot create output dir: %v\n", err)
		return finish(1)
	}
	if err := os.MkdirAll(egenAbs, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "fake-compiler: cannot create editorGen dir: %v\n", err)
		return finish(1)
	}
	clearCompiledIfOurs(outAbs)

	// GIDs are a stable function of the display path only.
	gidByRel := map[string]string{}
	graphID2Path := map[string]any{}
	for _, sf := range sources {
		gid := blobToken(sf.display)
		gidByRel[sf.relSlash] = gid
		gidByRel[sf.display] = gid
		graphID2Path[gid] = sf.display
	}
	scriptDepend := map[string]any{}
	for _, sf := range sources {
		gid := gidByRel[sf.relSlash]
		seenGid := map[string]bool{}
		var depGids []string
		for _, cand := range parseImports(sf) {
			if dg, ok := gidByRel[cand]; ok && !seenGid[dg] {
				seenGid[dg] = true
				depGids = append(depGids, dg)
			}
		}
		sort.Strings(depGids)
		depArr := make([]any, 0, len(depGids))
		for _, g := range depGids {
			depArr = append(depArr, g)
		}
		scriptDepend[gid] = map[string]any{
			"Scripts":          depArr,
			"ComponentItems":   []any{},
			"EnumItems":        []any{},
			"EventItems":       []any{},
			"PartialPropItems": map[string]any{},
			"FullPropItems":    map[string]any{},
		}
	}

	failWrite := func(err error) int {
		fmt.Fprintf(os.Stderr, "fake-compiler: write failed: %v\n", err)
		return finish(1)
	}
	// One generation offset + shuffle RNG per invocation (see
	// freshGenOffset): stub and shard spawns are separate fake
	// processes, so their unnamed logic-type IDs differ exactly
	// like genuine compiler generations.
	genOffset := freshGenOffset()
	var shuffleRNG *mrand.Rand
	if cfg.shuffle {
		var seedBytes [8]byte
		if _, err := crand.Read(seedBytes[:]); err == nil {
			shuffleRNG = mrand.New(mrand.NewSource(int64(binary.BigEndian.Uint64(seedBytes[:]))))
		} else {
			shuffleRNG = mrand.New(mrand.NewSource(int64(os.Getpid())))
		}
	}
	for _, sf := range sources {
		if err := writeFile(filepath.Join(outAbs, blobToken(sf.display)), graphBlobEx(sf, regID, cfg.logicTypes, genOffset, shuffleRNG, cfg.appendNamed, cfg.renameAppend)); err != nil {
			return failWrite(err)
		}
	}
	if len(contracts) > 0 {
		for _, c := range contracts {
			if err := writeFile(filepath.Join(outAbs, blobToken(c.display)+".fccb"), assemblyBlob(c.display, regID)); err != nil {
				return failWrite(err)
			}
		}
	} else {
		if err := writeFile(filepath.Join(outAbs, blobToken("./FakeAssembly")+".fccb"), assemblyBlob("./FakeAssembly", regID)); err != nil {
			return failWrite(err)
		}
	}

	manifest := map[string]any{
		"GraphID2Path":        graphID2Path,
		"ScriptDepend":        scriptDepend,
		"ModuleDepend":        []any{},
		"ForceExportScripts":  map[string]any{},
		"ElementEnumValueIDs": map[string]any{},
	}
	mb, _ := json.MarshalIndent(manifest, "", "  ")
	mb = append(mb, '\n')
	if err := writeFile(filepath.Join(outAbs, "ScriptManifest.json"), mb); err != nil {
		return failWrite(err)
	}

	// StringCollection.json: sorted unique double-quoted literals from
	// contracts only. Iso/stub compiles see a source subset but the same
	// contracts, so this stays byte-identical across contexts (the wrapper's
	// fallback-stringcollection gate compares iso vs prev generation).
	litSet := map[string]bool{}
	for _, sf := range contracts {
		for _, m := range stringLitRe.FindAllSubmatch(sf.content, -1) {
			if len(m) > 1 && len(m[1]) > 0 {
				litSet[string(m[1])] = true
			}
		}
	}
	if cfg.scPoison {
		litSet["__fake_sc_poison__"] = true
	}
	lits := make([]any, 0, len(litSet))
	for s := range litSet {
		lits = append(lits, s)
	}
	sort.Slice(lits, func(i, j int) bool { return lits[i].(string) < lits[j].(string) })
	sb, _ := json.MarshalIndent(map[string]any{"strings": lits}, "", "  ")
	sb = append(sb, '\n')
	if err := writeFile(filepath.Join(outAbs, "StringCollection.json"), sb); err != nil {
		return failWrite(err)
	}

	// EditorGenLib.fcc: deterministic placeholder stream (content hash).
	libHash := sha256.New()
	fmt.Fprintf(libHash, "reg:%s\n", regID)
	for _, sf := range sources {
		fmt.Fprintf(libHash, "fcg:%s:%x\n", sf.relSlash, sha256.Sum256(sf.content))
	}
	for _, c := range contracts {
		fmt.Fprintf(libHash, "contract:%s:%x\n", c.relSlash, sha256.Sum256(c.content))
	}
	libContent := []byte("FAKE-EDITORGENLIB\n" + hex.EncodeToString(libHash.Sum(nil)) + "\n")
	if err := writeFile(filepath.Join(egenAbs, "EditorGenLib.fcc"), libContent); err != nil {
		return failWrite(err)
	}

	if cfg.symbolDelayMS > 0 {
		time.Sleep(time.Duration(cfg.symbolDelayMS) * time.Millisecond)
	}
	symbolPaths := []string{egenSymbolAbs}
	if symbolAbs != egenSymbolAbs {
		symbolPaths = append(symbolPaths, symbolAbs)
	}
	if cfg.symbolMode == "missing" {
		for _, p := range symbolPaths {
			_ = os.Remove(p)
		}
	} else {
		symBytes := buildSymbolBytes(incoming, suffixUsed, cfg.symbolMode, cfg.idDrift, cfg.driftSeed)
		for _, p := range symbolPaths {
			if err := writeFile(p, symBytes); err != nil {
				return failWrite(err)
			}
		}
	}
	return finish(0)
}
