// Package asar implements the app.asar parse/build helpers for the
// patch toolchain. It is a Go port of the former Python asar-patches/tools/lib/asar_io.py (now internal/asarbuild)
// and must reproduce that builder's output byte-for-byte: header pickle
// <IIII (4, 8+aligned, aligned+4, len)>, header JSON dumped with
// separators (",", ":") and ensure_ascii=False semantics, 0x00 padding
// to 4-byte alignment, leaf offsets/sizes rewritten in place, and SHA256
// integrity (4 MiB blocks) written only for replaced leaves.
//
// Because Python's json preserves object insertion order while Go maps
// sort keys, the header is held in an order-preserving Object tree and
// marshalled with a Python-compatible string escaper. Repacking a stock
// asar with no replacements reproduces it byte-for-byte; the tests pin
// that property, and cmd/crafttool re-checks it against the real stock
// file before applying any spec.
package asar

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// BlockSize is the asar integrity block size (4 MiB), matching the
// Electron asar format and the Python builder.
const BlockSize = 4194304

// Object is a JSON object that preserves key insertion order.
type Object struct {
	Keys []string
	Vals map[string]any
}

// NewObject returns an empty order-preserving object.
func NewObject() *Object { return &Object{Vals: map[string]any{}} }

// Get returns the value for key, or nil when absent.
func (o *Object) Get(key string) any { return o.Vals[key] }

// Has reports whether key is present.
func (o *Object) Has(key string) bool {
	_, ok := o.Vals[key]
	return ok
}

// Set assigns value: existing keys keep their position (matching
// Python dict assignment), new keys are appended.
func (o *Object) Set(key string, value any) {
	if _, ok := o.Vals[key]; !ok {
		o.Keys = append(o.Keys, key)
	}
	o.Vals[key] = value
}

// Clone deep-copies the object tree.
func (o *Object) Clone() *Object {
	out := NewObject()
	for _, k := range o.Keys {
		out.Set(k, cloneValue(o.Vals[k]))
	}
	return out
}

func cloneValue(v any) any {
	switch t := v.(type) {
	case *Object:
		return t.Clone()
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = cloneValue(e)
		}
		return out
	default:
		return v
	}
}

