package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"craftland/internal/generation"
	"craftland/internal/store"
)

// A project retains one verified emitter bundle. The key binds the complete
// EditorGen generation, including registration bytes. There is no ID remapping.
type previewCache struct {
	dir, emitter, key string
	inputs            previewCacheInputs
}

type previewCacheRecord struct {
	Key, Archive string
	Inputs       previewCacheInputs
}

type previewCacheInputs struct {
	Emitter, Source, EditorGen string
	Toolchain                  generation.Toolchain
	Debug                      bool
}

func (in previewCacheInputs) key() string {
	if in.EditorGen == "" {
		return ""
	}
	return generation.JsonDigest([]any{"phase310-preview-v1", in.Emitter, in.Toolchain, in.Source, in.EditorGen, in.Debug})
}

func (in previewCacheInputs) changes(old previewCacheInputs) string {
	if old.EditorGen == "" {
		return "previous cache identity unavailable"
	}
	var names []string
	for _, item := range []struct {
		name    string
		changed bool
	}{
		{"source", in.Source != old.Source},
		{"EditorGen", in.EditorGen != old.EditorGen},
		{"toolchain", in.Toolchain != old.Toolchain},
		{"sidecar", in.Emitter != old.Emitter},
		{"debug mode", in.Debug != old.Debug},
	} {
		if item.changed {
			names = append(names, item.name)
		}
	}
	if len(names) == 0 {
		return "cache identity changed"
	}
	return "changed " + strings.Join(names, ", ")
}

func previewCacheFor(in previewInvocation, stock, pin string) *previewCache {
	if os.Getenv("FCC_EDITORGEN_READY") != "1" || os.Getenv("FCC_PHASE310_CACHE") == "0" {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	emitter, err := generation.HashFileHex(exe)
	if err != nil {
		return nil
	}
	c := &previewCache{dir: filepath.Join(filepath.Dir(in.output), ".phase310-cache"), emitter: emitter}
	c.inputs = c.readInputs(in, stock, pin)
	c.key = c.inputs.key()
	if c.key == "" {
		return nil
	}
	return c
}

func (c *previewCache) inputKey(in previewInvocation, stock, source string) string {
	return c.readInputs(in, stock, source).key()
}

func (c *previewCache) readInputs(in previewInvocation, stock, source string) previewCacheInputs {
	toolchain, _, _, err := generation.ReadToolchain(stock)
	if err != nil {
		return previewCacheInputs{}
	}
	hash := sha256.New()
	err = filepath.WalkDir(in.editor, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("unsupported EditorGen entry %q", path)
		}
		rel, err := filepath.Rel(in.editor, path)
		if err != nil {
			return err
		}
		digest, err := generation.HashFileHex(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(hash, "%q %s\n", filepath.ToSlash(rel), digest)
		return nil
	})
	if err != nil {
		return previewCacheInputs{}
	}
	return previewCacheInputs{
		Emitter: c.emitter, Source: source, EditorGen: hex.EncodeToString(hash.Sum(nil)),
		Toolchain: toolchain, Debug: in.debug,
	}
}

func (c *previewCache) restore(in previewInvocation, stock, candidate string) (bool, string) {
	info, err := os.Lstat(c.dir)
	if err != nil || !info.IsDir() {
		return false, "cache slot unavailable"
	}
	data, err := os.ReadFile(filepath.Join(c.dir, "meta.json"))
	var record previewCacheRecord
	if err != nil || json.Unmarshal(data, &record) != nil || record.Archive == "" {
		return false, "cache metadata unavailable"
	}
	if record.Key != c.key {
		return false, c.inputs.changes(record.Inputs)
	}
	if err = store.UnpackCompiled(c.dir, candidate, record.Archive, c.key, nil); err != nil {
		return false, "archive verification failed"
	}
	// StringCollection belongs to the live editor, never to this archive.
	if _, err = os.Lstat(filepath.Join(candidate, generation.StringCollectionName)); !os.IsNotExist(err) {
		return false, "archive contains editor string collection"
	}
	editor, err := readEditorSnapshot(stock, in.editor)
	if err != nil || editor.validateOutput(candidate, in.editor) != nil {
		return false, "generation bindings failed"
	}
	return true, ""
}

func (c *previewCache) save(candidate string) error {
	stage, err := os.MkdirTemp(filepath.Dir(c.dir), ".phase310-cache-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err = store.CopyTreeDir(candidate, filepath.Join(stage, store.CompiledDirName)); err != nil {
		return err
	}
	archive, err := store.PackCompiled(stage, c.key)
	if err != nil {
		return err
	}
	if err = writeJSON(filepath.Join(stage, "meta.json"), previewCacheRecord{Key: c.key, Archive: archive, Inputs: c.inputs}); err != nil {
		return err
	}
	return store.PublishStage(stage, c.dir)
}
