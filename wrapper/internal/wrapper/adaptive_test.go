package wrapper

import (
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
	h := adaptiveHistory{Buckets: map[string]sample{}}
	k := bucket(187, false)
	h.observe("", 30000, false, 10)
	h.observe(k, 1000, true, 20)
	if h.avoid(k, 21) {
		t.Fatal("one failure")
	}
	h.observe(k, 1500, true, 30)
	if !h.avoid(k, 31) || h.avoid(k, 631) || h.avoid(bucket(2, false), 31) || h.avoid(bucket(187, true), 31) {
		t.Fatal(h)
	}
	h.observe(k, 100, false, 632)
	if h.avoid(k, 633) {
		t.Fatal(h)
	}
	for i := 0; i < 2; i++ {
		h.observe("medium", 32000, false, 50)
	}
	if !h.avoid("medium", 51) {
		t.Fatal("expensive merge")
	}
}