// marshal writes the value with separators (",", ":") and
// ensure_ascii=False string semantics.
func marshalValue(buf *bytes.Buffer, v any) error {
	switch t := v.(type) {
	case nil:
		buf.WriteString("null")
	case bool:
		if t {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case json.Number:
		buf.WriteString(t.String())
	case int:
		buf.WriteString(strconv.Itoa(t))
	case int64:
		buf.WriteString(strconv.FormatInt(t, 10))
	case string:
		buf.WriteString(quoteJSON(t))
	case []any:
		buf.WriteByte('[')
		for i, e := range t {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := marshalValue(buf, e); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
	case *Object:
		buf.WriteByte('{')
		for i, k := range t.Keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			buf.WriteString(quoteJSON(k))
			buf.WriteByte(':')
			if err := marshalValue(buf, t.Vals[k]); err != nil {
				return err
			}
		}
		buf.WriteByte('}')
	default:
		return fmt.Errorf("asar: cannot marshal header value of type %T", v)
	}
	return nil
}

// quoteJSON mirrors Python json.dumps(..., ensure_ascii=False) string
// escaping: only the mandatory escapes, non-ASCII written raw.
func quoteJSON(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// marshalObject renders an Object header exactly as the Python builder.
func marshalObject(o *Object) ([]byte, error) {
	var buf bytes.Buffer
	if err := marshalValue(&buf, o); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

const maxHeaderDepth = 512

func parseValue(dec *json.Decoder) (any, error) {
	return parseValueDepth(dec, 0)
}

func parseValueDepth(dec *json.Decoder, depth int) (any, error) {
	if depth > maxHeaderDepth {
		return nil, fmt.Errorf("asar: header nesting deeper than %d", maxHeaderDepth)
	}
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			obj := NewObject()
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				key, ok := kt.(string)
				if !ok {
					return nil, fmt.Errorf("asar: non-string object key")
				}
				val, err := parseValueDepth(dec, depth+1)
				if err != nil {
					return nil, err
				}
				obj.Set(key, val)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return obj, nil
		case '[':
			arr := []any{}
			for dec.More() {
				val, err := parseValueDepth(dec, depth+1)
				if err != nil {
					return nil, err
				}
				arr = append(arr, val)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return arr, nil
		}
		return nil, fmt.Errorf("asar: unexpected delimiter %q", string(t))
	default:
		return tok, nil
	}
}

// ParseObject parses one JSON object preserving key order.
func ParseObject(data []byte) (*Object, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := parseValue(dec)
	if err != nil {
		return nil, err
	}
	obj, ok := v.(*Object)
	if !ok {
		return nil, fmt.Errorf("asar: top level must be a JSON object")
	}
	return obj, nil
}

// align4 rounds n up to a multiple of 4.
func align4(n int) int { return (n + 3) &^ 3 }

// DataBase returns the offset at which file data starts: the 16-byte
// preamble plus the padded header JSON.
func DataBase(data []byte) (int, error) {
	if len(data) < 16 {
		return 0, fmt.Errorf("asar too small: %d byte(s), need at least 16", len(data))
	}
	flen := int(binary.LittleEndian.Uint32(data[12:16]))
	return 16 + align4(flen), nil
}

// Parsed is a parsed asar: header object, leaf nodes by path, and the
// layout order (paths sorted by stock offset).
type Parsed struct {
	Header   *Object
	Leaves   map[string]*Object
	Order    []string
	DataBase int
}

func walkLeaves(node *Object, prefix string, out map[string]*Object, order *[]string) {
	files, _ := node.Get("files").(*Object)
	if files == nil {
		return
	}
	for _, k := range files.Keys {
		child, _ := files.Vals[k].(*Object)
		if child == nil {
			continue
		}
		p := k
		if prefix != "" {
			p = prefix + "/" + k
		}
		if child.Has("files") {
			walkLeaves(child, p, out, order)
		} else {
			if order != nil {
				*order = append(*order, p)
			}
			out[p] = child
		}
	}
}

// leafInt reads an int-typed leaf field stored as a JSON string
// ("offset") or number ("size"), matching the asar header shape.
func leafInt(node *Object, key string) (int64, error) {
	switch t := node.Get(key).(type) {
	case string:
		return strconv.ParseInt(t, 10, 64)
	case json.Number:
		return t.Int64()
	case float64:
		return int64(t), nil
	default:
		return 0, fmt.Errorf("leaf field %q has type %T", key, t)
	}
}

// LeafOffsetSize returns a leaf's (offset, size).
func LeafOffsetSize(node *Object) (int64, int64, error) {
	off, err := leafInt(node, "offset")
	if err != nil {
		return 0, 0, err
	}
	size, err := leafInt(node, "size")
	return off, size, nil
}

// Parse decodes the header, collects leaves, and validates the
// contiguous layout (unpacked leaves without offset/size are rejected,
// matching the proven Python builder).
func Parse(data []byte) (*Parsed, error) {
	if len(data) < 16 {
		return nil, fmt.Errorf("asar too small: %d byte(s), need at least 16", len(data))
	}
	flen := int(binary.LittleEndian.Uint32(data[12:16]))
	if 16+flen > len(data) {
		return nil, fmt.Errorf("truncated asar header: header JSON ends at %d, file is %d bytes", 16+flen, len(data))
	}
	header, err := ParseObject(data[16 : 16+flen])
	if err != nil {
		return nil, fmt.Errorf("asar header: %w", err)
	}
	leaves := map[string]*Object{}
	var order []string
	walkLeaves(header, "", leaves, &order)
	for _, node := range leaves {
		if !node.Has("offset") || !node.Has("size") {
			return nil, fmt.Errorf("unexpected leaf w/o offset/size")
		}
	}
	// Stable sort by offset, preserving header walk order for equal
	// offsets (zero-size leaves share an offset with their neighbour).
	// This mirrors Python's sorted() over dict insertion order; an
	// unstable sort can reorder equal-offset leaves and spuriously
	// fail the contiguity check below (found against the real stock).
	sort.SliceStable(order, func(i, j int) bool {
		oi, _, _ := LeafOffsetSize(leaves[order[i]])
		oj, _, _ := LeafOffsetSize(leaves[order[j]])
		return oi < oj
	})
	for i := 0; i+1 < len(order); i++ {
		off, size, err := LeafOffsetSize(leaves[order[i]])
		if err != nil {
			return nil, err
		}
		nextOff, _, err := LeafOffsetSize(leaves[order[i+1]])
		if err != nil {
			return nil, err
		}
		if off+size != nextOff {
			return nil, fmt.Errorf("non-contiguous layout at %s", order[i])
		}
	}
	base, err := DataBase(data)
	if err != nil {
		return nil, err
	}
	// Every leaf must lie inside the file data. (The Python builder
	// would silently truncate an out-of-range slice; rejecting here
	// is stricter and surfaces truncated/corrupt inputs at parse
	// time — found by FuzzParse.)
	limit := int64(len(data) - base)
	for _, p := range order {
		off, size, lerr := LeafOffsetSize(leaves[p])
		if lerr != nil {
			return nil, lerr
		}
		if off < 0 || size < 0 || off+size > limit {
			return nil, fmt.Errorf("leaf %s range [%d,%d) exceeds file data (%d bytes)", p, off, off+size, limit)
		}
	}
	return &Parsed{Header: header, Leaves: leaves, Order: order, DataBase: base}, nil
}

// ExtractBlobs slices each leaf's bytes out of parsed asar data.
func (p *Parsed) ExtractBlobs(data []byte) (map[string][]byte, error) {
	blobs := make(map[string][]byte, len(p.Leaves))
	for path, node := range p.Leaves {
		off, size, err := LeafOffsetSize(node)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		s := int64(p.DataBase) + off
		e := s + size
		if s < 0 || e > int64(len(data)) {
			return nil, fmt.Errorf("%s: leaf range [%d,%d) out of bounds (file %d bytes)", path, s, e, len(data))
		}
		blob := make([]byte, size)
		copy(blob, data[s:e])
		blobs[path] = blob
	}
	return blobs, nil
}

// Integrity builds the SHA256 integrity object for a payload, written
// only for replaced leaves. Key order matches the Python builder.
func Integrity(data []byte) *Object {
	obj := NewObject()
	var blocks []any
	if len(data) == 0 {
		sum := sha256.Sum256(nil)
		blocks = []any{hex.EncodeToString(sum[:])}
	} else {
		for i := 0; i < len(data); i += BlockSize {
			end := i + BlockSize
			if end > len(data) {
				end = len(data)
			}
			sum := sha256.Sum256(data[i:end])
			blocks = append(blocks, hex.EncodeToString(sum[:]))
		}
	}
	sum := sha256.Sum256(data)
	obj.Set("algorithm", "SHA256")
	obj.Set("hash", hex.EncodeToString(sum[:]))
	obj.Set("blockSize", json.Number(strconv.Itoa(BlockSize)))
	obj.Set("blocks", blocks)
	return obj
}

// Build serializes header + blobs into asar bytes. order is the leaf
// layout order; replacements maps path -> patched bytes (integrity is
// written only for those leaves). The header is not mutated.
func Build(header *Object, order []string, blobs map[string][]byte, replacements map[string][]byte) ([]byte, error) {
	h := header.Clone()
	nodes := map[string]*Object{}
	walkLeaves(h, "", nodes, nil)
	var parts [][]byte
	var off int64
	for _, p := range order {
		data, ok := replacements[p]
		if !ok {
			data, ok = blobs[p]
			if !ok {
				return nil, fmt.Errorf("asar: no blob for leaf %s", p)
			}
		}
		nd := nodes[p]
		if nd == nil {
			return nil, fmt.Errorf("asar: leaf %s not in header", p)
		}
		nd.Set("size", json.Number(strconv.FormatInt(int64(len(data)), 10)))
		nd.Set("offset", strconv.FormatInt(off, 10))
		if _, replaced := replacements[p]; replaced {
			nd.Set("integrity", Integrity(data))
		}
		parts = append(parts, data)
		off += int64(len(data))
	}
	js, err := marshalObject(h)
	if err != nil {
		return nil, err
	}
	aligned := align4(len(js))
	var pickle [16]byte
	binary.LittleEndian.PutUint32(pickle[0:4], 4)
	binary.LittleEndian.PutUint32(pickle[4:8], uint32(8+aligned))
	binary.LittleEndian.PutUint32(pickle[8:12], uint32(aligned+4))
	binary.LittleEndian.PutUint32(pickle[12:16], uint32(len(js)))
	out := make([]byte, 0, 16+aligned+totalLen(parts))
	out = append(out, pickle[:]...)
	out = append(out, js...)
	out = append(out, make([]byte, aligned-len(js))...)
	for _, part := range parts {
		out = append(out, part...)
	}
	return out, nil
}

func totalLen(parts [][]byte) int {
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	return n
}

// VerifyUnchanged reports whether repacking data with no replacements
// reproduces it exactly (the builder self-test).
func VerifyUnchanged(data []byte) (bool, error) {
	p, err := Parse(data)
	if err != nil {
		return false, err
	}
	blobs, err := p.ExtractBlobs(data)
	if err != nil {
		return false, err
	}
	out, err := Build(p.Header, p.Order, blobs, nil)
	if err != nil {
		return false, err
	}
	return bytes.Equal(out, data), nil
}

// TextReplacement is one find/replace/count rule applied to UTF-8 text.
type TextReplacement struct {
	Find    string
	Replace string
	Count   int // exact occurrences required; <=0 means 1
}

// ApplyTextReplacements applies rules sequentially (cumulative). Each
// find must occur exactly Count times in the current text.
func ApplyTextReplacements(data []byte, replacements []TextReplacement) ([]byte, error) {
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("leaf is not valid UTF-8")
	}
	txt := string(data)
	for _, r := range replacements {
		expected := r.Count
		if expected <= 0 {
			expected = 1
		}
		if r.Find == "" {
			return nil, fmt.Errorf("empty 'find'")
		}
		c := strings.Count(txt, r.Find)
		if c != expected {
			return nil, fmt.Errorf("expected %d occurrence(s), got %d for: %s", expected, c, previewFind(r.Find))
		}
		txt = strings.Replace(txt, r.Find, r.Replace, expected)
	}
	return []byte(txt), nil
}

func previewFind(s string) string {
	r := []rune(s)
	if len(r) > 90 {
		// Python reports find[:90] (characters); rune-trim approximates it.
		return fmt.Sprintf("%q...", string(r[:90]))
	}
	return fmt.Sprintf("%q", s)
}
