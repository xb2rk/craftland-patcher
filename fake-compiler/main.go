// fake-compiler: deterministic stand-in for fccompile_external.real.exe.
//
// Mimics the real compiler CLI (-i/-o/-e/-s/-g/-bnd/-d) closely enough for
// wrapper v2 tests: reads .fcg sources from -i, writes compiled/ blobs +
// ScriptManifest.json and editorGen/ (EditorGenLib.fcc + EditorGenSymbol.json).
// All nondeterminism/failure modes are env-driven (FAKE_*; FCC_FAKE_* accepted
// as fallback prefix). See README.md for the full matrix.
package main

import (
	"bytes"
	crand "crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	mrand "math/rand"
	"os"
	"path/filepath"
	"regexp"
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

// ---------- registration suffix ----------

func isSuffixByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-'
}

func suffixFromSymbol(data []byte) string {
	i := bytes.Index(data, []byte(regIDPrefix))
	if i < 0 {
		return ""
	}
	rest := data[i+len(regIDPrefix):]
	j := 0
	for j < len(rest) && isSuffixByte(rest[j]) {
		j++
	}
	return string(rest[:j])
}

// mintSuffix returns a random 9-char base36 suffix, like the editor's
// Math.random().toString(36).substr(2,9) but fixed length 9.
func mintSuffix() string {
	const digits = "0123456789abcdefghijklmnopqrstuvwxyz"
	out := make([]byte, 9)
	for i := range out {
		for {
			var b [1]byte
			if _, err := crand.Read(b[:]); err != nil {
				// Fallback: derive from time+pid (still 9 base36 chars).
				h := sha256.Sum256([]byte(fmt.Sprintf("%d-%d-%d", time.Now().UnixNano(), os.Getpid(), i)))
				out[i] = digits[int(h[0])%len(digits)]
				break
			}
			if b[0] < 252 { // rejection sampling: 252 = 36*7
				out[i] = digits[int(b[0])%36]
				break
			}
		}
	}
	return string(out)
}

// resolveSuffix: env override wins (literal "random" forces a fresh mint);
// otherwise preserve the incoming suffix (real compiler behaviour);
// otherwise mint.
func resolveSuffix(cfg fakeConfig, incoming []byte) string {
	if cfg.sessionSuffix == "random" {
		return mintSuffix()
	}
	if cfg.sessionSuffix != "" {
		return cfg.sessionSuffix
	}
	if s := suffixFromSymbol(incoming); s != "" {
		return s
	}
	return mintSuffix()
}

// replaceSuffixRuns rewrites the [A-Za-z0-9_-] run after every registration
// prefix occurrence to suffix (one pass over the original bytes).
func replaceSuffixRuns(b []byte, suffix string) []byte {
	prefix := []byte(regIDPrefix)
	var out []byte
	i := 0
	for i < len(b) {
		idx := bytes.Index(b[i:], prefix)
		if idx < 0 {
			out = append(out, b[i:]...)
			break
		}
		start := i + idx
		out = append(out, b[i:start+len(prefix)]...)
		out = append(out, suffix...)
		j := start + len(prefix)
		for j < len(b) && isSuffixByte(b[j]) {
			j++
		}
		i = j
	}
	return out
}

// ---------- EditorGenSymbol.json construction ----------

func parseSymbolObject(data []byte) map[string]any {
	if len(data) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil
	}
	m, _ := v.(map[string]any)
	return m
}

func synthSymbol(suffix string) map[string]any {
	num := func(s string) json.Number { return json.Number(s) }
	return map[string]any{
		"NameSpace": map[string]any{"Name": "ns", "ID": num("0"), "UIDSeed": num("100010")},
		"FileSpaces": []any{
			map[string]any{
				"Path": "EditorGenLib.fcc",
				"Symbol": map[string]any{
					"Components": []any{map[string]any{"ID": num("14"), "Name": "FakeComp", "Props": []any{map[string]any{"ID": num("100008"), "Name": "Arg0"}}}},
					"Enums":      []any{map[string]any{"ID": num("-5"), "Name": "EResKey", "Items": []any{map[string]any{"Name": "Res0", "Value": "fake-res-0"}}}},
					"Events":     []any{map[string]any{"ID": num("100007"), "Name": "OnFake"}},
					"Graphs":     []any{map[string]any{"ID": regIDPrefix + suffix, "Name": "Res", "Props": []any{map[string]any{"ID": "EDITOR_GEN_Resourceui", "Name": "UI"}}}},
				},
			},
		},
	}
}

