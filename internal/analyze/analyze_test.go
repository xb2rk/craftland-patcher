package analyze

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeBytes(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAnalyzeFileSegments(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fe.log")
	body := strings.Join([]string{
		"[2026-12-12 00:13:30.000] [info] (editorview) Send UpdateResourceByData to Unity spam",
		"[2026-12-12 00:13:31.000] [info] (editorview) $ C:\\Studio\\fccompile_external.exe -i Assets -o Temp",
		"[2026-12-12 00:13:32.500] [info] (editorview) fccompile exited with code 0",
		"[2026-12-12 00:13:33.500] [info] (editorview) RuntimeDataUrl: http://x",
		"[2026-12-12 00:13:35.000] [info] (editorview) load cache /packages/foo.pck",
		"[2026-12-12 00:13:36.000] [info] (editorview) build game now",
	}, "\n") + "\n"
	writeBytes(t, path, body)
	r, err := AnalyzeFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if r.Spawns != 1 || r.Lines != 6 || r.BuildGameLinesInFileLog != 1 {
		t.Fatalf("result = %+v", r)
	}
	if len(r.Segments) != 1 {
		t.Fatalf("segments = %v", r.Segments)
	}
	seg := r.Segments[0]
	if seg.DurS == nil || seg.DurS.String() != "1.5" {
		t.Fatalf("dur = %v", seg.DurS)
	}
	if seg.ExitToRuntimeS == nil || seg.ExitToRuntimeS.String() != "1.0" {
		t.Fatalf("exit_to_runtime = %v", seg.ExitToRuntimeS)
	}
	if seg.RuntimeToPackagesS == nil || seg.RuntimeToPackagesS.String() != "1.5" {
		t.Fatalf("runtime_to_packages = %v", seg.RuntimeToPackagesS)
	}
	if len(r.Signatures) != 1 || r.Signatures[0].Name != "Send UpdateResourceByData to Unity" || r.Signatures[0].Count != 1 {
		t.Fatalf("signatures = %v", r.Signatures)
	}
}

func TestParityReport(t *testing.T) {
	cache := t.TempDir()
	writeBytes(t, filepath.Join(cache, "shadow-log.jsonl"), strings.Join([]string{
		`{"ts":"10:00:01","key12":"aaa111","verdict":"HIT","wrapper":"2.0.0"}`,
		`{"ts":"10:00:02","key12":"bbb222","verdict":"PASS","wrapper":"2.0.0"}`,
		`{"ts":"10:00:03","key12":"ccc333","verdict":"baseline-stored","wrapper":"2.0.0"}`,
	}, "\n")+"\n")
	writeBytes(t, filepath.Join(cache, "shadow-v2.jsonl"), strings.Join([]string{
		`{"ts":"2026-12-12T10:00:01+07:00","key12":"aaa111","verdict":"HIT","mode":"shadow"}`,
		`{"ts":"2026-12-12T10:00:02+07:00","key12":"bbb222","verdict":"fallback-x","wouldVerdict":"fallback-x","mode":"shadow","reasons":["hit:no-snapshot-for-key"]}`,
		`{"ts":"2026-12-12T10:00:03+07:00","key12":"ccc333","verdict":"HIT","wouldVerdict":"HIT","mode":"shadow"}`,
	}, "\n")+"\n")
	var out bytes.Buffer
	code := ParityReport(cache, "10:00:00", &out)
	if code != 0 {
		t.Fatalf("code=%d", code)
	}
	// PASS on v1 side is equiv (excluded from denominator); HIT agrees;
	// baseline-stored(full) vs HIT diverges -> 1/2 = 50.0%.
	if !strings.Contains(out.String(), "agreement: 1/2 = 50.0%") {
		t.Fatalf("agreement wrong:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "DIVERGE:") {
		t.Fatalf("divergence not reported:\n%s", out.String())
	}
}

func TestVerifyGIFHUD(t *testing.T) {
	home := t.TempDir()
	logs := filepath.Join(home, "AppData", "Roaming", "FE", "logs")
	writeBytes(t, filepath.Join(logs, "2026_12_11_1.log"), strings.Join([]string{
		"[2026-12-11 18:39:00.000] [info] Failed to create CustomUI early",
		"[2026-12-11 18:41:00.000] [info] Failed to create CustomUI late",
		"[2026-12-11 18:42:00.000] [info] load cache merged_image.pvr fetched",
	}, "\n")+"\n")
	cache := filepath.Join(home, "AppData", "Local", "craftland-fccompile-cache")
	writeBytes(t, filepath.Join(cache, "shadow-v2.jsonl"),
		"{\"ts\":\"2026-12-11T18:45:00+07:00\",\"verdict\":\"HIT\"}\n{\"ts\":\"2026-12-11T18:00:00+07:00\",\"verdict\":\"PASS\"}\n")

	var out bytes.Buffer
	code := VerifyGIFHUD(GifHUDOptions{Since: "18:40:00", Project: "PVZ", HomeDir: home, Out: &out})
	if code != 1 {
		t.Fatalf("hud failure present must exit 1, got %d out=\n%s", code, out.String())
	}
	if !strings.Contains(out.String(), "HUD failures in window: 1") {
		t.Fatalf("hud count wrong:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "PVR load-cache fetches in window: 1") {
		t.Fatalf("pvr count wrong:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "'HIT': 1") {
		t.Fatalf("verdicts wrong:\n%s", out.String())
	}

	// Clean window passes.
	out.Reset()
	code = VerifyGIFHUD(GifHUDOptions{Since: "19:00:00", Project: "PVZ", HomeDir: home, Out: &out})
	if code != 0 || !strings.Contains(out.String(), "PASS (zero HUD failures)") {
		t.Fatalf("clean window code=%d out=\n%s", code, out.String())
	}
}
