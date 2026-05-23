package main

import (
	"os"
	"regexp"
	"strings"

	"golang.org/x/term"
)

var (
	// reFlagLine matches the indentation, flag name, and optional type of a flag definition line.
	reFlagLine = regexp.MustCompile(`^(\s*)(-\S+)(\s+\S+)?(.*)$`)
	// reDefault matches the default value suffix in a flag description.
	reDefault = regexp.MustCompile(`(\(default\s+)("[^"]*"|[^)]+)(\))`)
)

// reAnsi matches ANSI escape sequences used for text formatting.
var reAnsi = regexp.MustCompile(`\033\[[0-9;]*m`)

// visibleLen returns the visual length of a string by excluding ANSI escape sequences.
func visibleLen(s string) int {
	return len(reAnsi.ReplaceAllString(s, ""))
}

// colorEnabled reports whether terminal color output is enabled.
// It respects standard environment variables, and falls back
// to checking if standard output is a terminal.
func colorEnabled() bool {
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		return false
	}
	if v := os.Getenv("COLORTERM"); v == "truecolor" || v == "24bit" {
		return true
	}
	if os.Getenv("FORCE_COLOR") != "" {
		return true
	}
	return term.IsTerminal(int(os.Stdout.Fd()))
}

var useColor = colorEnabled()

const (
	ansiReset     = "\033[0m"
	ansiBold      = "\033[1m"
	ansiDimOrange = "\033[38;05;180m"
	ansiDimGreen  = "\033[03;38;05;114m"
	ansiCyan      = "\033[36m"
	ansiYellow    = "\033[33m"
	ansiBlue      = "\033[38;05;74m"
	ansiCmdLine   = "\033[38;05;152;48;05;16m"
)

func bold(s string) string {
	if !useColor {
		return s
	}
	return ansiBold + s + ansiReset
}

func cyan(s string) string {
	if !useColor {
		return s
	}
	return ansiCyan + s + ansiReset
}

func yellow(s string) string {
	if !useColor {
		return s
	}
	return ansiYellow + s + ansiReset
}

func dimOrange(s string) string {
	if !useColor {
		return s
	}
	return ansiDimOrange + s + ansiReset
}

func dimGreen(s string) string {
	if !useColor {
		return s
	}
	return ansiDimGreen + s + ansiReset
}

func cmd(s string) string {
	if !useColor {
		return s
	}
	return ansiCmdLine + s + ansiReset
}

func boldWhite(s string) string {
	if !useColor {
		return s
	}
	return ansiBold + ansiBlue + s + ansiReset
}

// colorizeFlag applies ANSI color codes to a single line of flag output.
// It highlights the flag name, type, or default value if terminal coloring is enabled.
func colorizeFlag(line string) string {
	if !useColor {
		return line
	}
	// Строка флага: "  -type string"
	if m := reFlagLine.FindStringSubmatch(line); m != nil {
		indent := m[1]
		flag := m[2] // "-type"
		typ := m[3]  // " string" or ""
		rest := m[4] // everything else (usually empty on this line)
		return indent + cyan(flag) + dimGreen(typ) + rest
	}
	// description line with default: "        Branch or revision (default "main")"
	colored := reDefault.ReplaceAllStringFunc(line, func(s string) string {
		sub := reDefault.FindStringSubmatch(s)
		if sub == nil {
			return s
		}
		return dimOrange(sub[1]) + yellow(sub[2]) + dimOrange(sub[3])
	})
	return colored
}

// colorizeFlags processes a multiline string of flag defaults, colorizing each line individually.
func colorizeFlags(defaults string) string {
	lines := strings.Split(strings.TrimRight(defaults, "\n"), "\n")
	for i, line := range lines {
		lines[i] = colorizeFlag(line)
	}
	return strings.Join(lines, "\n")
}