// ensureSymbolSection returns FileSpaces[0].Symbol, creating it if needed.
func ensureSymbolSection(root map[string]any) map[string]any {
	fss, ok := root["FileSpaces"].([]any)
	if !ok || len(fss) == 0 {
		first := map[string]any{"Path": "EditorGenLib.fcc", "Symbol": map[string]any{}}
		root["FileSpaces"] = []any{first}
		return first["Symbol"].(map[string]any)
	}
	first, ok := fss[0].(map[string]any)
	if !ok {
		first = map[string]any{"Path": "EditorGenLib.fcc", "Symbol": map[string]any{}}
		fss[0] = first
		root["FileSpaces"] = fss
	}
	sym, ok := first["Symbol"].(map[string]any)
	if !ok {
		sym = map[string]any{}
		first["Symbol"] = sym
	}
	return sym
}

func injectRegistration(root map[string]any, suffix string) {
	sym := ensureSymbolSection(root)
	graphs, _ := sym["Graphs"].([]any)
	graphs = append(graphs, map[string]any{
		"ID":    regIDPrefix + suffix,
		"Name":  "Res",
		"Props": []any{map[string]any{"ID": "EDITOR_GEN_Resourceui", "Name": "UI"}},
	})
	sym["Graphs"] = graphs
}

func walkMaps(v any, fn func(map[string]any)) {
	switch t := v.(type) {
	case map[string]any:
		fn(t)
		for _, val := range t {
			walkMaps(val, fn)
		}
	case []any:
		for _, e := range t {
			walkMaps(e, fn)
		}
	}
}

// eresItems returns the Items of an ERes* group object, if m is one.
func eresItems(m map[string]any) ([]any, bool) {
	name, ok := m["Name"].(string)
	if !ok || !strings.HasPrefix(name, "ERes") {
		return nil, false
	}
	items, ok := m["Items"].([]any)
	return items, ok
}

// repairERes mirrors wrapper symbolBad: an ERes group with items but no
// valued Value is bad; give the first item a value.
func repairERes(root map[string]any) {
	walkMaps(root, func(m map[string]any) {
		items, ok := eresItems(m)
		if !ok || len(items) == 0 {
			return
		}
		allEmpty := true
		for _, it := range items {
			if im, ok2 := it.(map[string]any); ok2 {
				if v, ok3 := im["Value"]; ok3 && v != nil {
					if sv, isStr := v.(string); !isStr || sv != "" {
						allEmpty = false
					}
				}
			}
		}
		if allEmpty {
			if im, ok2 := items[0].(map[string]any); ok2 {
				im["Value"] = "fake-res-0"
			}
		}
	})
}

func emptyERes(root map[string]any) {
	foundItem := false
	walkMaps(root, func(m map[string]any) {
		items, ok := eresItems(m)
		if !ok {
			return
		}
		for _, it := range items {
			if im, ok2 := it.(map[string]any); ok2 {
				im["Value"] = ""
				foundItem = true
			}
		}
	})
	if !foundItem {
		sym := ensureSymbolSection(root)
		enums, _ := sym["Enums"].([]any)
		enums = append(enums, map[string]any{
			"Name":  "EResKey",
			"Items": []any{map[string]any{"Name": "Res0", "Value": ""}},
		})
		sym["Enums"] = enums
	}
}

// ---------- ID drift (FAKE_ID_DRIFT) ----------

func numericIDValue(v any) (int64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	if i, err := n.Int64(); err == nil {
		return i, true
	}
	f, err := n.Float64()
	if err != nil {
		return 0, false
	}
	return int64(f), true
}

func collectMemberIDSlots(v any, slots *[]map[string]any) {
	switch t := v.(type) {
	case map[string]any:
		if _, ok := numericIDValue(t["ID"]); ok {
			*slots = append(*slots, t)
		}
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			collectMemberIDSlots(t[k], slots)
		}
	case []any:
		for _, e := range t {
			collectMemberIDSlots(e, slots)
		}
	}
}

