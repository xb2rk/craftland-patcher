package wrapper

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

// runner: delegation to the real compiler. Direct streams stdio
// untouched (delegate paths and shadow mode). Capture streams to stdio
// while keeping copies for snapshots (full compile). Runner is an
// interface so tests can fake the compiler (design doc 1.1).

// Runner abstracts real-compiler execution.
type Runner interface {
	Direct(realExe string, args []string, cwd string) int
	Capture(realExe string, args []string, cwd string) (int, []byte, []byte)
}

// launches counts production compiler process starts (parallel
// workers and stream retries included, failed starts excluded). The
// shadow-v2 record reports it as compilerCalls. Production invokes
// one wrapper process per request, so this resets per spawn.
var launches atomic.Int32

// runCompiler runs cmd and counts successful process starts.
func runCompiler(cmd *exec.Cmd) error {
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return err
	}
	launches.Add(1)
	finish := profileCompiler(cmd.Process.Pid, start)
	err := cmd.Wait()
	if finish != nil {
		finish(cmd.ProcessState)
	}
	return err
}

// execRunner is the production Runner. Nil fields default to the
// process stdio.
type execRunner struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

func (r execRunner) stdin() io.Reader {
	if r.Stdin != nil {
		return r.Stdin
	}
	return os.Stdin
}

func (r execRunner) stdout() io.Writer {
	if r.Stdout != nil {
		return r.Stdout
	}
	return os.Stdout
}

func (r execRunner) stderr() io.Writer {
	if r.Stderr != nil {
		return r.Stderr
	}
	return os.Stderr
}

// Direct runs the real compiler attached to our stdio.
func (r execRunner) Direct(realExe string, args []string, cwd string) int {
	cmd := exec.Command(realExe, args...)
	cmd.Dir = cwd
	cmd.Stdin = r.stdin()
	cmd.Stdout = r.stdout()
	cmd.Stderr = r.stderr()
	if err := runCompiler(cmd); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode()
		}
		return 1
	}
	return 0
}

// Capture runs the real compiler, streaming output to our stdio while
// capturing copies for the snapshot.
func (r execRunner) Capture(realExe string, args []string, cwd string) (int, []byte, []byte) {
	cmd := exec.Command(realExe, args...)
	cmd.Dir = cwd
	cmd.Stdin = r.stdin()
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = io.MultiWriter(r.stdout(), &outBuf)
	cmd.Stderr = io.MultiWriter(r.stderr(), &errBuf)
	code := 0
	if err := runCompiler(cmd); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			code = 1
		}
	}
	return code, outBuf.Bytes(), errBuf.Bytes()
}

func defaultRunner() execRunner {
	return execRunner{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
}

// delegateDirect runs the real compiler attached directly to our stdio
// (v1 signature, kept).
func delegateDirect(realExe string, args []string, cwd string) int {
	return defaultRunner().Direct(realExe, args, cwd)
}

// delegateCapture runs the real compiler capturing output (v1
// signature, kept).
func delegateCapture(realExe string, args []string, cwd string) (int, []byte, []byte) {
	return defaultRunner().Capture(realExe, args, cwd)
}

type rootPrep struct {
	path    string
	existed bool
	old     []byte
}

// prepRoot copies editorGen .fcc streams to the project root and
// records undo info for cleanRoot (v1 port).
func prepRoot(cwd, egenAbs string) []rootPrep {
	waitStableEgen(egenAbs)
	entries, err := os.ReadDir(egenAbs)
	if err != nil {
		return nil
	}
	var preps []rootPrep
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".fcc") {
			continue
		}
		dst := filepath.Join(cwd, e.Name())
		data, err2 := os.ReadFile(filepath.Join(egenAbs, e.Name()))
		if err2 != nil {
			continue
		}
		rp := rootPrep{path: dst}
		if old, err3 := os.ReadFile(dst); err3 == nil {
			rp.existed = true
			rp.old = old
		}
		if err2 := os.WriteFile(dst, data, 0o644); err2 != nil {
			continue
		}
		preps = append(preps, rp)
	}
	if len(preps) > 0 {
		logf("prepared %d root .fcc stream(s)", len(preps))
	}
	return preps
}

// copyTempFCConfig mirrors the editor-generated
// Temp/UGCLanguage/fcconfig.json (absolute CorePath) into an iso
// staging dir. Without it the isolated compiler cannot resolve
// builtin type registrations from CorePath and allocates custom
// UIDs instead (observed: string return type -> unnamed rtype
// 100943, breaking added-graph seeding; 2026-12-13 A/B). No-op
// when the source project has no Temp fcconfig (tests).
func copyTempFCConfig(cwd, isoDir string) {
	src := filepath.Join(cwd, "Temp", "UGCLanguage", fcConfigName)
	data, err := os.ReadFile(src)
	if err != nil {
		return
	}
	dst := filepath.Join(isoDir, "Temp", "UGCLanguage", fcConfigName)
	_ = os.MkdirAll(filepath.Dir(dst), 0o755)
	_ = os.WriteFile(dst, data, 0o644)
}

// cleanRoot undoes prepRoot: restores overwritten root files or
// removes created ones.
func cleanRoot(preps []rootPrep) {
	for i := len(preps) - 1; i >= 0; i-- {
		if preps[i].existed {
			_ = os.WriteFile(preps[i].path, preps[i].old, 0o644)
		} else {
			_ = os.Remove(preps[i].path)
		}
	}
}

// waitStableEgen waits until the editorGen .fcc set stops changing
// (or timeout) so prepRoot copies a settled generation.
func waitStableEgen(egenAbs string) {
	deadline := time.Now().Add(waitStableEgenTimeout)
	prev := ""
	for {
		sig := egenSignature(egenAbs)
		if sig != "" && sig == prev {
			return
		}
		prev = sig
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(waitStableEgenPoll)
	}
}

// fullCompile compiles through the default runner: prepRoot, captured
// delegate, retry on "new file stream error" with 1s/2.5s backoff,
// cleanRoot (v1 port).
func fullCompile(realExe string, args []string, cwd, egenAbs string) (int, []byte, []byte) {
	return fullCompileWithRunner(defaultRunner(), realExe, args, cwd, egenAbs)
}

// fullCompileWithRunner is fullCompile over an explicit Runner
// (fake-compiler tests).
func fullCompileWithRunner(r Runner, realExe string, args []string, cwd, egenAbs string) (int, []byte, []byte) {
	created := prepRoot(cwd, egenAbs)
	code, outBuf, errBuf := r.Capture(realExe, args, cwd)
	backoffs := []time.Duration{fullCompileStreamRetryBackoff1, fullCompileStreamRetryBackoff2}
	for attempt := 0; code != 0 && attempt < len(backoffs); attempt++ {
		combined := append(append([]byte{}, outBuf...), errBuf...)
		if !bytes.Contains(combined, []byte("new file stream error")) {
			break
		}
		logf("stream error (attempt %d failed); waiting, re-preparing, retrying", attempt+1)
		time.Sleep(backoffs[attempt])
		created = append(created, prepRoot(cwd, egenAbs)...)
		c2, o2, e2 := r.Capture(realExe, args, cwd)
		outBuf = append(outBuf, o2...)
		errBuf = append(errBuf, e2...)
		code = c2
	}
	cleanRoot(created)
	return code, outBuf, errBuf
}
