package wrapper

import (
	"bytes"
	"craftland/internal/compwire"

	"compress/gzip"
	"craftland/internal/generation"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Go-generated protobuf may embed gzip FileDescriptorProto blobs in
// read-only data. Scan the shipped image without loading or executing it.
// These are descriptor.proto field numbers, independent of wrapper Schemas.
func replayDescriptors(t *testing.T, image []byte) map[string]map[int]replayField {
	out := map[string]map[int]replayField{}
	for pos := 0; pos < len(image); {
		at := bytes.Index(image[pos:], []byte{31, 139, 8})
		if at < 0 {
			break
		}
		pos += at + 1
		z, err := gzip.NewReader(bytes.NewReader(image[pos-1:]))
		if err != nil {
			continue
		}
		z.Multistream(false)
		const limit = 8 << 20
		buf, err := io.ReadAll(io.LimitReader(z, limit+1))
		z.Close()
		if err != nil || len(buf) > limit || !bytes.Contains(buf, []byte(".proto")) {
			continue
		}
		file := compwire.ParseFields(buf)
		name := string(replayDescriptorField(file, 1).Data)
		if !strings.HasSuffix(name, ".proto") {
			continue
		}
		t.Logf("%s offset=%#x size=%d", name, pos-1, len(buf))
		for _, msg := range file {
			if msg.Num != 4 {
				continue
			}
			fields := compwire.ParseFields(msg.Data)
			typ := string(replayDescriptorField(fields, 1).Data)
			row := map[int]replayField{}
			for _, f := range fields {
				if f.Num != 2 {
					continue
				}
				desc := compwire.ParseFields(f.Data)
				num := int(replayDescriptorField(desc, 3).Var)
				if _, dup := row[num]; dup {
					t.Fatal("duplicate descriptor", typ, num)
				}
				row[num] = replayField{string(replayDescriptorField(desc, 1).Data), int(replayDescriptorField(desc, 5).Var), int(replayDescriptorField(desc, 4).Var), string(replayDescriptorField(desc, 6).Data)}
			}
			if name == "ugccommon.proto" {
				if _, dup := out[typ]; dup {
					t.Fatal("duplicate message", typ)
				}
				out[typ] = row
			}
		}
	}
	return out
}

type replayField struct {
	Name        string
	Kind, Label int
	Ref         string
}

func replayDescriptorField(fields []compwire.RawField, n int) compwire.RawField {
	for _, f := range fields {
		if f.Num == n {
			return f
		}
	}
	return compwire.RawField{}
}
func TestReplayCompilerSchema(t *testing.T) {
	exe := os.Getenv("FC_TEST_COMPILER")
	if exe == "" {
		t.Skip("set FC_TEST_COMPILER")
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	types := replayDescriptors(t, b)

	// The two roots and the digest are a test fixture only. Walk the
	// descriptor references, not a second handwritten list of message IDs.
	visited := map[string]string{}
	reached := map[string]map[int]replayField{}
	count := 0
	var walk func(string, string)
	walk = func(local, actual string) {
		if prev, ok := visited[local]; ok {
			if prev != actual {
				t.Error(local, prev, actual)
			}
			return
		}
		visited[local] = actual
		fields, ok := types[actual]
		if !ok {
			t.Error("missing message", actual)
			return
		}
		reached[actual] = fields
		schema := compwire.Schemas[local]
		if len(schema) != len(fields) {
			t.Errorf("%s field count %d vs %d", local, len(schema), len(fields))
		}
		for n, f := range fields {
			if _, ok := schema[n]; !ok {
				t.Errorf("%s.%d has no reviewed wire field: %+v", local, n, f)
			}
		}
		for n, spec := range schema {
			f := fields[n]
			var compatible bool
			switch spec.Kind {
			case compwire.KMsg:
				compatible = f.Kind == 11
				walk(spec.Sub, strings.TrimPrefix(f.Ref, ".message."))
			case compwire.KStr:
				compatible = f.Kind == 9
			case compwire.KFixed:
				compatible = f.Kind == 2
			case compwire.KOpaque:
				compatible = f.Kind == 11 || f.Kind == 12
			case compwire.KVar, compwire.KPacked:
				switch f.Kind {
				case 3, 4, 5, 8, 13, 14:
					compatible = (spec.Kind == compwire.KPacked) == (f.Label == 3)
				}
			}
			if !compatible || spec.Name != f.Name {
				t.Errorf("%s.%d expected %+v, compiler %+v", local, n, spec, f)
			}
			count++
		}
	}
	walk("Graph", "UGCGraphDataV2")
	walk("Assembly", "UGCPreCompileAssembly")
	if len(visited) != len(compwire.Schemas) {
		t.Fatal("unreachable schema", len(visited), len(compwire.Schemas))
	}
	data, err := json.Marshal(reached)
	if err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	// Reviewed contract (not an executable allow-list). Also catches
	// same-wire changes, e.g. int64 -> int32 or optional -> repeated.
	tc, _, _, err := generation.ReadToolchain(exe)
	if err != nil {
		t.Fatal(err)
	}
	verified := false
	for _, profile := range generation.Profiles {
		if profile.Toolchain == tc && profile.Schema == digest {
			verified = true
		}
	}
	if !verified {
		t.Error("schema or generation.Toolchain unreviewed, run the profile probe and review the ABI")
	}
	t.Logf("%d messages %d fields, digest %s", len(visited), count, digest)
}

// Record the actual sibling libraries for reproducing a probe. The
// fingerprint describes the set, not a reimplementation of the allocator.
func TestReplayToolchain(t *testing.T) {
	exe := os.Getenv("FC_TEST_COMPILER")
	if exe == "" {
		t.Skip("set FC_TEST_COMPILER")
	}
	root := filepath.Dir(exe)
	files := map[string]string{}
	if err := filepath.WalkDir(root, func(path string, e os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() || !strings.EqualFold(filepath.Ext(path), ".fcc") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		h, err := generation.HashFileHex(path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = h
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if files["StdLibrary.fcc"] == "" {
		t.Fatal("missing sibling StdLibrary.fcc")
	}
	data, err := json.Marshal(files)
	if err != nil {
		t.Fatal(err)
	}
	mirror, err := generation.HashFileHex(filepath.Join(root, "BuiltinSymbol.json"))
	if os.IsNotExist(err) {
		mirror = "absent"
	} else if err != nil {
		t.Fatal(err)
	}
	t.Logf("compiler=%s libraries=%d digest=%x mirror=%s", generation.CompilerHashOf(exe), len(files), sha256.Sum256(data), mirror)
}