// collectIDSlots returns every map carrying a numeric "ID" in the
// Components/Events/Enums/Graphs sections (entry IDs and, recursively,
// member IDs), in deterministic traversal order: sections in the fixed
// order below (remaining section keys sorted), entries in array order,
// members via sorted keys. String IDs (e.g. the registration graph ID)
// are not numeric and are skipped, as is NameSpace.
func collectIDSlots(root map[string]any) []map[string]any {
	var slots []map[string]any
	fss, _ := root["FileSpaces"].([]any)
	for _, fsRaw := range fss {
		fs, _ := fsRaw.(map[string]any)
		if fs == nil {
			continue
		}
		sym, _ := fs["Symbol"].(map[string]any)
		if sym == nil {
			continue
		}
		sections := []string{"Components", "Events", "Enums", "Graphs"}
		seen := map[string]bool{"Components": true, "Events": true, "Enums": true, "Graphs": true}
		var extra []string
		for k := range sym {
			if !seen[k] {
				extra = append(extra, k)
			}
		}
		sort.Strings(extra)
		for _, sec := range append(sections, extra...) {
			entries, _ := sym[sec].([]any)
			for _, eRaw := range entries {
				entry, _ := eRaw.(map[string]any)
				if entry == nil {
					continue
				}
				if _, ok := numericIDValue(entry["ID"]); ok {
					slots = append(slots, entry)
				}
				// Members: walk the entry's other fields (not "ID" itself).
				keys := make([]string, 0, len(entry))
				for k := range entry {
					if k != "ID" {
						keys = append(keys, k)
					}
				}
				sort.Strings(keys)
				for _, k := range keys {
					collectMemberIDSlots(entry[k], &slots)
				}
			}
		}
	}
	return slots
}

// applyIDDrift permutes the numeric ID values among the slots collected by
// collectIDSlots: the multiset of values is sorted, shuffled with a RNG
// seeded by seed, and reassigned in slot order. Canonicalising via the
// sorted pool makes the result a pure function of (seed, semantic slot
// order, ID multiset): the same seed over the same semantics reproduces
// the same assignment regardless of the incoming IDs, and different
// seeds permute differently. Names/members are untouched.
func applyIDDrift(root map[string]any, seed int64) {
	slots := collectIDSlots(root)
	if len(slots) < 2 {
		return
	}
	pool := make([]int64, len(slots))
	for i, s := range slots {
		v, _ := numericIDValue(s["ID"])
		pool[i] = v
	}
	sort.Slice(pool, func(i, j int) bool { return pool[i] < pool[j] })
	rng := mrand.New(mrand.NewSource(seed))
	rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	for i, s := range slots {
		s["ID"] = json.Number(strconv.FormatInt(pool[i], 10))
	}
}

// buildSymbolBytes re-marshals the incoming symbol (sorted keys = "compiler
// order") with the resolved suffix and the requested symbol mode applied.
func buildSymbolBytes(incoming []byte, suffix, symbolMode string, idDrift bool, driftSeed int64) []byte {
	root := parseSymbolObject(incoming)
	if root == nil {
		root = synthSymbol(suffix)
	}
	if _, ok := root["NameSpace"]; !ok {
		root["NameSpace"] = map[string]any{"Name": "ns", "ID": json.Number("0"), "UIDSeed": json.Number("100010")}
	}
	if b, err := json.Marshal(root); err == nil && !bytes.Contains(b, []byte(regIDPrefix)) {
		injectRegistration(root, suffix)
	}
	if symbolMode == "empty-eres" {
		emptyERes(root)
	} else {
		repairERes(root)
	}
	if idDrift {
		applyIDDrift(root, driftSeed)
	}
	b, err := json.Marshal(root)
	if err != nil {
		b, _ = json.Marshal(synthSymbol(suffix))
	}
	b = append(replaceSuffixRuns(b, suffix), '\n')
	if symbolMode == "truncated" {
		return b[:len(b)/2]
	}
	return b
}

// ---------- source discovery ----------

type sourceFile struct {
	abs      string
	relSlash string // path relative to cwd, slash-separated
	display  string // "./" + relSlash
	content  []byte
}

func discover(cwd, inDirsRaw string, exts map[string]bool) []sourceFile {
	seen := map[string]bool{}
	var out []sourceFile
	for _, d := range strings.Split(inDirsRaw, ";") {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		root := resolvePath(cwd, d)
		_ = filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return nil
			}
			if !exts[strings.ToLower(filepath.Ext(e.Name()))] {
				return nil
			}
			absClean := filepath.Clean(p)
			if seen[absClean] {
				return nil
			}
			seen[absClean] = true
			rel := relSlash(cwd, absClean)
			content, rerr := os.ReadFile(absClean)
			if rerr != nil {
				content = nil
			}
			out = append(out, sourceFile{abs: absClean, relSlash: rel, display: "./" + rel, content: content})
			return nil
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].relSlash != out[j].relSlash {
			return out[i].relSlash < out[j].relSlash
		}
		return out[i].abs < out[j].abs
	})
	return out
}

