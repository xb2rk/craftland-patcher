package analyze

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// GifProjectDir maps the --project choices to their project roots.
func GifProjectDir(choice string) string {
	if choice == "DigAPet" {
		return filepath.FromSlash("D:/Craftland Projects/DigAPet")
	}
	return filepath.FromSlash("D:/Craftland Projects/PlantsVsZombiesFCC-ui-sync-qa")
}

func logLineTS(line string) string {
	if len(line) > 20 && line[0] == '[' && isDigits(line[1:5]) {
		return line[1:20]
	}
	return ""
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

type orderedCounter struct {
	order  []string
	counts map[string]int
}

func newOrderedCounter() *orderedCounter { return &orderedCounter{counts: map[string]int{}} }

func (c *orderedCounter) add(k string) {
	if c.counts[k] == 0 {
		c.order = append(c.order, k)
	}
	c.counts[k]++
}

func (c *orderedCounter) dictRepr() string {
	var parts []string
	for _, k := range c.order {
		parts = append(parts, fmt.Sprintf("%s=%d", quoteStr(k), c.counts[k]))
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// GifHUDOptions configures VerifyGIFHUD.
type GifHUDOptions struct {
	Since      string // HH:MM:SS on 2026-12-11
	Project    string // PVZ | DigAPet (see GifProjectDir)
	ProjectDir string // explicit override (additive convenience)
	HomeDir    string // injectable home for tests; default os.UserHomeDir
	Out        io.Writer
}

// VerifyGIFHUD counts HUD failures and PVR fetches in FE logs at/after
// the window, checks the PVR file state, and summarises wrapper
// verdicts. Returns 0 iff HUD failures == 0 (1 otherwise, 2 on IO setup errors).
func VerifyGIFHUD(opts GifHUDOptions) int {
	out := opts.Out
	if out == nil {
		out = io.Discard
	}
	home := opts.HomeDir
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	since := opts.Since
	if since == "" {
		since = "18:40:00"
	}
	projectChoice := opts.Project
	if projectChoice == "" {
		projectChoice = "PVZ"
	}
	sinceFull := "2026-12-11 " + since
	feDir := filepath.Join(home, "AppData", "Roaming", "FE", "logs")
	entries, err := os.ReadDir(feDir)
	if err != nil {
		fmt.Fprintf(out, "ERROR: cannot read FE logs dir %s: %v\n", feDir, err)
		return 2
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	hud := 0
	hudFirst := ""
	pvrLoads := 0
	for _, name := range names {
		if !strings.Contains(name, "2026_12_11") {
			continue
		}
		data, rerr := os.ReadFile(filepath.Join(feDir, name))
		if rerr != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			ts := logLineTS(line)
			if ts == "" || ts < sinceFull {
				continue
			}
			if strings.Contains(line, "Failed to create CustomUI") || strings.Contains(line, "HudAssetID is empty") {
				hud++
				if hudFirst == "" {
					short := line
					if runes := []rune(short); len(runes) > 160 {
						short = string(runes[:160])
					}
					hudFirst = ts + " " + short
				}
			}
			if strings.Contains(line, "merged_image.pvr") && strings.Contains(line, "load cache") {
				pvrLoads++
			}
		}
	}
	proj := opts.ProjectDir
	if proj == "" {
		proj = GifProjectDir(projectChoice)
	}
	pvr := filepath.Join(proj, "Cache", "Atlas", "a-an28uud65d5-mwly49ni-ns9japuir5", "WebGL", "merged_image.pvr")
	fmt.Fprintf(out, "window since: %s project: %s\n", sinceFull, projectChoice)
	fmt.Fprintf(out, "HUD failures in window: %d\n", hud)
	if hudFirst != "" {
		fmt.Fprintf(out, " first: %s\n", hudFirst)
	}
	fmt.Fprintf(out, "PVR load-cache fetches in window: %d\n", pvrLoads)
	if info, err := os.Stat(pvr); err == nil {
		data, _ := os.ReadFile(pvr)
		sum := sha256.Sum256(data)
		fmt.Fprintf(out, "PVR file: exists %d bytes sha16: %s\n", info.Size(), hex.EncodeToString(sum[:])[:16])
	} else {
		fmt.Fprintln(out, "PVR file: MISSING (editor will regenerate on GIF material creation)")
	}
	cache := filepath.Join(home, "AppData", "Local", "craftland-fccompile-cache")
	verdicts := newOrderedCounter()
	for _, name := range []string{"shadow-log.jsonl", "shadow-v2.jsonl"} {
		data, err := os.ReadFile(filepath.Join(cache, name))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var rec map[string]any
			if err := json.Unmarshal([]byte(line), &rec); err != nil {
				continue
			}
			ts, _ := rec["ts"].(string)
			t := ts
			if strings.Contains(ts, "T") {
				part := strings.SplitN(ts, "T", 2)[1]
				if len(part) > 8 {
					t = part[:8]
				} else {
					t = part
				}
			} else if len(ts) > 8 {
				t = ts[:8]
			}
			if t >= since {
				v := "(missing)"
				if s, ok := rec["verdict"].(string); ok {
					v = s
				}
				verdicts.add(v)
			}
		}
	}
	fmt.Fprintf(out, "wrapper verdicts in window: %s\n", verdicts.dictRepr())
	ok := hud == 0
	result := "PASS (zero HUD failures)"
	if !ok {
		result = "FAIL (HUD failures present)"
	}
	fmt.Fprintf(out, "RESULT: %s\n", result)
	if ok {
		return 0
	}
	return 1
}
