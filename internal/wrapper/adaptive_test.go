package wrapper

import (
	"craftland/internal/merge"
	"io"
	"path/filepath"
	"testing"
)

func TestReleaseNeverServes(t *testing.T) {
	for _, kind := range []string{"publish", "build", "unexpected", "optimized"} {
		t.Run(kind, func(t *testing.T) {
			f := baseRunFixture(t, true)
			if kind == "optimized" {
				f.inv.HasFlags["-c"] = true
				kind = "editor"
			}
			t.Setenv("FCC_BUILD_KIND", kind)
			r := &fakeRunner{directCode: 13}
			if runCanonical(f.inv, modeServe, r, io.Discard, io.Discard) != 13 || r.directCalls != 1 || r.captureCalls != 0 {
				t.Fatal(r)
			}
			records := readJSONLines(t, filepath.Join(f.inv.CacheRoot, shadowV2LogName))
			if len(records) != 1 || records[0]["path"] != "direct" {
				t.Fatal(records)
			}
		})
	}
}
func TestAdaptiveCooldown(t *testing.T) {
	h := merge.AdaptiveHistory{Buckets: map[string]merge.Sample{}}
	k := merge.Bucket(187, false)
	h.Observe("", 30000, false, 10)
	h.Observe(k, 1000, true, 20)
	if h.Avoid(k, 21) {
		t.Fatal("one failure")
	}
	h.Observe(k, 1500, true, 30)
	if !h.Avoid(k, 31) || h.Avoid(k, 631) || h.Avoid(merge.Bucket(2, false), 31) || h.Avoid(merge.Bucket(187, true), 31) {
		t.Fatal(h)
	}
	h.Observe(k, 100, false, 632)
	if h.Avoid(k, 633) {
		t.Fatal(h)
	}
	for i := 0; i < 2; i++ {
		h.Observe("medium", 32000, false, 50)
	}
	if !h.Avoid("medium", 51) {
		t.Fatal("expensive merge")
	}
}
