// Package audit implements the read-only Craftland release audit,
// ported from scripts/audit_release.py. It never modifies or uploads
// a package: it verifies the release catalog, level envelopes, and
// optional export ZIP against the profiler/WASM marker deny-list.
package audit

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha1"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Markers are byte sequences that must never appear in a release
// package (profiler hooks and WASM profile payloads).
var Markers = [][]byte{
	[]byte("GameApp.fc-u73.wasm"),
	[]byte("GameApp.fc-u11.wasm"),
	[]byte("[U73]"),
	[]byte("GameApp.fc-u7.wasm"),
	[]byte("EditorApp.fc-u5.wasm"),
	[]byte("fc-game-ui.jsonl"),
	[]byte("FCC_GAME_PROFILE"),
	[]byte("__fcGameProfile"),
	[]byte("fc_ms_createHud"),
	{0, 'a', 's', 'm', 0x01, 0, 0, 0},
}

func clean(data []byte, name string) error {
	for _, m := range Markers {
		if bytes.Contains(data, m) {
			return fmt.Errorf("unexpected profiler or WASM in %s", name)
		}
	}
	return nil
}

func readVarint(data []byte, pos *int) (uint64, error) {
	var n uint64
	for shift := uint(0); shift < 70; shift += 7 {
		if *pos >= len(data) {
			return 0, fmt.Errorf("invalid varint")
		}
		b := data[*pos]
		*pos++
		n |= uint64(b&127) << shift
		if b < 128 {
			return n, nil
		}
	}
	return 0, fmt.Errorf("invalid varint")
}

// Level reads a level envelope file and returns raw+decompressed body
// after marker checks.
func Level(path string) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	name := filepath.Base(path)
	if err := clean(raw, name); err != nil {
		return nil, err
	}
	var body []byte
	pos := 0
	for pos < len(raw) {
		tag, err := readVarint(raw, &pos)
		if err != nil {
			return nil, err
		}
		value, err := readVarint(raw, &pos)
		if err != nil {
			return nil, err
		}
		if tag == 0 || (tag&7 != 0 && tag&7 != 2) {
			return nil, fmt.Errorf("unsupported envelope in %s", name)
		}
		if tag&7 == 2 {
			end := pos + int(value)
			if end > len(raw) {
				return nil, fmt.Errorf("truncated %s", name)
			}
			if tag == 18 {
				if body != nil {
					return nil, fmt.Errorf("duplicate level payload")
				}
				body, err = gunzip(raw[pos:end])
				if err != nil {
					return nil, err
				}
			}
			pos = end
		}
	}
	if len(body) == 0 {
		return nil, fmt.Errorf("empty %s", name)
	}
	if err := clean(body, name); err != nil {
		return nil, err
	}
	return append(append([]byte{}, raw...), body...), nil
}

func gunzip(data []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

// CatalogRow is one validated last_release.prl.csv row.
type CatalogRow struct {
	Type    string
	UUID    string
	Package string
	Size    int64
	SHA1    string
}

// Catalog reads and validates a package catalog CSV.
func Catalog(path string) ([]CatalogRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = false
	records, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(records) < 2 {
		return nil, fmt.Errorf("empty package catalog")
	}
	header := records[0]
	if len(header) > 0 {
		header[0] = strings.TrimPrefix(header[0], "\ufeff") // utf-8-sig BOM
	}
	idx := map[string]int{}
	for i, h := range header {
		idx[h] = i
	}
	get := func(row []string, key string) string {
		i, ok := idx[key]
		if !ok || i >= len(row) {
			return ""
		}
		return row[i]
	}
	var rows []CatalogRow
	for _, rec := range records[1:] {
		if len(rec) == 0 {
			continue
		}
		row := CatalogRow{
			Type:    get(rec, "Type"),
			UUID:    get(rec, "UUID"),
			Package: get(rec, "Package"),
			SHA1:    get(rec, "SHA1"),
		}
		size, perr := strconv.ParseInt(strings.TrimSpace(get(rec, "Size")), 10, 64)
		rawSHA, derr := base64.StdEncoding.DecodeString(row.SHA1)
		if row.Type == "" || row.UUID == "" || row.Package == "" || perr != nil || size < 0 || derr != nil || len(rawSHA) != 20 {
			return nil, fmt.Errorf("bad asset record %s", row.UUID)
		}
		row.Size = size
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("empty package catalog")
	}
	return rows, nil
}

type zipManifestEntry struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	SHA1 string `json:"sha1"`
}

