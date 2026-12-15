package loader

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"craftland/internal/asar"
	"craftland/internal/specs"
)

// GenerateSyntheticStock builds a minimal synthetic stock asar from a
// specs directory: every leaf referenced by the specs gets content
// made of its replacement `find` strings (each repeated `count`
// times, separated by unique synthetic markers), so applying the
// specs with the real builder succeeds by construction. This lets CI
// exercise the builder + extracted-reading harnesses without the
// proprietary stock app.asar. It is a plumbing smoke, not an anchor
// check against the real stock (only the full verify can prove that).
//
// Construction simulates cumulative application per leaf over the
// selected specs in apply order, tracking stock pieces alongside
// the simulated builder text (see syntheticSim below); if a later
// find already occurs the expected number of times, no new copy is
// appended. A final builder replay self-checks the generated stock.
// replace_file entries are unsupported (there are none in the
// selected set).
//
// Leaves are physical files (js/<name>.<hash>.js) so the production
// resolver (specs.ChunkMap + ResolvePath) works unchanged: chunk:<id>
// leaves are named from a minimal webpack runtime map emitted into
// one leaf, name:<prefix> leaves use the js/<prefix>. form, literal
// paths stay verbatim. Selectors that would name the same real leaf
// (chunk:<id> vs name:<prefix>) get distinct synthetic leaves - a
// documented fixture simplification; cumulative cross-selector
// application on one leaf is covered by the real-stock verify.
func GenerateSyntheticStock(specsDir string) ([]byte, error) {
	all, err := specs.LoadSpecs(specsDir)
	if err != nil {
		return nil, err
	}
	// Fixture anchors come from the SELECTED spec set in apply order
	// (active.json when present), mirroring the builder exactly.
	// Non-selected specs in the directory contribute nothing: their
	// find strings sitting in the stock would only inflate exact
	// counts. Without active.json every loaded spec is selected.
	ordered := all
	if ids, present, aerr := specs.ActiveSelection(specsDir); aerr != nil {
		return nil, aerr
	} else if present {
		sel, _, serr := specs.SelectActive(all, ids)
		if serr != nil {
			return nil, fmt.Errorf("synthetic stock selection: %w", serr)
		}
		ordered = sel
	}
	leaves := map[string][]leafSeq{}
	var leafOrder []string
	for _, spec := range ordered {
		for _, entry := range spec.Files {
			if entry.ReplaceFile != nil {
				return nil, fmt.Errorf("synthetic stock: unsupported replace_file in spec %s (%s)", spec.ID, entry.Path)
			}
			if _, ok := leaves[entry.Path]; !ok {
				leafOrder = append(leafOrder, entry.Path)
			}
			for _, r := range entry.Replacements {
				leaves[entry.Path] = append(leaves[entry.Path], leafSeq{spec.ID, r.Find, r.Replace, r.CountOrDefault()})
			}
		}
	}
	sort.Strings(leafOrder)

	// Physical leaf per authored selector + the chunk ids the
	// fixture runtime map must publish.
	physical := make(map[string]string, len(leafOrder))
	byPhysical := make(map[string]string, len(leafOrder))
	chunkSet := map[string]bool{}
	for _, path := range leafOrder {
		var leaf string
		switch {
		case strings.HasPrefix(path, "chunk:"):
			id := strings.TrimPrefix(path, "chunk:")
			chunkSet[id] = true
			leaf = "js/synthetic" + id + "." + synthHash(id) + ".js"
		case strings.HasPrefix(path, "name:"):
			leaf = "js/" + strings.TrimPrefix(path, "name:") + ".synthetic.js"
		default:
			leaf = path
		}
		if prev, dup := byPhysical[leaf]; dup && prev != path {
			return nil, fmt.Errorf("synthetic stock: selectors %s and %s both map to leaf %s (unsupported fixture collision)", prev, path, leaf)
		}
		byPhysical[leaf] = path
		physical[path] = leaf
	}

	blobs := map[string][]byte{}
	for _, path := range leafOrder {
		// Simulate the builder over the selected specs in apply order.
		// The sim tracks the stock under construction piece by piece
		// alongside the builder text those pieces produce, so chained
		// specs (a find created by an earlier replace, e.g.
		// trial-export -> trial-r16, or the same anchor reused by two
		// specs) complete by appending only the missing suffix right
		// after the piece that created the prefix - instead of
		// appending the whole find and inflating the earlier count.
		// A final replay of the builder over the finished stock
		// self-checks exact counts and fails loudly on shapes the
		// fixture cannot represent.
		sim := &syntheticSim{}
		for idx, seq := range leaves[path] {
			if err := sim.ensureFind(seq, path, idx); err != nil {
				return nil, err
			}
			if err := sim.applySeq(seq, path, idx); err != nil {
				return nil, err
			}
		}
		stockText := sim.stockText()
		text := stockText
		for idx, seq := range leaves[path] {
			if c := strings.Count(text, seq.find); c != seq.count {
				return nil, fmt.Errorf("synthetic stock %s: spec %s replacement %d would count %d in generated stock (want %d); unsupported fixture overlap", path, seq.specID, idx, c, seq.count)
			}
			text = strings.Replace(text, seq.find, seq.replace, seq.count)
		}
		blobs[physical[path]] = []byte(stockText)
	}

	// Publish the minimal webpack runtime map so specs.ChunkMap can
	// resolve chunk:<id> selectors exactly like production. The map
	// text must not contain any spec find (exact-count guard).
	if len(chunkSet) > 0 {
		ids := make([]string, 0, len(chunkSet))
		for id := range chunkSet {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(a, b int) bool {
			na, ea := strconv.Atoi(ids[a])
			nb, eb := strconv.Atoi(ids[b])
			if ea == nil && eb == nil && na != nb {
				return na < nb
			}
			return ids[a] < ids[b]
		})
		var names, hashes []string
		for _, id := range ids {
			names = append(names, id+":\"synthetic"+id+"\"")
			hashes = append(hashes, id+":\""+synthHash(id)+"\"")
		}
		runtime := ".u=e=>\"js/\"+({" + strings.Join(names, ",") + "}[e]||e)+\".\"+{" + strings.Join(hashes, ",") + "}[e]+\".js\""
		for _, seqs := range leaves {
			for _, seq := range seqs {
				if strings.Contains(runtime, seq.find) {
					return nil, fmt.Errorf("synthetic stock: runtime map collides with find of spec %s", seq.specID)
				}
			}
		}
		host := physical["background.js"]
		if host == "" {
			keys := make([]string, 0, len(physical))
			for _, leaf := range physical {
				keys = append(keys, leaf)
			}
			sort.Strings(keys)
			host = keys[0]
		}
		blobs[host] = append(blobs[host], []byte("\n"+runtime+"\n")...)
	}

	physList := make([]string, 0, len(byPhysical))
	for leaf := range byPhysical {
		physList = append(physList, leaf)
	}
	sort.Strings(physList)

	// Header tree mirroring the leaf paths.
	rootFiles := asar.NewObject()
	for _, p := range physList {
		parts := strings.Split(p, "/")
		node := rootFiles
		for _, dir := range parts[:len(parts)-1] {
			child, ok := node.Get(dir).(*asar.Object)
			if !ok {
				child = asar.NewObject()
				child.Set("files", asar.NewObject())
				node.Set(dir, child)
			}
			node = child.Get("files").(*asar.Object)
		}
		leaf := asar.NewObject()
		leaf.Set("size", nil)
		leaf.Set("offset", "0")
		node.Set(parts[len(parts)-1], leaf)
	}
	header := asar.NewObject()
	header.Set("files", rootFiles)
	return asar.Build(header, physList, blobs, nil)
}

