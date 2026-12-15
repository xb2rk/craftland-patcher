// Package runtimecfg shares parallel compiler settings between crafttool and fcwrap.
package runtimecfg

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
)

const MaxWorkers = 4
const ParallelEnv = "FCC_V2_PARALLEL_ISO"
const WorkersEnv = "FCC_V2_PARALLEL_WORKERS"

// Nil fields inherit the build defaults.
type Options struct {
	GCTrace   *bool   `json:"gcTrace,omitempty"`
	CPUPolicy *string `json:"cpuPolicy,omitempty"`
	Parallel  *bool   `json:"parallel,omitempty"`
	Workers   *int    `json:"workers,omitempty"`
}

func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "craftland-patcher", "runtime.json"), nil
}

func (o Options) Validate() error {
	if o.CPUPolicy != nil && !ValidCPU(*o.CPUPolicy) {
		return fmt.Errorf("cpu-policy must be system, auto or performance")
	}
	if o.Workers != nil && (*o.Workers < 1 || *o.Workers > MaxWorkers) {
		return fmt.Errorf("workers must be 1..%d", MaxWorkers)
	}
	return nil
}

func ValidCPU(s string) bool { return s == "system" || s == "auto" || s == "performance" }

// CPU settings never require the runtime configuration to exist.
func Current() Options {
	if path, err := Path(); err == nil {
		if o, err := Load(path); err == nil {
			return o
		}
	}
	return Options{}
}

func (o Options) CPU() string {
	if o.CPUPolicy != nil {
		return *o.CPUPolicy
	}
	return "system"
}

func (o Options) TraceGC() bool { return o.GCTrace != nil && *o.GCTrace }

func Load(path string) (Options, error) {
	var o Options
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return o, nil
	}
	if err != nil {
		return o, err
	}
	if err = json.Unmarshal(data, &o); err != nil {
		return Options{}, err
	}
	return o, o.Validate()
}

func Save(path string, o Options) error {
	if err := o.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(o, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "runtime-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(append(data, '\n'))
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}

// Effective applies user settings then per-process overrides. Invalid inputs
// disable parallel compilation without blocking a normal sequential build.
func Effective(enabled bool, workers int) (bool, int) { return Options{}.Resolve(enabled, workers) }

// Resolve applies explicit spawn flags last, including explicit false.
func (flags Options) Resolve(enabled bool, workers int) (bool, int) {
	path, err := Path()
	if err != nil {
		return false, 1
	}
	opts, err := Load(path)
	if err != nil {
		return false, 1
	}
	if opts.Parallel != nil {
		enabled = *opts.Parallel
	}
	if opts.Workers != nil {
		workers = *opts.Workers
	}
	if value, ok := os.LookupEnv(ParallelEnv); ok {
		enabled = value == "1"
	}
	if value, ok := os.LookupEnv(WorkersEnv); ok {
		workers, _ = strconv.Atoi(value)
	}
	if flags.Parallel != nil {
		enabled = *flags.Parallel
	}
	if flags.Workers != nil {
		workers = *flags.Workers
	}
	if workers < 1 || workers > MaxWorkers {
		return false, 1
	}
	workers = min(workers, runtime.NumCPU())
	return enabled && workers > 1, workers
}
