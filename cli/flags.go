package main

import (
	"flag"
	"os"
	"path/filepath"
)

var CliName = filepath.Base(os.Args[0])

// --- download ---

var FsDownload = flag.NewFlagSet("download", flag.ExitOnError)
var (
	dlType      = FsDownload.String("type", "model", "Repo type: model, dataset, space")
	dlRevision  = FsDownload.String("revision", "main", "Branch or revision")
	dlRemoteDir = FsDownload.String("remote-dir", "", "Download only this subfolder (e.g. 'data/train')")
	dlIgnore    = FsDownload.String("ignore", "", "Comma-separated glob patterns to ignore (e.g. '*.pt,*.ot')")
	dlWorkers   = FsDownload.Int("workers", 10, "Parallel connections per file")
)

// --- download-file ---

var fsDownloadFile = flag.NewFlagSet("download-file", flag.ExitOnError)
var (
	dfType     = fsDownloadFile.String("type", "model", "Repo type: model, dataset, space")
	dfRevision = fsDownloadFile.String("revision", "main", "Branch or revision")
	dfWorkers  = fsDownloadFile.Int("workers", 10, "Parallel connections")
)

// --- upload ---

var fsUpload = flag.NewFlagSet("upload", flag.ExitOnError)
var (
	ulType     = fsUpload.String("type", "model", "Repo type: model, dataset, space")
	ulMsg      = fsUpload.String("message", "Upload folder", "Commit message")
	ulPrefix   = fsUpload.String("prefix", "", "Remote directory prefix")
	ulNoCreate = fsUpload.Bool("no-create", false, "Disable auto-creation of missing repo")
)

// --- upload-file ---

var fsUploadFile = flag.NewFlagSet("upload-file", flag.ExitOnError)
var (
	ufType   = fsUploadFile.String("type", "model", "Repo type: model, dataset, space")
	ufMsg    = fsUploadFile.String("message", "Upload file", "Commit message")
	ufPrefix = fsUploadFile.String("prefix", "", "Remote directory")
)

// --- repo create ---

var fsRepoCreate = flag.NewFlagSet("repo create", flag.ExitOnError)
var (
	rcType    = fsRepoCreate.String("type", "model", "Repo type: model, dataset, space")
	rcPrivate = fsRepoCreate.Bool("private", false, "Make private")
	rcSdk     = fsRepoCreate.String("sdk", "", "Space SDK (gradio, streamlit, docker, static)")
)

// --- repo exists ---

var fsRepoExists = flag.NewFlagSet("repo exists", flag.ExitOnError)
var reType = fsRepoExists.String("type", "model", "Repo type: model, dataset, space")

// --- repo check-auth ---

var fsRepoCheckAuth = flag.NewFlagSet("repo check-auth", flag.ExitOnError)
var (
	caType  = fsRepoCheckAuth.String("type", "model", "Repo type: model, dataset, space")
	caWrite = fsRepoCheckAuth.Bool("write", false, "Check write access")
)

// --- repo move ---

var fsRepoMove = flag.NewFlagSet("repo move", flag.ExitOnError)
var rmType = fsRepoMove.String("type", "model", "Repo type: model, dataset, space")

// --- repo squash ---

var fsRepoSquash = flag.NewFlagSet("repo squash", flag.ExitOnError)
var (
	rsType = fsRepoSquash.String("type", "model", "Repo type: model, dataset, space")
	rsMsg  = fsRepoSquash.String("message", "Squash history", "Commit message")
)

// --- repo settings ---

var fsRepoSettings = flag.NewFlagSet("repo settings", flag.ExitOnError)
var (
	rstType    = fsRepoSettings.String("type", "model", "Repo type: model, dataset, space")
	rstPrivate = fsRepoSettings.String("private", "", "true or false")
	rstGated   = fsRepoSettings.String("gated", "", "true, false, or auto")
)

// --- repo info ---

var fsRepoInfo = flag.NewFlagSet("repo info", flag.ExitOnError)
var riType = fsRepoInfo.String("type", "model", "Repo type: model, dataset, space")

// --- space restart ---

var fsSpaceRestart = flag.NewFlagSet("space restart", flag.ExitOnError)
var srFactory = fsSpaceRestart.Bool("factory", false, "Full factory rebuild")

// --- space logs ---

var fsSpaceLogs = flag.NewFlagSet("space logs", flag.ExitOnError)
var (
	slBuild  = fsSpaceLogs.Bool("build", false, "Show build logs instead of run logs")
	slFollow = fsSpaceLogs.Bool("follow", false, "Follow log stream continuously")
)

// --- space secret-add ---

var fsSpaceSecretAdd = flag.NewFlagSet("space secret-add", flag.ExitOnError)
var ssaDesc = fsSpaceSecretAdd.String("desc", "", "Description")

// --- space var-add ---

var fsSpaceVarAdd = flag.NewFlagSet("space var-add", flag.ExitOnError)
var svaDesc = fsSpaceVarAdd.String("desc", "", "Description")

// cmdInfo encapsulates the metadata, usage instructions, and flag configuration
// for a CLI subcommand.
type cmdInfo struct {
	name  string
	usage string
	desc  string
	fs    *flag.FlagSet
}

// repoSubcmds defines the available subcommands for repository management operations.
var repoSubcmds = []cmdInfo{
	{"create", "<repo_id> [flags]", "Create a new repository", fsRepoCreate},
	{"exists", "<repo_id> [flags]", "Check if a repository exists", fsRepoExists},
	{"check-auth", "<repo_id> [flags]", "Check your read/write permissions", fsRepoCheckAuth},
	{"move", "<from_id> <to_id> [flags]", "Rename or transfer a repository", fsRepoMove},
	{"squash", "<repo_id> [flags]", "Squash all commits into one", fsRepoSquash},
	{"settings", "<repo_id> [flags]", "Update repository settings (private, gated)", fsRepoSettings},
	{"info", "<repo_id> [flags]", "Show repository info and file list", fsRepoInfo},
}

// spaceSubcmds defines the available subcommands for managing Space runtimes,
// secrets, and variables.
var spaceSubcmds = []cmdInfo{
	{"runtime", "<repo_id>", "Get current runtime info (hardware, stage)", nil},
	{"pause", "<repo_id>", "Pause the Space", nil},
	{"restart", "<repo_id> [flags]", "Restart the Space container", fsSpaceRestart},
	{"logs", "<repo_id> [flags]", "Stream logs from the container", fsSpaceLogs},
	{"vars", "<repo_id>", "List public variables", nil},
	{"secret-add", "<repo_id> <key> <value> [flags]", "Add or update a secret", fsSpaceSecretAdd},
	{"secret-rm", "<repo_id> <key>", "Remove a secret", nil},
	{"var-add", "<repo_id> <key> <value> [flags]", "Add or update a public variable", fsSpaceVarAdd},
	{"var-rm", "<repo_id> <key>", "Remove a public variable", nil},
}
