package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/imbecility/go-huggingface-hub/hfhub"
)

// barWidth defines the width of the progress bar in characters.
const barWidth = 28

// fileState tracks the progress of a file transfer.
type fileState struct {
	total     int64
	started   time.Time
	lastPrint time.Time
}

// exitOnErr terminates the process with an error message if a non-nil error is encountered.
func exitOnErr(err error, msg string) {
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "\n[❌] %s: %v\n", msg, err)
		os.Exit(1)
	}
}

// checkValidRepoType validates and normalizes the repository type string,
// terminating the process if the type is unsupported.
func checkValidRepoType(rt string) string {
	lower := strings.ToLower(strings.TrimSpace(rt))
	switch lower {
	case "model", "dataset", "space":
		return lower
	default:
		_, _ = fmt.Fprintf(os.Stderr, "[❌] Invalid repo type '%s'. Allowed: model, dataset, space.\n", rt)
		os.Exit(1)
	}
	return ""
}

// requireArgs asserts that a minimum number of non-empty positional arguments
// are present in the flag set, printing usage instructions and terminating
// the process on failure.
func requireArgs(fs *flag.FlagSet, count int, usageLine string) {
	ok := fs.NArg() >= count
	if ok {
		for i := 0; i < count; i++ {
			if strings.TrimSpace(fs.Arg(i)) == "" {
				ok = false
				break
			}
		}
	}
	if !ok {
		_, _ = fmt.Fprintf(os.Stderr, "\n[❌] Missing or empty required arguments.\n\nUsage:\n  %s\n\nFlags:\n", usageLine)
		fs.PrintDefaults()
		os.Exit(1)
	}
}

// setupUsage configures the usage function of a flag set to display
// a custom description and command-line usage format.
func setupUsage(fs *flag.FlagSet, desc, usageLine string) {
	fs.Usage = func() {
		fmt.Printf("\n%s\n\nUsage:\n  %s\n\nFlags:\n", desc, usageLine)
		fs.PrintDefaults()
	}
}

// buildProgressCallback constructs a thread-safe progress callback that renders
// an in-place progress bar with speed readout for each file being transferred.
func buildProgressCallback() hfhub.ProgressCallback {
	var mu sync.Mutex

	states := map[string]*fileState{}
	var activePath string // path currently occupying the overwriteable line

	renderBar := func(done, total int64, elapsed float64) string {
		pct := float64(done) / float64(total) * 100
		filled := int(float64(barWidth) * float64(done) / float64(total))
		if filled > barWidth {
			filled = barWidth
		}
		bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
		doneMB := float64(done) / 1024 / 1024
		totMB := float64(total) / 1024 / 1024

		speed := ""
		if elapsed > 0.5 {
			mbps := float64(done) / elapsed / 1024 / 1024
			if mbps >= 1000 {
				speed = fmt.Sprintf("  %.2f GB/s", mbps/1024)
			} else {
				speed = fmt.Sprintf("  %.1f MB/s", mbps)
			}
		}
		// trailing spaces clear leftover characters from a previously longer line
		return fmt.Sprintf("\r  [%s] %5.1f%%  %.1f / %.1f MB%s     ",
			bar, pct, doneMB, totMB, speed)
	}

	clearActive := func() {
		if activePath != "" {
			fmt.Println()
			activePath = ""
		}
	}

	return func(ev hfhub.ProgressEvent) {
		mu.Lock()
		defer mu.Unlock()

		switch ev.Action {
		case hfhub.ActionDiscover:
			clearActive()
			fmt.Printf("[ℹ] %s\n", ev.Message)

		case hfhub.ActionStart:
			if activePath != "" && activePath != ev.Path {
				clearActive()
			}
			states[ev.Path] = &fileState{total: ev.TotalBytes, started: time.Now()}
			if ev.TotalBytes > 0 {
				fmt.Printf("[⏳] %s  (%.2f MB)\n", ev.Path, float64(ev.TotalBytes)/1024/1024)
			} else {
				fmt.Printf("[⏳] %s\n", ev.Path)
			}

		case hfhub.ActionUpdate:
			st, ok := states[ev.Path]
			if !ok || st.total <= 0 {
				return
			}
			now := time.Now()
			if now.Sub(st.lastPrint) < 100*time.Millisecond {
				return
			}
			st.lastPrint = now

			if activePath != ev.Path {
				if activePath != "" {
					fmt.Println() // seal previous file's progress line
				}
				activePath = ev.Path
			}
			fmt.Print(renderBar(ev.BytesDone, st.total, time.Since(st.started).Seconds()))

		case hfhub.ActionDone:
			st, ok := states[ev.Path]
			if activePath == ev.Path {
				if ok && st.total > 0 {
					// ensure the bar reaches 100% before moving on
					fmt.Print(renderBar(st.total, st.total, time.Since(st.started).Seconds()))
				}
				fmt.Println()
				activePath = ""
			}
			fmt.Printf("[✅] %s\n", ev.Path)
			delete(states, ev.Path)

		case hfhub.ActionError:
			if activePath == ev.Path {
				fmt.Println()
				activePath = ""
			}
			_, _ = fmt.Fprintf(os.Stderr, "[❌] %s: %v\n", ev.Path, ev.Error)
			delete(states, ev.Path)
		}
	}
}
