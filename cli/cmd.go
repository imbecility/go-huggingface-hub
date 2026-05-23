package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/imbecility/go-huggingface-hub/hfhub"
)

// handleRepoCmd parses and executes repository-related subcommands.
// It routes the command-line arguments to the appropriate HubClient operations
// such as creating, moving, squashing, or updating repository settings.
func handleRepoCmd(c *hfhub.HubClient, args []string) {
	sub, rest := args[0], args[1:]

	if sub == "-h" || sub == "--help" {
		printGroupHelp("repo", "Manage repositories on the Hub.", repoSubcmds)
		os.Exit(0)
	}

	switch sub {
	case "create":
		u := CliName + " repo create <repo_id> [flags]"
		setupUsage(fsRepoCreate, "Create a new repository on the Hub.", u)
		_ = fsRepoCreate.Parse(rest)
		requireArgs(fsRepoCreate, 1, u)

		res, err := c.CreateRepo(fsRepoCreate.Arg(0), checkValidRepoType(*rcType),
			&hfhub.CreateRepoOptions{Private: *rcPrivate, Sdk: *rcSdk})
		exitOnErr(err, "Create repo failed")
		fmt.Printf("[🎉] Created: %s\n", res.URL)

	case "exists":
		u := CliName + " repo exists <repo_id> [flags]"
		setupUsage(fsRepoExists, "Check if a repository is accessible.", u)
		_ = fsRepoExists.Parse(rest)
		requireArgs(fsRepoExists, 1, u)

		exists, err := c.RepoExists(fsRepoExists.Arg(0), checkValidRepoType(*reType))
		exitOnErr(err, "Check failed")
		if exists {
			fmt.Printf("[✅] Repository '%s' exists.\n", fsRepoExists.Arg(0))
		} else {
			fmt.Printf("[ℹ] Repository '%s' does not exist.\n", fsRepoExists.Arg(0))
		}

	case "check-auth":
		u := CliName + " repo check-auth <repo_id> [flags]"
		setupUsage(fsRepoCheckAuth, "Verify token permissions for a repository.", u)
		_ = fsRepoCheckAuth.Parse(rest)
		requireArgs(fsRepoCheckAuth, 1, u)

		exitOnErr(c.AuthCheck(fsRepoCheckAuth.Arg(0), checkValidRepoType(*caType), *caWrite), "Access denied")
		fmt.Println("[✅] Access granted.")

	case "move":
		u := CliName + " repo move <from_id> <to_id> [flags]"
		setupUsage(fsRepoMove, "Rename or transfer a repository.", u)
		_ = fsRepoMove.Parse(rest)
		requireArgs(fsRepoMove, 2, u)

		exitOnErr(c.MoveRepo(fsRepoMove.Arg(0), fsRepoMove.Arg(1), checkValidRepoType(*rmType)), "Move failed")
		fmt.Printf("[✅] Moved '%s' → '%s'\n", fsRepoMove.Arg(0), fsRepoMove.Arg(1))

	case "squash":
		u := CliName + " repo squash <repo_id> [flags]"
		setupUsage(fsRepoSquash, "Squash all commits into one.", u)
		_ = fsRepoSquash.Parse(rest)
		requireArgs(fsRepoSquash, 1, u)

		cid, err := c.SuperSquash(fsRepoSquash.Arg(0), checkValidRepoType(*rsType), *rsMsg)
		exitOnErr(err, "Squash failed")
		fmt.Printf("[✅] Squashed. New commit: %s\n", cid)

	case "settings":
		u := CliName + " repo settings <repo_id> [flags]"
		setupUsage(fsRepoSettings, "Update repository visibility and gated access.", u)
		_ = fsRepoSettings.Parse(rest)
		requireArgs(fsRepoSettings, 1, u)

		settings := map[string]interface{}{}
		if *rstPrivate != "" {
			settings["private"] = *rstPrivate == "true"
		}
		if *rstGated != "" {
			settings["gated"] = *rstGated
		}
		if len(settings) == 0 {
			_, _ = fmt.Fprintln(os.Stderr, "[❌] Provide at least -private or -gated flag.")
			fsRepoSettings.Usage()
			os.Exit(1)
		}
		exitOnErr(c.UpdateRepoSettings(fsRepoSettings.Arg(0), checkValidRepoType(*rstType), settings), "Settings update failed")
		fmt.Println("[✅] Settings updated.")

	case "info":
		u := CliName + " repo info <repo_id> [flags]"
		setupUsage(fsRepoInfo, "Show repository metadata and file list.", u)
		_ = fsRepoInfo.Parse(rest)
		requireArgs(fsRepoInfo, 1, u)

		info, err := c.RepoInfo(fsRepoInfo.Arg(0), checkValidRepoType(*riType))
		exitOnErr(err, "Failed to fetch info")
		fmt.Printf("[ℹ] ID: %s\n[ℹ] Files: %d\n", info.ID, len(info.Siblings))
		for _, s := range info.Siblings {
			fmt.Printf("    • %s\n", s.Rfilename)
		}

	default:
		_, _ = fmt.Fprintf(os.Stderr, "[❌] Unknown repo subcommand: '%s'\n\n", sub)
		printGroupHelp("repo", "Manage repositories on the Hub.", repoSubcmds)
		os.Exit(1)
	}
}