// synthHash is the deterministic 8-char hash segment of a synthetic
// chunk leaf name (kept in sync with the runtime map hashes).
func synthHash(id string) string {
	if n, err := strconv.Atoi(id); err == nil {
		return fmt.Sprintf("s%07d", n)
	}
	return "synthetic"
}

// longestSuffixPrefix returns the length of the longest proper
// prefix of find that is a suffix of text (0 when none).
func longestSuffixPrefix(text, find string) int {
	n := min(len(text), len(find)-1)
	for p := n; p > 0; p-- {
		if strings.HasSuffix(text, find[:p]) {
			return p
		}
	}
	return 0
}

type leafSeq struct {
	specID  string
	find    string
	replace string
	count   int
}

// syntheticSim builds one fixture leaf by simulating the builder.
// stock holds the leaf pieces in final order; pieces is the builder
// text those pieces produce after the replacements applied so far.
// A piece copied from stock carries its stock piece id; a piece
// inserted by a replacement carries the id of the stock piece whose
// replacement created it (its insertion anchor), so a later find
// that is only partially present can be completed by inserting the
// missing suffix right after that anchor in the stock.
type syntheticSim struct {
	stock  []stockPiece
	pieces []segPiece
	nextID int
}

type stockPiece struct {
	id   int
	text string
}