// AuditZip verifies an export ZIP against its manifest and the given
// package set. It writes the verified-member count to out.
func AuditZip(path string, packages map[string]bool, out io.Writer) error {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer zr.Close()
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if _, dup := files[f.Name]; dup {
			return fmt.Errorf("duplicate ZIP member")
		}
		files[f.Name] = f
	}
	mf, ok := files["manifest.json"]
	if !ok {
		return fmt.Errorf("manifest/ZIP file set mismatch")
	}
	manifestData, err := readZipFile(mf)
	if err != nil {
		return err
	}
	var manifest struct {
		Filelist []zipManifestEntry `json:"filelist"`
	}
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		return err
	}
	names := map[string]bool{}
	for _, e := range manifest.Filelist {
		names[e.Path] = true
	}
	wantFiles := map[string]bool{}
	for n := range files {
		if n != "manifest.json" {
			wantFiles[n] = true
		}
	}
	if len(names) == 0 || len(names) != len(manifest.Filelist) || !equalStringSets(names, wantFiles) {
		return fmt.Errorf("manifest/ZIP file set mismatch")
	}
	for _, e := range manifest.Filelist {
		data, err := readZipFile(files[e.Path])
		if err != nil {
			return err
		}
		if err := clean([]byte(e.Path), e.Path); err != nil {
			return err
		}
		if err := clean(data, e.Path); err != nil {
			return err
		}
		sum := sha1.Sum(data)
		if int64(len(data)) != e.Size || base64.StdEncoding.EncodeToString(sum[:]) != e.SHA1 {
			return fmt.Errorf("size/hash mismatch %s", e.Path)
		}
	}
	fmt.Fprintf(out, "ZIP members verified %d\n", len(names))
	// Sorted iteration keeps error choice deterministic (the Python
	// set iteration order is arbitrary but any missing package fails).
	pkgList := make([]string, 0, len(packages))
	for p := range packages {
		pkgList = append(pkgList, p)
	}
	sort.Strings(pkgList)
	for _, pkg := range pkgList {
		root := "packages/" + pkg + "/"
		parts := map[string]bool{}
		for n := range names {
			if strings.HasPrefix(n, root) {
				parts[n[len(root):]] = true
			}
		}
		if len(parts) == 0 || (strings.Contains(pkg, ".AutoPlatformed_") &&
			!(parts["WebGL"] && parts["Android"] && parts["Ios"])) {
			return fmt.Errorf("missing package/platform or different export %s", pkg)
		}
	}
	return nil
}

func readZipFile(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

func equalStringSets(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

// Audit runs the full read-only release audit for a project directory.
func Audit(project, archivePath, baseline string, out io.Writer) error {
	if fileExists(filepath.Join(project, "UI-PROBE-DO-NOT-PUBLISH.txt")) {
		return fmt.Errorf("Diagnostic project copy. Use the original project for Release.")
	}
	temp := filepath.Join(project, "Temp")
	rows, err := Catalog(filepath.Join(temp, "PackageHistory", "last_release.prl.csv"))
	if err != nil {
		return err
	}
	// Assets counter in first-appearance order (Python dict repr).
	counts := map[string]int{}
	var order []string
	for _, r := range rows {
		if counts[r.Type] == 0 {
			order = append(order, r.Type)
		}
		counts[r.Type]++
	}
	var parts []string
	for _, t := range order {
		parts = append(parts, fmt.Sprintf("%s: %d", pyStr(t), counts[t]))
	}
	fmt.Fprintf(out, "Assets {%s}\n", strings.Join(parts, ", "))

	packages := map[string]bool{}
	ids := map[[2]string]bool{}
	for _, r := range rows {
		packages[r.Package] = true
		ids[[2]string{r.Type, r.UUID}] = true
	}
	if baseline != "" {
		baseRows, err := Catalog(baseline)
		if err != nil {
			return err
		}
		var removed [][2]string
		for _, r := range baseRows {
			key := [2]string{r.Type, r.UUID}
			if !ids[key] {
				removed = append(removed, key)
			}
		}
		if len(removed) > 0 {
			sort.Slice(removed, func(i, j int) bool {
				if removed[i][0] != removed[j][0] {
					return removed[i][0] < removed[j][0]
				}
				return removed[i][1] < removed[j][1]
			})
			sample := removed
			if len(sample) > 3 {
				sample = sample[:3]
			}
			var sp []string
			for _, r := range sample {
				sp = append(sp, fmt.Sprintf("(%s, %s)", pyStr(r[0]), pyStr(r[1])))
			}
			return fmt.Errorf("review %d removed assets, sample [%s]", len(removed), strings.Join(sp, ", "))
		}
	}
	var levels [][]byte
	for _, name := range []string{"FEUserLevelData.bytes", "FEUserLevelData_Client.bytes"} {
		data, err := Level(filepath.Join(temp, "Release", name))
		if err != nil {
			return err
		}
		levels = append(levels, data)
	}
	var missing []string
	pkgList := make([]string, 0, len(packages))
	for p := range packages {
		pkgList = append(pkgList, p)
	}
	sort.Strings(pkgList)
	for _, p := range pkgList {
		found := false
		for _, data := range levels {
			if bytes.Contains(data, []byte(p)) {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, p)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("package references missing %s", pyReprList(missing))
	}
	fmt.Fprintf(out, "Release envelopes and package references verified %d\n", len(packages))
	if archivePath != "" {
		return AuditZip(archivePath, packages, out)
	}
	fmt.Fprintln(out, "ZIP unchecked. Pass --zip from this export to check file hashes and platforms.")
	return nil
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func pyStr(s string) string {
	// Minimal Python-repr approximation for report messages.
	r := strings.NewReplacer(`\`, `\\`, `'`, `\'`)
	return "'" + r.Replace(s) + "'"
}

func pyReprList(items []string) string {
	parts := make([]string, len(items))
	for i, s := range items {
		parts[i] = pyStr(s)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}
