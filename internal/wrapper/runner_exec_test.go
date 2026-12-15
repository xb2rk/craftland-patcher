package wrapper

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// Tests for the REAL exec-backed Runner (execRunner), which previously had
// 0% in-process coverage — only the fake Runner was tested. The child
// process is this test binary itself re-executed with a helper flag
// (TestHelperProcess pattern), so no external fixture is needed.

// TestHelperProcess is the child-process entry point for runner tests.
// It is a no-op in normal test runs.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("FCC_TEST_HELPER") == "" {
		return
	}
	// Args after "--": mode, then payloads.
	all := os.Args
	rest := []string{}
	for i, a := range all {
		if a == "--" && i+1 < len(all) {
			rest = all[i+1:]
			break
		}
	}
	mode := ""
	if len(rest) > 0 {
		mode = rest[0]
	}
	switch mode {
	case "echo-exit":
		// rest[1] = stdout text, rest[2] = stderr text, rest[3] = exit code digit.
		os.Stdout.WriteString(rest[1])
		os.Stderr.WriteString(rest[2])
		code := 0
		switch rest[3] {
		case "3":
			code = 3
		case "7":
			code = 7
		}
		os.Exit(code)
	case "sleep":
		// Used by no current test; kept minimal for future timeout tests.
		os.Exit(0)
	default:
		os.Exit(2)
	}
}

func helperArgs(t *testing.T, mode string, extra ...string) (string, []string) {
	t.Setenv("FCC_TEST_HELPER", "1")
	args := []string{"-test.run=TestHelperProcess", "--", mode}
	args = append(args, extra...)
	return os.Args[0], args
}

func TestExecRunnerDirectStreamsAndExitCode(t *testing.T) {
	exe, args := helperArgs(t, "echo-exit", "out-text\n", "err-text\n", "3")
	var outBuf, errBuf bytes.Buffer
	r := execRunner{Stdout: &outBuf, Stderr: &errBuf, Stdin: strings.NewReader("")}
	code := r.Direct(exe, args, ".")
	if code != 3 {
		t.Errorf("Direct exit = %d, want 3", code)
	}
	if outBuf.String() != "out-text\n" || errBuf.String() != "err-text\n" {
		t.Errorf("Direct streams = (%q,%q), want (out-text\\n, err-text\\n)",
			outBuf.String(), errBuf.String())
	}
}

func TestExecRunnerCaptureReturnsCopies(t *testing.T) {
	exe, args := helperArgs(t, "echo-exit", "cap-out", "cap-err", "7")
	var liveOut, liveErr bytes.Buffer
	r := execRunner{Stdout: &liveOut, Stderr: &liveErr, Stdin: strings.NewReader("")}
	code, out, errb := r.Capture(exe, args, ".")
	if code != 7 {
		t.Errorf("Capture exit = %d, want 7", code)
	}
	if string(out) != "cap-out" || string(errb) != "cap-err" {
		t.Errorf("Capture copies = (%q,%q), want (cap-out, cap-err)", out, errb)
	}
	if liveOut.String() != "cap-out" || liveErr.String() != "cap-err" {
		t.Errorf("Capture live streams = (%q,%q), want streamed too",
			liveOut.String(), liveErr.String())
	}
}

func TestExecRunnerMissingBinaryReturns1(t *testing.T) {
	r := execRunner{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}
	if code := r.Direct("fcwrap-definitely-missing-binary-xyz", nil, "."); code != 1 {
		t.Errorf("Direct missing binary exit = %d, want 1", code)
	}
	if code, _, _ := r.Capture("fcwrap-definitely-missing-binary-xyz", nil, "."); code != 1 {
		t.Errorf("Capture missing binary exit = %d, want 1", code)
	}
}

func TestDefaultRunnerAndDelegateWrappers(t *testing.T) {
	r := defaultRunner()
	if r.Stdout == nil || r.Stderr == nil || r.Stdin == nil {
		t.Error("defaultRunner must wire process stdio")
	}
	// delegateDirect uses the process stdio; verify only the exit code
	// path with a quiet helper (mode echo-exit with empty payloads).
	exe, args := helperArgs(t, "echo-exit", "", "", "0")
	if code := delegateDirect(exe, args, "."); code != 0 {
		t.Errorf("delegateDirect exit = %d, want 0", code)
	}
	if code := delegateDirect("fcwrap-definitely-missing-binary-xyz", nil, "."); code != 1 {
		t.Errorf("delegateDirect missing binary exit = %d, want 1", code)
	}
	// Capture with the same quiet helper: exit code and empty copies,
	// with stdout/stderr passed through to the runner's streams (the
	// v1 capturing wrapper's behaviour, now via execRunner directly).
	var liveOut, liveErr bytes.Buffer
	capRunner := execRunner{Stdout: &liveOut, Stderr: &liveErr, Stdin: strings.NewReader("")}
	code, out, errb := capRunner.Capture(exe, args, ".")
	if code != 0 {
		t.Errorf("Capture exit = %d, want 0", code)
	}
	if len(out) != 0 || len(errb) != 0 {
		t.Errorf("Capture copies = (%q,%q), want empty payloads", out, errb)
	}
	if liveOut.Len() != 0 || liveErr.Len() != 0 {
		t.Errorf("Capture live streams = (%q,%q), want empty payloads", liveOut.String(), liveErr.String())
	}
}

// delegateDirect runs the real compiler attached directly to our stdio
// (v1 signature, kept).
func delegateDirect(realExe string, args []string, cwd string) int {
	return defaultRunner().Direct(realExe, args, cwd)
}

// fullCompile compiles through the default runner: prepRoot, captured
// delegate, retry on "new file stream error" with 1s/2.5s backoff,
// cleanRoot (v1 port).
func fullCompile(realExe string, args []string, cwd, egenAbs string) (int, []byte, []byte) {
	return fullCompileWithRunner(defaultRunner(), realExe, args, cwd, egenAbs)
}
