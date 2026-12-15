package cli

import (
	"flag"
	"fmt"
	"strconv"

	"craftland/internal/runtimecfg"
)

func parallelFlags(fs *flag.FlagSet) func() (runtimecfg.Options, error) {
	parallel := fs.Bool("parallel", false, "enable independent incremental compiles")
	workers := fs.Int("workers", runtimecfg.MaxWorkers, "maximum parallel compiler processes (1..4)")
	return func() (runtimecfg.Options, error) {
		var o runtimecfg.Options
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "parallel":
				o.Parallel = parallel
			case "workers":
				o.Workers = workers
			}
		})
		return o, o.Validate()
	}
}

func updateConfig(o runtimecfg.Options, execute bool) error {
	if o.Parallel == nil && o.Workers == nil && o.CPUPolicy == nil && o.GCTrace == nil {
		return nil
	}
	path, err := runtimecfg.Path()
	if err != nil {
		return err
	}
	cfg, err := runtimecfg.Load(path)
	if err != nil {
		return err
	}
	if o.Parallel != nil {
		cfg.Parallel = o.Parallel
	}
	if o.Workers != nil {
		cfg.Workers = o.Workers
	}
	if o.CPUPolicy != nil {
		cfg.CPUPolicy = o.CPUPolicy
	}
	if o.GCTrace != nil {
		cfg.GCTrace = o.GCTrace
	}
	if err = cfg.Validate(); err != nil {
		return err
	}
	fmt.Printf("runtime settings %s (write=%v)\n", path, execute)
	if execute {
		return runtimecfg.Save(path, cfg)
	}
	return nil
}

func configSet(args []string) int {
	if len(args) != 2 {
		return fail("usage: crafttool config set parallel true|false / workers 1..4 / cpu-policy system|auto|performance / gc-trace true|false")
	}
	var o runtimecfg.Options
	switch args[0] {
	case "cpu-policy":
		o.CPUPolicy = &args[1]
	case "gc-trace":
		b, err := strconv.ParseBool(args[1])
		if err != nil {
			return fail("invalid gc-trace value")
		}
		o.GCTrace = &b
	case "parallel":
		b, err := strconv.ParseBool(args[1])
		if err != nil {
			return fail("invalid parallel value")
		}
		o.Parallel = &b
	case "workers":
		n, err := strconv.Atoi(args[1])
		if err != nil {
			return fail("invalid workers value")
		}
		o.Workers = &n
	default:
		return fail("unknown setting %q", args[0])
	}
	if err := updateConfig(o, true); err != nil {
		return fail("%v", err)
	}
	return 0
}

func configShow(args []string) int {
	if len(args) != 0 {
		return fail("usage: crafttool config show")
	}
	path, err := runtimecfg.Path()
	if err != nil {
		return fail("%v", err)
	}
	o, err := runtimecfg.Load(path)
	if err != nil {
		return fail("%v", err)
	}
	p, w := "inherit", "inherit"
	if o.Parallel != nil {
		p = strconv.FormatBool(*o.Parallel)
	}
	if o.Workers != nil {
		w = strconv.Itoa(*o.Workers)
	}
	enabled, n := runtimecfg.Effective(false, runtimecfg.MaxWorkers)
	fmt.Printf("cpu-policy=%s gc-trace=%t\n", o.CPU(), o.TraceGC())
	fmt.Printf("%s\nuser: parallel=%s workers=%s\nwith stock defaults and environment: parallel=%t workers=%d\n", path, p, w, enabled, n)
	return 0
}