type segPiece struct {
	text     string
	stockID  int // >= 0: stock piece this segment was copied from
	originID int // stockID of the anchor piece for inserted segments, -1 none
}

func (s *syntheticSim) joined() string {
	var b strings.Builder
	for _, p := range s.pieces {
		b.WriteString(p.text)
	}
	return b.String()
}

func (s *syntheticSim) stockText() string {
	var b strings.Builder
	for _, p := range s.stock {
		b.WriteString(p.text)
	}
	return b.String()
}

// anchorAt returns the stock insertion anchor for byte offset end in
// the joined builder text: the stock id of the piece containing the
// last byte before end (its origin id for inserted pieces).
func (s *syntheticSim) anchorAt(end int) int {
	pos := 0
	for _, p := range s.pieces {
		if end > pos && end <= pos+len(p.text) {
			if p.stockID >= 0 {
				return p.stockID
			}
			return p.originID
		}
		pos += len(p.text)
	}
	if len(s.pieces) > 0 {
		last := s.pieces[len(s.pieces)-1]
		if last.stockID >= 0 {
			return last.stockID
		}
		return last.originID
	}
	return -1
}

func (s *syntheticSim) stockIndexOf(id int) int {
	for i, p := range s.stock {
		if p.id == id {
			return i
		}
	}
	return -1
}

// insertPieceAt splices a piece into the builder text at byte offset.
func (s *syntheticSim) insertPieceAt(offset int, piece segPiece) {
	pos := 0
	for i, p := range s.pieces {
		if offset >= pos && offset <= pos+len(p.text) {
			inner := offset - pos
			var out []segPiece
			out = append(out, s.pieces[:i]...)
			if inner > 0 {
				out = append(out, segPiece{text: p.text[:inner], stockID: p.stockID, originID: p.originID})
			}
			out = append(out, piece)
			if inner < len(p.text) {
				out = append(out, segPiece{text: p.text[inner:], stockID: p.stockID, originID: p.originID})
			}
			out = append(out, s.pieces[i+1:]...)
			s.pieces = out
			return
		}
		pos += len(p.text)
	}
	s.pieces = append(s.pieces, piece)
}

// applySeq replaces the first seq.count occurrences of seq.find in
// the builder text, mirroring strings.Replace(count) semantics.
func (s *syntheticSim) applySeq(seq leafSeq, path string, idx int) error {
	text := s.joined()
	var occs [][2]int
	for start := 0; len(occs) < seq.count; {
		at := strings.Index(text[start:], seq.find)
		if at < 0 {
			break
		}
		occs = append(occs, [2]int{start + at, start + at + len(seq.find)})
		start += at + len(seq.find)
	}
	if len(occs) != seq.count {
		return fmt.Errorf("synthetic stock %s: spec %s replacement %d find occurs %d times (want %d) before application", path, seq.specID, idx, len(occs), seq.count)
	}
	// Rebuild the piece list, splicing each occurrence out.
	var out []segPiece
	pos := 0
	appendRange := func(from, to int) {
		cur := 0
		for _, p := range s.pieces {
			next := cur + len(p.text)
			lo, hi := max(from, cur), min(to, next)
			if lo < hi {
				out = append(out, segPiece{text: p.text[lo-cur : hi-cur], stockID: p.stockID, originID: p.originID})
			}
			cur = next
		}
	}
	for _, occ := range occs {
		appendRange(pos, occ[0])
		out = append(out, segPiece{text: seq.replace, stockID: -1, originID: s.anchorAt(occ[1])})
		pos = occ[1]
	}
	appendRange(pos, len(text))
	s.pieces = out
	return nil
}