// handleSpaceCmd parses and executes Space-related subcommands.
// It routes the command-line arguments to the appropriate HubClient operations
// such as managing runtimes, secrets, variables, and logs for Hugging Face Spaces.
func handleSpaceCmd(c *hfhub.HubClient, args []string) {
	sub, rest := args[0], args[1:]

	if sub == "-h" || sub == "--help" {
		printGroupHelp("space", "Manage Spaces on the Hub.", spaceSubcmds)
		os.Exit(0)
	}

	switch sub {
	case "runtime":
		u := CliName + " space runtime <repo_id>"
		fs := flag.NewFlagSet("space runtime", flag.ExitOnError)
		_ = fs.Parse(rest)
		requireArgs(fs, 1, u)

		rt, err := c.GetSpaceRuntime(fs.Arg(0))
		exitOnErr(err, "Failed to get runtime")
		fmt.Printf("[ℹ] Stage:    %s\n[ℹ] Hardware: %s  (requested: %s)\n",
			rt.Stage, rt.Hardware, rt.RequestedHardware)

	case "pause":
		u := CliName + " space pause <repo_id>"
		fs := flag.NewFlagSet("space pause", flag.ExitOnError)
		_ = fs.Parse(rest)
		requireArgs(fs, 1, u)

		_, err := c.PauseSpace(fs.Arg(0))
		exitOnErr(err, "Pause failed")
		fmt.Println("[✅] Space paused.")

	case "restart":
		u := CliName + " space restart <repo_id> [flags]"
		setupUsage(fsSpaceRestart, "Restart the Space container.", u)
		_ = fsSpaceRestart.Parse(rest)
		requireArgs(fsSpaceRestart, 1, u)

		_, err := c.RestartSpace(fsSpaceRestart.Arg(0), *srFactory)
		exitOnErr(err, "Restart failed")
		fmt.Println("[✅] Space restarted.")

	case "logs":
		u := CliName + " space logs <repo_id> [flags]"
		setupUsage(fsSpaceLogs, "Stream Space container logs.", u)
		_ = fsSpaceLogs.Parse(rest)
		requireArgs(fsSpaceLogs, 1, u)

		ch, err := c.FetchSpaceLogs(context.Background(), fsSpaceLogs.Arg(0), *slBuild, *slFollow)
		exitOnErr(err, "Failed to connect to logs")
		for line := range ch {
			fmt.Println(line)
		}

	case "vars":
		u := CliName + " space vars <repo_id>"
		fs := flag.NewFlagSet("space vars", flag.ExitOnError)
		_ = fs.Parse(rest)
		requireArgs(fs, 1, u)

		vars, err := c.GetSpaceVariables(fs.Arg(0))
		exitOnErr(err, "Failed to fetch variables")
		if len(vars) == 0 {
			fmt.Println("[ℹ] No public variables.")
			return
		}
		for k, v := range vars {
			if v.Description != "" {
				fmt.Printf("  %s = %s  (%s)\n", k, v.Value, v.Description)
			} else {
				fmt.Printf("  %s = %s\n", k, v.Value)
			}
		}

	case "secret-add":
		u := CliName + " space secret-add <repo_id> <key> <value> [flags]"
		setupUsage(fsSpaceSecretAdd, "Add or update a secret.", u)
		_ = fsSpaceSecretAdd.Parse(rest)
		requireArgs(fsSpaceSecretAdd, 3, u)

		exitOnErr(c.AddSpaceSecret(fsSpaceSecretAdd.Arg(0), fsSpaceSecretAdd.Arg(1), fsSpaceSecretAdd.Arg(2), *ssaDesc),
			"Failed to add secret")
		fmt.Println("[✅] Secret saved.")

	case "secret-rm":
		u := CliName + " space secret-rm <repo_id> <key>"
		fs := flag.NewFlagSet("space secret-rm", flag.ExitOnError)
		_ = fs.Parse(rest)
		requireArgs(fs, 2, u)

		exitOnErr(c.DeleteSpaceSecret(fs.Arg(0), fs.Arg(1)), "Failed to delete secret")
		fmt.Println("[✅] Secret removed.")

	case "var-add":
		u := CliName + " space var-add <repo_id> <key> <value> [flags]"
		setupUsage(fsSpaceVarAdd, "Add or update a public variable.", u)
		_ = fsSpaceVarAdd.Parse(rest)
		requireArgs(fsSpaceVarAdd, 3, u)

		exitOnErr(c.AddSpaceVariable(fsSpaceVarAdd.Arg(0), fsSpaceVarAdd.Arg(1), fsSpaceVarAdd.Arg(2), *svaDesc),
			"Failed to add variable")
		fmt.Println("[✅] Variable saved.")

	case "var-rm":
		u := CliName + " space var-rm <repo_id> <key>"
		fs := flag.NewFlagSet("space var-rm", flag.ExitOnError)
		_ = fs.Parse(rest)
		requireArgs(fs, 2, u)

		exitOnErr(c.DeleteSpaceVariable(fs.Arg(0), fs.Arg(1)), "Failed to delete variable")
		fmt.Println("[✅] Variable removed.")

	default:
		_, _ = fmt.Fprintf(os.Stderr, "[❌] Unknown space subcommand: '%s'\n\n", sub)
		printGroupHelp("space", "Manage Spaces on the Hub.", spaceSubcmds)
		os.Exit(1)
	}
}