func relSlash(cwd, abs string) string {
	rel, err := filepath.Rel(cwd, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.Base(abs) // outside cwd: basename fallback (documented limitation)
	}
	return filepath.ToSlash(rel)
}

var graphNameRe = regexp.MustCompile(`(?m)^[ \t]*graph[ \t]+([A-Za-z0-9_]+)`)
var stringLitRe = regexp.MustCompile(`"([^"\\]*)"`)

func graphName(sf sourceFile) string {
	if m := graphNameRe.FindSubmatch(sf.content); m != nil {
		return string(m[1])
	}
	base := filepath.Base(sf.relSlash)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// parseImports resolves import "..." lines relative to the importing file.
// Line comments (//) are stripped naively; block comments are not (limitation).
func parseImports(sf sourceFile) []string {
	dir := ""
	if i := strings.LastIndex(sf.relSlash, "/"); i >= 0 {
		dir = sf.relSlash[:i]
	}
	var out []string
	for _, line := range strings.Split(string(sf.content), "\n") {
		if idx := strings.Index(line, "//"); idx >= 0 {
			line = line[:idx]
		}
		t := strings.TrimLeft(line, " \t\r")
		if !strings.HasPrefix(t, "import") {
			continue
		}
		rest := t[len("import"):]
		if rest != "" && rest[0] != ' ' && rest[0] != '\t' && rest[0] != '"' {
			continue
		}
		q1 := strings.IndexByte(rest, '"')
		if q1 < 0 {
			continue
		}
		rel2 := rest[q1+1:]
		q2 := strings.IndexByte(rel2, '"')
		if q2 < 0 {
			continue
		}
		imp := rel2[:q2]
		cand := imp
		if dir != "" {
			cand = dir + "/" + imp
		}
		var parts []string
		for _, seg := range strings.Split(cand, "/") {
			if seg == "." || seg == "" {
				continue
			}
			if seg == ".." {
				if len(parts) > 0 {
					parts = parts[:len(parts)-1]
				}
				continue
			}
			parts = append(parts, seg)
		}
		if n := strings.Join(parts, "/"); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// ---------- blob naming ----------

// blobToken returns the StdEncoding base64 token for display ("./Assets/...")
// with a short alphanumeric prefix, chosen so the token contains no '/'
// (NTFS-unsafe). wrapper findBlobKind decodes it and anchors on "./".
// Falls back to '/'->'_' sanitisation if no candidate avoids '/' (see README).
func blobToken(display string) string {
	for n := 0; n < 512; n++ {
		prefix := fmt.Sprintf("FK%04d", n) + strings.Repeat("0", n%3)
		enc := base64.StdEncoding.EncodeToString([]byte(prefix + display))
		if !strings.Contains(enc, "/") {
			return enc
		}
	}
	return strings.ReplaceAll(base64.StdEncoding.EncodeToString([]byte("FK"+display)), "/", "_")
}

// ---------- blob builders ----------

func graphBlob(sf sourceFile, regID string) []byte {
	sum := sha256.Sum256(sf.content)
	hashInt := uint64(binary.BigEndian.Uint32(sum[:4]))
	name := graphName(sf)
	caller := &Msg{V: map[int][]any{
		1: {sf.display + ":OnStart:1:1"},
		2: {name},
		3: {uint64(7)},
		4: {&Msg{V: map[int][]any{7: {regID}}}},
		7: {[]uint64{1, 5}},
		9: {uint64(0)},
	}}
	rule := &Msg{V: map[int][]any{
		1: {uint64(1)},
		2: {caller},
	}}
	// VarDef ID must NOT embed the content hash: wrapper interface-set
	// pairing keys variables by ID, and stub/iso sources differ textually
	// from the prev generation. Content sensitivity lives in the value.
	varDef := &Msg{V: map[int][]any{
		1: {"fakevar_regID"},
		2: {"regID"},
		3: {uint64(5)},
		4: {&Msg{V: map[int][]any{5: {hashInt}, 7: {regID}}}},
	}}
	graph := &Msg{V: map[int][]any{
		1: {sf.display},
		2: {rule},
		3: {varDef},
		5: {name},
	}}
	return wrapBlob(encodeMsg(graph, "Graph"))
}

func assemblyBlob(originalPath, regID string) []byte {
	ugcComp := &Msg{V: map[int][]any{
		1: {uint64(0)},
		2: {[]uint64{5}},
		3: {[]uint64{5}},
		4: {uint64(100001)},
		5: {"FakeComp"},
	}}
	// No named TypeMap entry for ID 5: wrapper walkVV derives an enum
	// space name from TypeByID[VarDef.TypeID]; a named entry here would
	// create a bogus enum space (fallback-enum-missing) for int values.
	typeProp := &Msg{V: map[int][]any{
		1: {uint64(100008)},
		2: {uint64(5)},
		3: {&Msg{V: map[int][]any{7: {regID}}}},
		5: {"Arg0"},
	}}
	typeComp := &Msg{V: map[int][]any{
		1: {uint64(100001)},
		2: {[]uint64{100008}},
	}}
	typeTree := &Msg{V: map[int][]any{
		1: {ugcComp},
		2: {typeProp},
		3: {typeComp},
	}}
	enumItem := func(name string, val uint64) *Msg {
		return &Msg{V: map[int][]any{
			1: {name},
			2: {&Msg{V: map[int][]any{5: {val}}}},
		}}
	}
	enumType := &Msg{V: map[int][]any{
		1: {uint64(100002)},
		2: {uint64(5)},
		3: {enumItem("FakeZero", 0), enumItem("FakeOne", 1)},
		4: {"FakeEnum"},
	}}
	event := &Msg{V: map[int][]any{
		1: {uint64(100003)},
		2: {"OnFake"},
		3: {[]uint64{5}},
		5: {"arg0"},
	}}
	api := &Msg{V: map[int][]any{
		2: {uint64(100004)},
		3: {"FakeAPI"},
		5: {uint64(5)},
	}}
	asm := &Msg{V: map[int][]any{
		1: {typeTree},
		2: {enumType},
		3: {event},
		4: {api},
		5: {originalPath},
	}}
	return wrapBlob(encodeMsg(asm, "Assembly"))
}

// ---------- warnings ----------

// emitWarnings prints preview-state warnings to stdout. Token forms:
// "<match>[=<label>]" where match is a rel path, display path, basename or
// substring matched against sources. Without "=", label is the graph name
// for file matches, or the token itself when nothing matches.
func emitWarnings(cfg fakeConfig, sources []sourceFile) {
	for _, tok := range cfg.warnTokens {
		matchPart, label, hasEq := tok, "", false
		if i := strings.Index(tok, "="); i >= 0 {
			matchPart = strings.TrimSpace(tok[:i])
			label = strings.TrimSpace(tok[i+1:])
			hasEq = true
			if label == "" {
				label = matchPart
			}
		}
		var matched []sourceFile
		for _, sf := range sources {
			if matchPart == sf.relSlash || matchPart == sf.display ||
				matchPart == filepath.Base(sf.relSlash) || strings.Contains(sf.relSlash, matchPart) {
				matched = append(matched, sf)
			}
		}
		printWarn := func(lbl string) {
			fmt.Fprintf(os.Stdout, "Warning: The content of the preview state is not stable: %s, please use it with caution\n", lbl)
		}
		if len(matched) > 0 {
			for _, sf := range matched {
				lbl := label
				if !hasEq {
					lbl = graphName(sf)
				}
				printWarn(lbl)
			}
		} else if !hasEq {
			printWarn(tok)
		}
	}
}

// ---------- file helpers ----------

func writeFile(path string, data []byte) error {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, data, 0o644)
}

// clearCompiledIfOurs mirrors the wrapper guard: only clear a dir named
// "compiled" that already looks like compiler output.
func clearCompiledIfOurs(outAbs string) {
	if filepath.Base(outAbs) != "compiled" {
		return
	}
	if _, err := os.Stat(filepath.Join(outAbs, "ScriptManifest.json")); err != nil {
		return
	}
	entries, err := os.ReadDir(outAbs)
	if err != nil {
		return
	}
	for _, e := range entries {
		_ = os.RemoveAll(filepath.Join(outAbs, e.Name()))
	}
}

// ---------- main flow ----------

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
	for _, sf := range sources {
		if err := writeFile(filepath.Join(outAbs, blobToken(sf.display)), graphBlob(sf, regID)); err != nil {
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
