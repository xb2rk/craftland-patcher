package specs

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var (
	chunkRuntimeRe = regexp.MustCompile(`\.u=e=>"js/"\+\((\{[^{}]*\})\[[^\]]*\]\|\|e\)\+"\."\+\{([^{}]*)\}\[[^\]]*\]\+"\.js"`)
	// Webpack emits bare numeric keys ({2650:"common~"}), not quoted ones.
	chunkPairRe = regexp.MustCompile(`(\d+):"([^"]*)"`)
)

// ChunkMap merges the webpack runtime chunk maps embedded in entry
// leaves (`.u=e=>"js/"+(names[e]||e)+"."+hashes[e]+".js"`) into
// chunkID -> leaf path. It reads the STOCK blobs, so a spec pinned to
// `chunk:<id>` survives a Studio update that only rehashes chunk file
// names. Conflicting maps across leaves are an error, not a guess.
func ChunkMap(blobs map[string][]byte) (map[string]string, error) {
	names := map[string]string{}
	hashes := map[string]string{}
	keys := make([]string, 0, len(blobs))
	for k := range blobs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !strings.HasSuffix(k, ".js") {
			continue
		}
		for _, m := range chunkRuntimeRe.FindAllStringSubmatch(string(blobs[k]), -1) {
			for _, pr := range chunkPairRe.FindAllStringSubmatch(m[1], -1) {
				if old, dup := names[pr[1]]; dup && old != pr[2] {
					return nil, fmt.Errorf("conflicting webpack chunk mapping for id %s (%q vs %q in %s)", pr[1], old, pr[2], k)
				}
				names[pr[1]] = pr[2]
			}
			for _, pr := range chunkPairRe.FindAllStringSubmatch(m[2], -1) {
				if old, dup := hashes[pr[1]]; dup && old != pr[2] {
					return nil, fmt.Errorf("conflicting webpack chunk mapping for id %s (%q vs %q in %s)", pr[1], old, pr[2], k)
				}
				hashes[pr[1]] = pr[2]
			}
		}
	}
	out := make(map[string]string, len(hashes))
	for id, h := range hashes {
		name := names[id]
		if name == "" {
			name = id
		}
		out[id] = "js/" + name + "." + h + ".js"
	}
	return out, nil
}

// ResolvePath is resolveSpecPath for external builders (loader) that
// apply spec files outside specs.Apply. chunks comes from ChunkMap.
func ResolvePath(path string, blobs map[string][]byte, chunks map[string]string) (string, error) {
	return resolveSpecPath(path, blobs, chunks)
}

// resolveSpecPath resolves a spec file path:
//   - "chunk:<numericId>": webpack runtime map composition;
//   - "name:<basenamePrefix>": the unique leaf js/<prefix>.<hash>.js
//     (entry chunks such as editorview are loaded by the HTML shell,
//     not through the runtime map, so they resolve by stable name);
//   - anything else is a literal stock path, unchanged.
func resolveSpecPath(path string, blobs map[string][]byte, chunks map[string]string) (string, error) {
	switch {
	case strings.HasPrefix(path, "chunk:"):
		id := strings.TrimPrefix(path, "chunk:")
		resolved, ok := chunks[id]
		if !ok {
			return "", fmt.Errorf("unknown chunk id %q (not in webpack runtime map)", id)
		}
		return resolved, nil
	case strings.HasPrefix(path, "name:"):
		prefix := "js/" + strings.TrimPrefix(path, "name:") + "."
		var matches []string
		for k := range blobs {
			if strings.HasPrefix(k, prefix) && strings.HasSuffix(k, ".js") {
				matches = append(matches, k)
			}
		}
		sort.Strings(matches)
		if len(matches) != 1 {
			return "", fmt.Errorf("name: path %q resolves to %d leaves %v, want exactly 1", path, len(matches), matches)
		}
		return matches[0], nil
	default:
		return path, nil
	}
}
