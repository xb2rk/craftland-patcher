package loader

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"craftland/internal/asar"
	"craftland/internal/pathutil"
	"craftland/internal/release"
	"craftland/internal/specs"
)

// DefaultStock locates the stock app.asar without hardcoding a user
// profile: $CRAFTLAND_STOCK_ASAR, then the pinned stock backup under
// the Studio install, then the live app.asar.
func DefaultStock() string {
	if env := os.Getenv("CRAFTLAND_STOCK_ASAR"); env != "" {
		return env
	}
	res := filepath.Join(release.StudioDir(), "resources")
	for _, name := range []string{release.StockBackupName(), "app.asar"} {
		cand := filepath.Join(res, name)
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	return filepath.Join(res, release.StockBackupName())
}

// BuildOptions configures BuildCandidate.
type BuildOptions struct {
	OutputDir    string
	LoaderDir    string // loader source root (legacy output fallback)
	BasePath     string
	SpecPath     string
	OutPath      string
	ExtractedDir string // default <OutputDir>/extracted
	NoExtract    bool
	StudioDir    string // live install dir the output must never enter
	Out          io.Writer
}

// BuildCandidate builds the loader-only candidate asar (loader spec
// only — ADR-rejected specs cannot leak in), reparse-verifying a temp
// file before atomically replacing the target, mirroring
// build_loader_proto.py.
func BuildCandidate(opts BuildOptions) error {
	out := opts.Out
	if out == nil {
		out = io.Discard
	}
	if _, err := os.Stat(opts.SpecPath); err != nil {
		return fmt.Errorf("spec not found: %s (run go run ./cmd/crafttool loader gen-spec first)", opts.SpecPath)
	}
	specData, err := os.ReadFile(opts.SpecPath)
	if err != nil {
		return err
	}
	var spec specs.Spec
	if err := json.Unmarshal(specData, &spec); err != nil {
		return fmt.Errorf("%s: invalid JSON: %v", opts.SpecPath, err)
	}
	if spec.ID != "loader" {
		return fmt.Errorf("prototype builder refuses non-loader spec id: %q (got %s)", spec.ID, opts.SpecPath)
	}
	if len(spec.Files) == 0 {
		return fmt.Errorf("spec 'files' must be a non-empty list")
	}
	if _, err := os.Stat(opts.BasePath); err != nil {
		return fmt.Errorf("--base not found: %s", opts.BasePath)
	}
	if opts.OutputDir == "" {
		opts.OutputDir = filepath.Join(opts.LoaderDir, "out")
	}
	loaderRoot := pathutil.Resolve(opts.OutputDir)
	outResolved := pathutil.Resolve(opts.OutPath)
	studioResolved := pathutil.Resolve(opts.StudioDir)
	if IsInside(outResolved, studioResolved) {
		return fmt.Errorf("refusing to write candidate into the live install dir: %s", opts.OutPath)
	}
	if !IsInside(outResolved, loaderRoot) {
		return fmt.Errorf("refusing --out outside prototype root %s: %s", opts.OutputDir, opts.OutPath)
	}

	raw, err := os.ReadFile(opts.BasePath)
	if err != nil {
		return err
	}
	parsed, err := asar.Parse(raw)
	if err != nil {
		return err
	}
	blobs, err := parsed.ExtractBlobs(raw)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "base asar: %s\n", opts.BasePath)
	fmt.Fprintf(out, "stock leaves: %d\n", len(parsed.Leaves))

	unchanged, err := asar.Build(parsed.Header, parsed.Order, blobs, nil)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "unchanged repack == stock: %v %d vs %d\n", bytes.Equal(unchanged, raw), len(unchanged), len(raw))
	if !bytes.Equal(unchanged, raw) {
		return fmt.Errorf("repacker does not reproduce stock byte-for-byte; aborting")
	}

	repls := map[string][]byte{}
	var patchedPaths []string
	var chunkMap map[string]string
	for _, entry := range spec.Files {
		path := entry.Path
		if strings.HasPrefix(path, "chunk:") || strings.HasPrefix(path, "name:") {
			if chunkMap == nil {
				chunkMap, _ = specs.ChunkMap(blobs)
			}
			resolved, rerr := specs.ResolvePath(path, blobs, chunkMap)
			if rerr != nil {
				return fmt.Errorf("[loader] %s: %v", path, rerr)
			}
			path = resolved
		}
		if path == "" {
			return fmt.Errorf("[loader] path not in stock asar: %q", path)
		}
		src, ok := repls[path]
		if !ok {
			src, ok = blobs[path]
			if !ok {
				return fmt.Errorf("[loader] path not in stock asar: %q", path)
			}
		}
		if entry.ReplaceFile != nil {
			return fmt.Errorf("[loader] %s: prototype builder supports text replacements only", path)
		}
		origLen := utf8.RuneCount(src)
		rules := make([]asar.TextReplacement, len(entry.Replacements))
		for i, r := range entry.Replacements {
			rules[i] = asar.TextReplacement{Find: r.Find, Replace: r.Replace, Count: r.CountOrDefault()}
		}
		newData, err := asar.ApplyTextReplacements(src, rules)
		if err != nil {
			return fmt.Errorf("[loader] %s: %v", path, err)
		}
		fmt.Fprintf(out, "[loader] patched %s: %d -> %d chars\n", path, origLen, utf8.RuneCount(newData))
		repls[path] = newData
		found := false
		for _, p := range patchedPaths {
			if p == path {
				found = true
				break
			}
		}
		if !found {
			patchedPaths = append(patchedPaths, path)
		}
	}

	outBytes, err := asar.Build(parsed.Header, parsed.Order, blobs, repls)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(opts.OutPath), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(opts.OutPath), filepath.Base(opts.OutPath)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	committed := false
	defer func() {
		tmp.Close()
		if !committed {
			os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(outBytes); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	disk, err := os.ReadFile(tmpPath)
	if err != nil {
		return err
	}
	parsed2, err := asar.Parse(disk)
	if err != nil {
		return fmt.Errorf("verify reparse failed, candidate NOT installed: %v", err)
	}
	blobs2, err := parsed2.ExtractBlobs(disk)
	if err != nil {
		return err
	}
	bad := 0
	for p := range parsed2.Leaves {
		want := repls[p]
		if want == nil {
			want = blobs[p]
		}
		if !bytes.Equal(blobs2[p], want) {
			bad++
			fmt.Fprintln(out, "MISMATCH leaf:", p)
		}
	}
	fmt.Fprintf(out, "verify leaves: %d mismatches: %d\n", len(parsed2.Leaves), bad)
	if bad > 0 {
		return fmt.Errorf("verification failed, candidate NOT installed")
	}
	if err := os.Rename(tmpPath, opts.OutPath); err != nil {
		return err
	}
	committed = true
	fmt.Fprintf(out, "wrote %s size %d delta %d\n", opts.OutPath, len(outBytes), len(outBytes)-len(raw))
	outSum := sha256.Sum256(outBytes)
	stockSum := sha256.Sum256(raw)
	fmt.Fprintf(out, "candidate sha256: %s\n", hex.EncodeToString(outSum[:]))
	fmt.Fprintf(out, "stock sha256:     %s\n", hex.EncodeToString(stockSum[:]))

	if !opts.NoExtract {
		extracted := opts.ExtractedDir
		if extracted == "" {
			extracted = filepath.Join(opts.OutputDir, "extracted")
		}
		extractedResolved := pathutil.Resolve(extracted)
		outRoot := loaderRoot
		// The Python original also allowed extracted == out/ itself;
		// refuse that here because extraction clears the directory
		// first, which would delete the candidate just written.
		if extractedResolved == outRoot || !IsInside(extractedResolved, outRoot) {
			return fmt.Errorf("refusing --extracted-dir outside prototype out/: %s", extracted)
		}
		if _, err := os.Stat(extractedResolved); err == nil {
			if err := os.RemoveAll(extractedResolved); err != nil {
				return err
			}
		}
		for _, p := range patchedPaths {
			outp := filepath.Join(extractedResolved, filepath.FromSlash(p))
			if err := os.MkdirAll(filepath.Dir(outp), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(outp, repls[p], 0o644); err != nil {
				return err
			}
		}
		fmt.Fprintf(out, "extracted patched leaves to: %s (%d files)\n", extractedResolved, len(patchedPaths))
	}
	fmt.Fprintln(out, "PATCH BUILD OK (prototype candidate only; live app.asar untouched)")
	return nil
}
