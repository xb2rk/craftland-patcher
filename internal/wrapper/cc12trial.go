package wrapper

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"craftland/internal/merge"
)

// CC12 trial (shadow only): R1.13-style delta classification plus a
// parallel-lex probe of the changed files, logged on shadow-v2 when
// FCC_CC12_TRIAL=1. It never authorizes a route, never suppresses a
// spawn, and never feeds the compiler. With the env unset it does
// not run and shadow records are byte-identical to before.
// See docs/architecture/cc12/TRIAL.md for scope and stop conditions.

const (
	cc12TrialEnv    = "FCC_CC12_TRIAL"
	cc12WorkersEnv  = "FCC_CC12_WORKERS"
	cc12MaxLexFiles = 64
)

func cc12TrialEnabled(envVal string) bool { return envVal == "1" }

func cc12Workers(envVal string) int {
	n, err := strconv.Atoi(envVal)
	if err != nil || n < 1 {
		return 4
	}
	if n > 16 {
		return 16
	}
	return n
}

// cc12Delta is the R1.13-lite classification of one spawn's input
// change vs the previous snapshot, from hash facts only (no source
// text of the previous generation is stored, so this cannot be a
// semantic interface comparison — CC12.8's member-level index is
// the real thing; this trial only measures whether the cheap signal
// agrees with the route the executor actually took).
type cc12Delta struct {
	Kind     string // none | meta-only | body-candidate | graph-add | interface-risk | other-risk
	Modified int
	Added    int
	Deleted  int
	Meta     int
	FCG      int
	Other    int
	// ChangedFCG holds modified+added .fcg paths (slash form, sorted).
	ChangedFCG []string
}

func classifyCC12Delta(cur, prev map[string]string) cc12Delta {
	modified, added, deleted := merge.DiffHashes(cur, prev)
	var d cc12Delta
	d.Modified, d.Added, d.Deleted = len(modified), len(added), len(deleted)
	hasFCC, hasUnknown := false, false
	count := func(list []string, isAdded bool) {
		for _, rel := range list {
			low := strings.ToLower(rel)
			switch {
			case strings.HasSuffix(low, ".meta"):
				d.Meta++
			case strings.HasSuffix(low, ".fcg"):
				d.FCG++
				d.ChangedFCG = append(d.ChangedFCG, rel)
			case strings.HasSuffix(low, ".fcc"), strings.HasSuffix(low, ".fcgt"):
				hasFCC = true
			default:
				hasUnknown = true
				d.Other++
			}
			_ = isAdded
		}
	}
	count(modified, false)
	count(added, true)
	// Deleted files are interface-risk regardless of extension: a
	// vanished declaration can orphan consumers. Modified/Added are
	// raw counts (including .meta); the kind rules below key on the
	// per-extension tallies so a meta-only change reads meta-only.
	switch {
	case d.Deleted > 0 || hasFCC:
		d.Kind = "interface-risk"
	case hasAddedFCG(added):
		d.Kind = "graph-add"
	case hasUnknown:
		d.Kind = "other-risk"
	case d.FCG > 0:
		d.Kind = "body-candidate"
	case d.Meta > 0:
		d.Kind = "meta-only"
	default:
		d.Kind = "none"
	}
	sort.Strings(d.ChangedFCG)
	return d
}

func hasAddedFCG(added []string) bool {
	for _, rel := range added {
		if strings.HasSuffix(strings.ToLower(rel), ".fcg") {
			return true
		}
	}
	return false
}

// cc12TrialResult is everything the trial logs for one spawn.
type cc12TrialResult struct {
	DeltaKind string
	Modified  int
	Added     int
	Deleted   int
	Meta      int
	FCG       int
	Other     int

	LexFiles   int
	LexErrs    int
	LexWorkers int
	LexMs      int64 // parallel probe wall
	LexMsSeq   int64 // sequential probe wall (the comparison baseline)
	LexMatch   bool  // parallel digest == sequential digest
	LexTrunc   bool  // delta exceeded cc12MaxLexFiles; probe used a prefix
}

// runCC12Trial computes the shadow trial facts for one spawn. Any
// IO failure degrades to error counts in the result; it must never
// fail the spawn that carries it.
func runCC12Trial(inv Invocation, in *GateInput, prevDir string) *cc12TrialResult {
	d := classifyCC12Delta(in.Hashes, loadHashes(prevDir))
	res := &cc12TrialResult{
		DeltaKind: d.Kind, Modified: d.Modified, Added: d.Added,
		Deleted: d.Deleted, Meta: d.Meta, FCG: d.FCG, Other: d.Other,
	}
	if len(d.ChangedFCG) == 0 {
		return res
	}
	rels := d.ChangedFCG
	if len(rels) > cc12MaxLexFiles {
		rels = rels[:cc12MaxLexFiles]
		res.LexTrunc = true
	}
	paths := make([]string, 0, len(rels))
	for _, rel := range rels {
		paths = append(paths, resolveTrialPath(inv, rel))
	}
	paths = sortedLexPaths(paths)
	workers := cc12Workers(os.Getenv(cc12WorkersEnv))
	seq := lexProbeFiles(paths, 1)
	par := lexProbeFiles(paths, workers)
	res.LexFiles, res.LexErrs = par.Files, par.Errs
	res.LexWorkers = workers
	res.LexMs, res.LexMsSeq = par.Ms, seq.Ms
	res.LexMatch = seq.Digest == par.Digest && seq.Errs == par.Errs
	return res
}

func resolveTrialPath(inv Invocation, relSlash string) string {
	rel := filepath.FromSlash(relSlash)
	cand := filepath.Join(inv.Cwd, rel)
	if _, err := os.Stat(cand); err == nil {
		return cand
	}
	for _, dir := range inv.InDirs {
		cand = filepath.Join(dir, rel)
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	// Fall back to the cwd form: the read will fail and be counted
	// as a lex error, which is the honest trial outcome.
	return filepath.Join(inv.Cwd, rel)
}

// applyCC12Trial stamps trial fields onto a shadow-v2 record. Called
// only when the trial ran; all fields carry omitempty so records
// from non-trial spawns are unchanged.
func applyCC12Trial(rec ShadowV2Record, pred preflightPrediction) ShadowV2Record {
	if pred.Trial == nil {
		return rec
	}
	t := pred.Trial
	rec.PlannerDeltaKind = t.DeltaKind
	rec.PlannerDeltaModified = t.Modified
	rec.PlannerDeltaAdded = t.Added
	rec.PlannerDeltaDeleted = t.Deleted
	rec.PlannerDeltaMeta = t.Meta
	rec.PlannerDeltaFCG = t.FCG
	rec.PlannerDeltaOther = t.Other
	rec.PlannerLexFiles = t.LexFiles
	rec.PlannerLexErrs = t.LexErrs
	rec.PlannerLexWorkers = t.LexWorkers
	rec.PlannerLexMs = t.LexMs
	rec.PlannerLexMsSeq = t.LexMsSeq
	if t.LexFiles > 0 {
		if t.LexMatch {
			rec.PlannerLexMatch = "match"
		} else {
			rec.PlannerLexMatch = "MISMATCH"
		}
	}
	if t.LexTrunc {
		rec.PlannerLexTrunc = true
	}
	return rec
}