// ensureFind appends whatever the builder text still needs for
// seq.find to occur seq.count times: the missing suffix after an
// existing prefix occurrence when one exists (chained specs), else
// a separator-delimited whole copy at the end.
func (s *syntheticSim) ensureFind(seq leafSeq, path string, idx int) error {
	if seq.find == "" {
		return fmt.Errorf("synthetic stock %s: spec %s replacement %d has empty find", path, seq.specID, idx)
	}
	appends := 0
	for iter := 0; strings.Count(s.joined(), seq.find) < seq.count; iter++ {
		if iter > seq.count+4 {
			return fmt.Errorf("synthetic stock %s: spec %s replacement %d completion did not converge", path, seq.specID, idx)
		}
		text := s.joined()
		if strings.Count(text, seq.find) > seq.count {
			return fmt.Errorf("synthetic stock %s: spec %s replacement %d find occurs %d times (want %d) before application", path, seq.specID, idx, strings.Count(text, seq.find), seq.count)
		}
		// Completion site: the longest prefix of find occurring in
		// text at a spot NOT already completed by the following text
		// (a prefix inside an already-complete occurrence would loop
		// forever inserting its next byte). Scan occurrences of each
		// prefix from last to first until an incomplete one is found.
		// Only completions ending exactly at the end of a
		// replace-inserted piece are valid: inserting the suffix
		// there in the builder text corresponds to inserting it
		// right after that piece's stock anchor, which is what keeps
		// stock and simulation in lockstep. Sites ending inside
		// appended stock pieces or fragments have no builder-side
		// counterpart (their following text is replaced wholesale
		// when their own spec applies) and must be rejected.
		bounds := make(map[int]bool, len(s.pieces))
		pos := 0
		for _, pc := range s.pieces {
			pos += len(pc.text)
			if pc.stockID < 0 {
				bounds[pos] = true
			}
		}
		// Only majority prefixes are trustworthy completion sites:
		// a short prefix matching at some piece end by chance (even
		// a single trailing byte) creates a simulation-only
		// occurrence the builder cannot reproduce. Genuine chained
		// finds are created by an earlier replace whose tail is most
		// of the find (trial-export -> trial-r16), so they pass.
		bestP, bestEnd := 0, -1
		maxP := min(len(text), len(seq.find)-1)
		for p := maxP; p > 0 && bestP == 0; p-- {
			if p*2 < len(seq.find) {
				break
			}
			for start := len(text); start > 0; {
				at := strings.LastIndex(text[:start], seq.find[:p])
				if at < 0 {
					break
				}
				end := at + p
				if bounds[end] && !strings.HasPrefix(text[end:], seq.find[p:]) {
					bestP, bestEnd = p, end
					break
				}
				start = at + p - 1
			}
		}
		if bestP == 0 {
			sep := fmt.Sprintf("\n/*__synthetic_stock_sep_%s_%d_%d__*/\n", path, idx, appends)
			appends++
			if strings.Contains(seq.find, sep) || strings.Contains(seq.replace, sep) {
				return fmt.Errorf("synthetic stock %s: separator collision at replacement %d", path, idx)
			}
			pieceText := sep + seq.find
			id := s.nextID
			s.nextID++
			s.stock = append(s.stock, stockPiece{id: id, text: pieceText})
			s.pieces = append(s.pieces, segPiece{text: pieceText, stockID: id, originID: -1})
			continue
		}
		suffix := seq.find[bestP:]
		anchor := s.anchorAt(bestEnd)
		if anchor < 0 {
			return fmt.Errorf("synthetic stock %s: spec %s replacement %d completion has no stock anchor", path, seq.specID, idx)
		}
		id := s.nextID
		s.nextID++
		at := s.stockIndexOf(anchor)
		if at < 0 {
			return fmt.Errorf("synthetic stock %s: spec %s replacement %d completion anchor %d missing from stock", path, seq.specID, idx, anchor)
		}
		s.stock = append(s.stock, stockPiece{})
		copy(s.stock[at+2:], s.stock[at+1:])
		s.stock[at+1] = stockPiece{id: id, text: suffix}
		s.insertPieceAt(bestEnd, segPiece{text: suffix, stockID: id, originID: -1})
	}
	return nil
}
