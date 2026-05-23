package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/imbecility/go-huggingface-hub/hfhub"
)

func main() {
	if len(os.Args) < 2 {
		PrintFullManual()
		os.Exit(0)
	}

	switch os.Args[1] {
	case "-h":
		PrintRootHelp()
		os.Exit(0)
	case "--help", "help", "-help":
		PrintFullManual()
		os.Exit(0)
	}

	client := hfhub.NewHubClient()
	command := os.Args[1]
	args := os.Args[2:]

	switch command {
	case "download":
		u := CliName + " download <repo_id> <local_folder> [flags]"
		setupUsage(FsDownload, "Download a complete repository or a specific subfolder.", u)
		_ = FsDownload.Parse(args)
		requireArgs(FsDownload, 2, u)

		var ignorePatterns []string
		if *dlIgnore != "" {
			ignorePatterns = strings.Split(*dlIgnore, ",")
		}
		err := client.DownloadFolder(
			FsDownload.Arg(0), checkValidRepoType(*dlType), *dlRevision,
			*dlRemoteDir, FsDownload.Arg(1),
			&hfhub.DownloadOptions{Concurrency: *dlWorkers, MaxRetries: 3, IgnorePatterns: ignorePatterns, OnProgress: buildProgressCallback()},
		)
		exitOnErr(err, "Download failed")
		fmt.Println("\n[🎉] Download completed!")

	case "download-file":
		u := CliName + " download-file (<url>|<owner/repo/path>) [local_path] [flags]\n" +
			CliName + " download-file <repo_id> <remote_path> <local_path> [flags]"
		setupUsage(fsDownloadFile,
			"Download a single file using parallel chunks.\n"+
				"  Accepts a full HF URL, a short owner/repo/path ref, or repo_id + remote_path.",
			u)
		_ = fsDownloadFile.Parse(args)

		if fsDownloadFile.NArg() < 1 {
			_, _ = fmt.Fprintf(os.Stderr, "\n[❌] Missing required arguments.\n\nUsage:\n  %s\n\nFlags:\n", u)
			fsDownloadFile.PrintDefaults()
			os.Exit(1)
		}

		var repoID, remotePath, localPath string
		revision := *dfRevision
		repoType := *dfType

		if isHFRef(fsDownloadFile.Arg(0)) {
			ref, refErr := parseHFFileRef(fsDownloadFile.Arg(0), *dfRevision)
			exitOnErr(refErr, "Invalid file reference")

			repoID = ref.repoID
			remotePath = ref.remotePath
			revision = ref.revision
			repoType = ref.repoType

			if fsDownloadFile.NArg() >= 2 && strings.TrimSpace(fsDownloadFile.Arg(1)) != "" {
				localPath = fsDownloadFile.Arg(1)
			} else {
				localPath = localNameFromRef(ref)
				fmt.Printf("[ℹ] Saving to: %s\n", localPath)
			}
		} else {
			requireArgs(fsDownloadFile, 3, u)
			repoID = fsDownloadFile.Arg(0)
			remotePath = fsDownloadFile.Arg(1)
			localPath = fsDownloadFile.Arg(2)
		}

		err := client.DownloadFileParallel(
			repoID, checkValidRepoType(repoType), revision,
			remotePath, localPath,
			&hfhub.DownloadOptions{Concurrency: *dfWorkers, MaxRetries: 3, OnProgress: buildProgressCallback()},
		)
		exitOnErr(err, "Download failed")
		fmt.Println("\n[🎉] File downloaded!")

	case "upload":
		u := CliName + " upload <local_folder> <repo_id> [flags]"
		setupUsage(fsUpload, "Upload all files from a local folder to a Hub repository.", u)
		_ = fsUpload.Parse(args)
		requireArgs(fsUpload, 2, u)

		err := client.UploadFolder(fsUpload.Arg(1), checkValidRepoType(*ulType), fsUpload.Arg(0), &hfhub.UploadOptions{
			CommitMessage: *ulMsg, AutoCreateRepo: !*ulNoCreate,
			PathInRepoPrefix: *ulPrefix, OnProgress: buildProgressCallback(),
		})
		exitOnErr(err, "Upload failed")
		fmt.Println("\n[🎉] Upload completed!")

	case "upload-file":
		u := CliName + " upload-file <local_file> <repo_id> [flags]"
		setupUsage(fsUploadFile, "Upload a single file to a Hub repository.", u)
		_ = fsUploadFile.Parse(args)
		requireArgs(fsUploadFile, 2, u)

		err := client.UploadFile(fsUploadFile.Arg(1), checkValidRepoType(*ufType), fsUploadFile.Arg(0), &hfhub.UploadOptions{
			CommitMessage: *ufMsg, AutoCreateRepo: true,
			PathInRepoPrefix: *ufPrefix, OnProgress: buildProgressCallback(),
		})
		exitOnErr(err, "Upload failed")
		fmt.Println("\n[🎉] File uploaded!")

	case "repo":
		if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
			printGroupHelp("repo", "Manage repositories on the Hub.", repoSubcmds)
			os.Exit(0)
		}
		handleRepoCmd(client, args)

	case "space":
		if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
			printGroupHelp("space", "Manage Spaces on the Hub.", spaceSubcmds)
			os.Exit(0)
		}
		handleSpaceCmd(client, args)

	default:
		_, _ = fmt.Fprintf(os.Stderr, "[❌] Unknown command: '%s'\n\n", command)
		PrintRootHelp()
		os.Exit(1)
	}
}
