package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"strings"
)

// dividerBold represents a thick horizontal separator line used in terminal output formatting.
var dividerBold = strings.Repeat("═", 76)

// dividerLight represents a thin horizontal separator line used in terminal output formatting.
var dividerLight = strings.Repeat("─", 76)

// flagDefaults captures and returns the default flag settings from a FlagSet as a string.
func flagDefaults(fs *flag.FlagSet) string {
	var buf bytes.Buffer
	fs.SetOutput(&buf)
	fs.PrintDefaults()
	fs.SetOutput(os.Stderr)
	return buf.String()
}

// cmdSection formats and returns a structured help section for a specific command, including its description, usage, and flags.
func cmdSection(name, desc, usage string, fs *flag.FlagSet) string {
	var sb strings.Builder
	sb.WriteString(boldWhite(name) + "\n")
	sb.WriteString("  " + desc + "\n\n")
	sb.WriteString("  " + dimOrange("Usage:") + "\n")
	for _, line := range strings.Split(usage, "\n") {
		sb.WriteString("    " + cmd(strings.TrimLeft(line, " \t")) + "\n")
	}
	if fs != nil {
		if defaults := flagDefaults(fs); defaults != "" {
			sb.WriteString("\n  " + dimOrange("Flags:") + "\n")
			for _, line := range strings.Split(strings.TrimRight(colorizeFlags(defaults), "\n"), "\n") {
				sb.WriteString("  " + line + "\n")
			}
		}
	}
	sb.WriteString("\n")
	return sb.String()
}

// paddedRow aligns a colored string to a target column width based on its uncolored length to prevent ANSI escape codes from breaking layout alignment.
func paddedRow(coloredName, plainName string, col int) string {
	pad := col - len(plainName)
	if pad < 1 {
		pad = 1
	}
	return coloredName + strings.Repeat(" ", pad)
}

// printGroupHelp writes a summarized help menu for a specific subcommand group to standard output.
func printGroupHelp(group, groupDesc string, subs []cmdInfo) {
	n := CliName
	fmt.Printf("%s %s\n  %s\n\n", dimOrange("Command group:"), boldWhite(group), groupDesc)
	fmt.Printf("%s\n  %s\n\n", dimOrange("Usage:"), cmd(n+" "+group+" <subcommand> [args] [options]"))
	fmt.Println(dimOrange("Subcommands:"))
	for _, s := range subs {
		fmt.Printf("  %s%s\n", paddedRow(cyan(s.name), s.name, 14), s.desc)
	}
	fmt.Printf("\nRun '%s' to see specific options.\n", cmd(n+" "+group+" <subcommand> -h"))
}

// groupSection constructs and returns a formatted manual section for a subcommand group, detailing all its subcommands.
func groupSection(group, groupDesc string, subs []cmdInfo) string {
	n := CliName
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("%s %s\n  %s\n\n",
		dimOrange("Command group:"), boldWhite(group), groupDesc))
	sb.WriteString(fmt.Sprintf("%s\n  %s\n\n",
		dimOrange("Usage:"), cmd(n+" "+group+" <subcommand> [args] [options]")))
	for _, s := range subs {
		usage := fmt.Sprintf("%s %s %s %s", n, group, s.name, s.usage)
		sb.WriteString(cmdSection(s.name, s.desc, usage, s.fs))
	}
	sb.WriteString(fmt.Sprintf("Run '%s' to see specific options.\n",
		cmd(n+" "+group+" <subcommand> -h")))
	return sb.String()
}

// rootHelp generates and returns the colorized root help text displaying the main commands of the CLI.
func rootHelp() string {
	type entry struct{ name, desc string }
	entries := []entry{
		{"download", "Download a complete repository or folder"},
		{"download-file", "Download a single file"},
		{"upload", "Upload a folder content"},
		{"upload-file", "Upload a single file"},
		{"repo", "Manage repositories (create, settings, squash, move, etc.)"},
		{"space", "Manage Spaces (runtime, pause, restart, secrets, logs)"},
	}
	var sb strings.Builder
	sb.WriteString(bold("Hugging Face Hub CLI") + "\n\n")
	sb.WriteString(dimOrange("Usage:") + "\n")
	sb.WriteString("  " + cmd(CliName+" <command> [arguments] [options]") + "\n\n")
	sb.WriteString(dimOrange("Commands:") + "\n")
	for _, e := range entries {
		sb.WriteString("  " + paddedRow(cyan(e.name), e.name, 16) + e.desc + "\n")
	}
	sb.WriteString(fmt.Sprintf("\nRun '%s' for more details on a specific command.\n",
		cmd(CliName+" <command> -h")))
	return sb.String()
}

// PrintRootHelp outputs the root help text to standard output.
func PrintRootHelp() { fmt.Print(rootHelp()) }

// PrintFullManual outputs the complete CLI manual, including all command groups, subcommands, and flags, to standard output.
func PrintFullManual() {
	n := CliName
	boldDiv := bold(dividerBold)
	lightDiv := dimOrange(dividerLight)

	type section struct{ title, body string }
	sections := []section{
		{
			"FILE TRANSFER",
			cmdSection("download", "Download a complete repository or a specific subfolder.",
				n+" download <repo_id> <local_folder> [flags]", FsDownload) +
				cmdSection("download-file",
					"Download a single file using parallel chunks.\n"+
						"  Accepts a full HF URL, a short owner/repo/path ref, or repo_id + remote_path.",
					n+" download-file (<url>|<owner/repo/path>) [local_path] [flags]\n"+
						n+" download-file <repo_id> <remote_path> <local_path> [flags]",
					fsDownloadFile) +
				cmdSection("upload", "Upload all files from a local folder to a Hub repository.",
					n+" upload <local_folder> <repo_id> [flags]", fsUpload) +
				cmdSection("upload-file", "Upload a single file to a Hub repository.",
					n+" upload-file <local_file> <repo_id> [flags]", fsUploadFile),
		},
		{
			"REPOSITORIES",
			groupSection("repo", "Manage repositories on the Hub.", repoSubcmds),
		},
		{
			"SPACES",
			groupSection("space", "Manage Spaces on the Hub.", spaceSubcmds),
		},
	}

	fmt.Println(boldDiv)
	fmt.Println(centerText(bold("HUGGING FACE HUB CLI - FULL MANUAL"), 76))
	fmt.Println(boldDiv)
	fmt.Println()
	fmt.Print(rootHelp())
	for _, s := range sections {
		fmt.Println(lightDiv)
		fmt.Println(centerText(bold(s.title), 76))
		fmt.Println(lightDiv)
		fmt.Println()
		fmt.Print(s.body)
	}
	fmt.Println(boldDiv)
	fmt.Printf("Tip: run '%s' to see all flags for a specific command.\n",
		cmd(n+" <command> -h"))
	fmt.Println(boldDiv)
}

// centerText returns a string padded with leading spaces to center it within the specified visual width.
func centerText(s string, width int) string {
	pad := (width - visibleLen(s)) / 2
	if pad < 0 {
		pad = 0
	}
	return strings.Repeat(" ", pad) + s
}
