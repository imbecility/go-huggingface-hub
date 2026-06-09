<div align="center">

# 🤗 go-huggingface-hub (hfhub)

**Go client for the [Hugging Face Hub](https://huggingface.co) — usable as a library or a standalone CLI binary.**

[![Go 1.26+](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Go Report Card](https://goreportcard.com/badge/github.com/imbecility/go-huggingface-hub)](https://goreportcard.com/report/github.com/imbecility/go-huggingface-hub)

</div>

---

## Why Go instead of the official Python client?

> TL;DR: **Faster**, compact, and more production-ready.

The Python `huggingface_hub` library is great — but it carries the full weight of the Python runtime. This implementation trades that weight for native Go advantages that matter in production:

|                        | `huggingface_hub` (Python)     | `go-huggingface-hub` (this)                   |
|------------------------|--------------------------------|-----------------------------------------------|
| **Deployment**         | Requires Python + pip + venv   | Single static binary, zero deps               |
| **Startup time**       | 300 ms – 1 s (import overhead) | < 5 ms                                        |
| **Parallelism**        | Limited by the GIL             | True OS-level goroutine concurrency           |
| **Parallel downloads** | Optional, third-party          | Built-in chunked range requests               |
| **Memory model**       | Reference-counted heap         | Streaming I/O, constant memory                |
| **Type safety**        | Runtime `AttributeError`       | Compile-time type checking                    |
| **Cross-compilation**  | Not applicable                 | `GOOS=linux GOARCH=arm64 go build`            |
| **Library embedding**  | Python-only callers            | Any Go service or CLI                         |
| **Auth retry**         | Manual                         | Automatic: anonymous → token on 401/403       |
| **Dependencies**       | 20+ transitive packages        | `golang.org/x/term` (terminal detection only) |
| **CI/CD footprint**    | Docker layer with full Python  | Copy one binary                               |

Beyond raw network speed, the Go implementation is faster at *everything around the network call*: hashing files for LFS, scanning directory trees, dispatching goroutines for parallel chunk uploads, and rendering the progress bar — all without a GIL in the way.

For network operations, especially when downloading models and datasets, **hfhub** can practically “suck dry” both your internet connection and HuggingFace’s uplink for maximum throughput, making it significantly faster than the original Python `huggingface_hub` library with `httpx`.

---

## Features

- **Parallel chunked downloads** — HTTP Range requests split across N goroutines; falls back gracefully to sequential for small files or servers that don't advertise `Accept-Ranges`.
- **LFS-aware uploads** — preupload negotiation, single-PUT and multipart strategies, SHA-256 verification.
- **Auto-creates repositories** — if a target repo is missing and you hold a valid token, it is created transparently.
- **Anonymous → authenticated retry** — start without a token; on the first 401/403 the client loads `HF_TOKEN` and retries automatically.
- **Space management** — runtime info, pause, restart, factory reboot, SSE log streaming, secrets and variables CRUD.
- **Rich progress callbacks** — typed events (`start`, `update`, `done`, `error`, `discover`) with byte counts, suitable for TUIs and logging pipelines alike.
- **Full CLI** — every library operation exposed as a shell command with inline help.

---

## Requirements

- Go **1.26** or later.
- A `HF_TOKEN` environment variable for operations that require authentication (private repos, uploads, secrets).

---

## Installation

### As a library

```bash
go get github.com/imbecility/go-huggingface-hub/hfhub
```

### CLI binary

### Download the prepared binary

On the [releases page](https://github.com/imbecility/go-huggingface-hub/releases/latest) you can download the archive for the desired platform:

| direct download                                                                                                         |
|-------------------------------------------------------------------------------------------------------------------------|
| [Linux x64](https://github.com/imbecility/go-huggingface-hub/releases/latest/download/hfhub-linux-x64.tar.gz)                 |
| [Linux ARM](https://github.com/imbecility/go-huggingface-hub/releases/latest/download/hfhub-linux-arm.tar.gz)           |
| [macOS Apple Silicon](https://github.com/imbecility/go-huggingface-hub/releases/latest/download/hfhub-macos-arm.tar.gz) |
| [macOS Intel](https://github.com/imbecility/go-huggingface-hub/releases/latest/download/hfhub-macos-intel.tar.gz)       |
| [Windows x64](https://github.com/imbecility/go-huggingface-hub/releases/latest/download/hfhub-windows-x64.zip)          |
| [Windows ARM](https://github.com/imbecility/go-huggingface-hub/releases/latest/download/hfhub-windows-arm.zip)          |


### Build from source

```bash
git clone --depth 1 https://github.com/imbecility/go-huggingface-hub
cd go-huggingface-hub
go build -ldflags="-s -w -extldflags '-static'" -trimpath -o hfhub.exe ./cli

# or cross-compile on Linux for Windows
GOOS="windows" GOARCH="amd64" go build -ldflags="-s -w -extldflags '-static'" -trimpath -o hfhub.exe ./cli
# or cross-compile in Windows Powershell for Linux
$env:GOOS="linux" ;; $env:GOARCH="amd64" ;; go build -ldflags="-s -w -extldflags '-static'" -trimpath -o hfgo ./cli
```

---

## Library

### Quick start

```go
package main

import (
	"fmt"
	"os"

	"github.com/imbecility/go-huggingface-hub/hfhub"
)

func main() {
	// Installing a token for the test
	// os.Setenv("HF_TOKEN", "hf_FJa7tUJ5sV89Jbore5zjLrCPeAmMXkh4Zw")
	client := hfhub.NewHubClient() // reads HF_TOKEN from env, anonymous if unset

	info, err := client.ModelInfo("google/gemma-2b")
	if err != nil {
		panic(err)
	}
	fmt.Printf("Model %s has %d files\n", info.ID, len(info.Siblings))
}
```

### Authentication

`NewHubClient()` attempts to read `HF_TOKEN` from the environment. If the variable is absent the client starts in anonymous mode and automatically upgrades to authenticated on the first `401`/`403` response — so you rarely need to think about it.

```go
// Explicit anonymous client (never upgrades)
client := hfhub.NewHubClient()
client.Auth = nil

// Force authenticated from the start (fails fast if token is missing)

// Installing a token for the test
// os.Setenv("HF_TOKEN", "hf_FJa7tUJ5sV89Jbore5zjLrCPeAmMXkh4Zw")

auth, err := hfhub.EnsureAuth()
if err != nil {
    log.Fatal(err)
}
client := hfhub.NewHubClient()
client.Auth = auth
```

---

### Downloading

#### Download an entire repository

```go
client := hfhub.NewHubClient()

err := client.DownloadFolder(
    "google/gemma-2b",      // repo ID
    "model",                // repo type: "model" | "dataset" | "space"
    "main",                 // revision / branch / commit
    "",                     // remote subfolder ("" = repo root)
    "./gemma-2b",           // local destination
    &hfhub.DownloadOptions{
        Concurrency: 8,     // goroutines per file
        MaxRetries:  3,
    },
)
```

#### Download a subfolder only

```go
err := client.DownloadFolder(
    "HuggingFaceFW/fineweb-edu",
    "dataset",
    "main",
    "data/CC-MAIN-2024-10", // only this prefix
    "./fineweb-edu-cc2024",
    nil, // use defaults: 10 workers, 3 retries
)
```

#### Skip files by glob pattern

```go
err := client.DownloadFolder(
    "mistralai/Mistral-7B-v0.1",
    "model",
    "main",
    "",
    "./mistral-7b",
    &hfhub.DownloadOptions{
        Concurrency:    10,
        MaxRetries:     3,
		IgnorePatterns: []string{
        "*.bin",
        "*.pt", 
        "*.msgpack",
		"*.ckpt",
        "*fp16*",
        "logs/*",
        "README.md",
        },
    },
)
```

#### Download a single file (parallel chunks)

```go
err := client.DownloadFileParallel(
    "google/gemma-2b",
    "model",
    "main",
    "model-00001-of-00002.safetensors", // path inside repo
    "./model-00001-of-00002.safetensors",
    &hfhub.DownloadOptions{Concurrency: 16, MaxRetries: 5},
)
```

Files smaller than 5 MB, or served by hosts that don't support `Accept-Ranges`, are downloaded sequentially without any special handling. The switch is automatic.

#### Download with a live progress bar

```go
progress := func(ev hfhub.ProgressEvent) {
    switch ev.Action {
    case hfhub.ActionStart:
        fmt.Printf("⏳ %s  (%.1f MB)\n", ev.Path, float64(ev.TotalBytes)/1e6)
    case hfhub.ActionUpdate:
        pct := float64(ev.BytesDone) / float64(ev.TotalBytes) * 100
        fmt.Printf("\r  %.1f%%", pct)
    case hfhub.ActionDone:
        fmt.Printf("\r✅ %s\n", ev.Path)
    case hfhub.ActionError:
        fmt.Printf("❌ %s: %v\n", ev.Path, ev.Error)
    }
}

err := client.DownloadFolder(
    "openai/whisper-large-v3", "model", "main", "", "./whisper-large-v3",
    &hfhub.DownloadOptions{Concurrency: 8, MaxRetries: 3, OnProgress: progress},
)
```

---

### Uploading

#### Upload a single file

```go
// Installing a token for the test
// os.Setenv("HF_TOKEN", "hf_FJa7tUJ5sV89Jbore5zjLrCPeAmMXkh4Zw")
client := hfhub.NewHubClient() // HF_TOKEN must be set

err := client.UploadFile(
    "myorg/my-model",  // repo ID
    "model",           // repo type
    "./checkpoint.safetensors",
    &hfhub.UploadOptions{
        CommitMessage: "Add checkpoint epoch 42",
        AutoCreateRepo: true, // create repo if it doesn't exist
    },
)
```

#### Upload a single file into a subdirectory

```go
err := client.UploadFile(
    "myorg/my-dataset",
    "dataset",
    "./train.parquet",
    &hfhub.UploadOptions{
        PathInRepoPrefix: "data/train",  // will land at data/train/train.parquet
        CommitMessage:    "Add training split",
        AutoCreateRepo:   true,
    },
)
```

#### Upload an entire folder

```go
err := client.UploadFolder(
    "myorg/my-model",
    "model",
    "./my-model-dir",   // local folder (walks recursively, skips .git)
    &hfhub.UploadOptions{
        CommitMessage:  "Initial release v1.0",
        AutoCreateRepo: true,
    },
)
```

#### Upload a folder into a repo subdirectory

```go
err := client.UploadFolder(
    "myorg/my-dataset",
    "dataset",
    "./raw-data",
    &hfhub.UploadOptions{
        PathInRepoPrefix: "data/raw",   // files appear under data/raw/...
        CommitMessage:    "Add raw split",
        AutoCreateRepo:   true,
    },
)
```

#### Upload multiple files in a single commit

```go
ops := []hfhub.FileCommitOp{
    {LocalPath: "./tokenizer.json",  PathInRepo: "tokenizer.json"},
    {LocalPath: "./config.json",     PathInRepo: "config.json"},
    {LocalPath: "./model.safetensors", PathInRepo: "model.safetensors"},
}

err := client.UploadFiles(
    "myorg/my-model",
    "model",
    ops,
    &hfhub.UploadOptions{CommitMessage: "Add tokenizer + model"},
)
```

All files larger than the LFS threshold are handled automatically: the client runs the preupload negotiation, determines the upload strategy (single PUT or server-driven multipart), and verifies the SHA-256 after transfer.

#### Upload with progress tracking

```go
err := client.UploadFolder(
    "myorg/big-dataset", "dataset", "./dataset",
    &hfhub.UploadOptions{
        CommitMessage: "Upload dataset",
        AutoCreateRepo: true,
        OnProgress: func(ev hfhub.ProgressEvent) {
            switch ev.Action {
            case hfhub.ActionDiscover:
                fmt.Println("[info]", ev.Message)
            case hfhub.ActionStart:
                fmt.Printf("uploading %s (%.1f MB)\n", ev.Path, float64(ev.TotalBytes)/1e6)
            case hfhub.ActionUpdate:
                fmt.Printf("\r  %.1f%%", float64(ev.BytesDone)/float64(ev.TotalBytes)*100)
            case hfhub.ActionDone:
                fmt.Printf("\r✅ %s\n", ev.Path)
            }
        },
    },
)
```

---

### Repository management

#### Check existence and permissions

```go
exists, err := client.RepoExists("google/gemma-2b", "model")
// returns true even for private/gated repos — existence ≠ access

err = client.AuthCheck("myorg/private-model", "model", false) // read check
err = client.AuthCheck("myorg/private-model", "model", true)  // write check
```

#### Create a repository

```go
resp, err := client.CreateRepo(
    "myorg/new-model",
    "model",
    &hfhub.CreateRepoOptions{
        Private:  true,
        ExistsOK: true, // don't error if it already exists
    },
)
if err == nil {
    fmt.Println("repo URL:", resp.URL)
}
```

#### Create a Space

```go
resp, err := client.CreateRepo(
    "myorg/my-gradio-app",
    "space",
    &hfhub.CreateRepoOptions{
        Sdk:     "gradio",
        Private: false,
    },
)
```

#### Move / rename a repository

```go
err := client.MoveRepo("myorg/old-name", "myorg/new-name", "model")
```

#### Update visibility and gating

```go
err := client.UpdateRepoSettings("myorg/my-model", "model", map[string]interface{}{
    "private": true,
    "gated":   "auto",
})
```

#### Squash commit history

```go
commitID, err := client.SuperSquash("myorg/my-model", "model", "Squash pre-release history")
fmt.Println("new HEAD:", commitID)
```

#### Fetch repository metadata

```go
info, err := client.RepoInfo("mistralai/Mistral-7B-v0.1", "model")
for _, f := range info.Siblings {
    fmt.Println(f.Rfilename)
}
```

---

### Space management

#### Inspect runtime

```go
rt, err := client.GetSpaceRuntime("myorg/my-space")
fmt.Printf("stage=%s  hardware=%s  requested=%s\n",
    rt.Stage, rt.Hardware, rt.RequestedHardware)
```

#### Pause and restart

```go
_, err := client.PauseSpace("myorg/my-space")

// normal restart
_, err = client.RestartSpace("myorg/my-space", false)

// factory rebuild (clears the container and reinstalls dependencies)
_, err = client.RestartSpace("myorg/my-space", true)
```

#### Manage secrets

```go
// Add or update
err := client.AddSpaceSecret("myorg/my-space", "OPENAI_API_KEY", "sk-...", "OpenAI key")

// Remove
err = client.DeleteSpaceSecret("myorg/my-space", "OPENAI_API_KEY")
```

#### Manage public variables

```go
err := client.AddSpaceVariable("myorg/my-space", "MAX_TOKENS", "2048", "")

vars, err := client.GetSpaceVariables("myorg/my-space")
for key, v := range vars {
    fmt.Printf("%s = %s\n", key, v.Value)
}

err = client.DeleteSpaceVariable("myorg/my-space", "MAX_TOKENS")
```

#### Stream logs

```go
import "context"

ctx, cancel := context.WithCancel(context.Background())
defer cancel()

// tail the last few seconds of run logs, then stop
ch, err := client.FetchSpaceLogs(ctx, "myorg/my-space", false, false)
for line := range ch {
    fmt.Println(line)
}

// follow build logs until Ctrl-C
ch, err = client.FetchSpaceLogs(ctx, "myorg/my-space", true, true)
for line := range ch {
    fmt.Println(line)
}
```

Logs are delivered over Server-Sent Events. The channel closes automatically when the context is cancelled or the stream ends.

---

### Error handling

```go
import (
    "errors"
    "github.com/imbecility/go-huggingface-hub/hfhub"
)

info, err := client.RepoInfo("some/private-repo", "model")
if err != nil {
    if errors.Is(err, hfhub.ErrNotFound) {
        fmt.Println("repo does not exist or is not visible")
    } else if errors.Is(err, hfhub.ErrUnauthorized) {
        fmt.Println("set HF_TOKEN to access private repos")
    } else {
        var apiErr *hfhub.APIError
        if errors.As(err, &apiErr) {
            fmt.Printf("API error %d: %s\n", apiErr.StatusCode, apiErr.Message)
        }
    }
}
```

---

## CLI

The CLI binary exposes every library operation. Help is always available via `-help` and base usage via `-h`:

```text
Hugging Face Hub CLI

Usage:
hfhub.exe <command> [arguments] [options]

Commands:
download        Download a complete repository or folder
download-file   Download a single file
upload          Upload a folder content
upload-file     Upload a single file
repo            Manage repositories (create, settings, squash, move, etc.)
space           Manage Spaces (runtime, pause, restart, secrets, logs)

Run 'hfhub.exe <command> -h' for more details on a specific command.
```

<details>
<summary>Click to view FULL manual</summary>
<pre>
════════════════════════════════════════════════════════════════════════════
                     HUGGING FACE HUB CLI - FULL MANUAL
════════════════════════════════════════════════════════════════════════════

Hugging Face Hub CLI

Usage:
hfhub.exe <command> [arguments] [options]

Commands:
download        Download a complete repository or folder
download-file   Download a single file
upload          Upload a folder content
upload-file     Upload a single file
repo            Manage repositories (create, settings, squash, move, etc.)
space           Manage Spaces (runtime, pause, restart, secrets, logs)

Run 'hfhub.exe <command> -h' for more details on a specific command.
────────────────────────────────────────────────────────────────────────────
FILE TRANSFER
────────────────────────────────────────────────────────────────────────────

download
Download a complete repository or a specific subfolder.

Usage:
hfhub.exe download <repo_id> <local_folder> [flags]

Flags:
-ignore string
Comma-separated glob patterns to ignore (e.g. '*.pt,*.ot')
-remote-dir string
Download only this subfolder (e.g. 'data/train')
-revision string
Branch or revision (default "main")
-type string
Repo type: model, dataset, space (default "model")
-workers int
Parallel connections per file (default 10)

download-file
Download a single file using parallel chunks.
Accepts a full HF URL, a short owner/repo/path ref, or repo_id + remote_path.

Usage:
hfhub.exe download-file (<url>|<owner/repo/path>) [local_path] [flags]
hfhub.exe download-file <repo_id> <remote_path> <local_path> [flags]

Flags:
-revision string
Branch or revision (default "main")
-type string
Repo type: model, dataset, space (default "model")
-workers int
Parallel connections (default 10)

upload
Upload all files from a local folder to a Hub repository.

Usage:
hfhub.exe upload <local_folder> <repo_id> [flags]

Flags:
-message string
Commit message (default "Upload folder")
-no-create
Disable auto-creation of missing repo
-prefix string
Remote directory prefix
-type string
Repo type: model, dataset, space (default "model")

upload-file
Upload a single file to a Hub repository.

Usage:
hfhub.exe upload-file <local_file> <repo_id> [flags]

Flags:
-message string
Commit message (default "Upload file")
-prefix string
Remote directory
-type string
Repo type: model, dataset, space (default "model")

────────────────────────────────────────────────────────────────────────────
REPOSITORIES
────────────────────────────────────────────────────────────────────────────

Command group: repo
Manage repositories on the Hub.

Usage:
hfhub.exe repo <subcommand> [args] [options]

create
Create a new repository

Usage:
hfhub.exe repo create <repo_id> [flags]

Flags:
-private
Make private
-sdk string
Space SDK (gradio, streamlit, docker, static)
-type string
Repo type: model, dataset, space (default "model")

exists
Check if a repository exists

Usage:
hfhub.exe repo exists <repo_id> [flags]

Flags:
-type string
Repo type: model, dataset, space (default "model")

check-auth
Check your read/write permissions

Usage:
hfhub.exe repo check-auth <repo_id> [flags]

Flags:
-type string
Repo type: model, dataset, space (default "model")
-write
Check write access

move
Rename or transfer a repository

Usage:
hfhub.exe repo move <from_id> <to_id> [flags]

Flags:
-type string
Repo type: model, dataset, space (default "model")

squash
Squash all commits into one

Usage:
hfhub.exe repo squash <repo_id> [flags]

Flags:
-message string
Commit message (default "Squash history")
-type string
Repo type: model, dataset, space (default "model")

settings
Update repository settings (private, gated)

Usage:
hfhub.exe repo settings <repo_id> [flags]

Flags:
-gated string
true, false, or auto
-private string
true or false
-type string
Repo type: model, dataset, space (default "model")

info
Show repository info and file list

Usage:
hfhub.exe repo info <repo_id> [flags]

Flags:
-type string
Repo type: model, dataset, space (default "model")

Run 'hfhub.exe repo <subcommand> -h' to see specific options.
────────────────────────────────────────────────────────────────────────────
SPACES
────────────────────────────────────────────────────────────────────────────

Command group: space
Manage Spaces on the Hub.

Usage:
hfhub.exe space <subcommand> [args] [options]

runtime
Get current runtime info (hardware, stage)

Usage:
hfhub.exe space runtime <repo_id>

pause
Pause the Space

Usage:
hfhub.exe space pause <repo_id>

restart
Restart the Space container

Usage:
hfhub.exe space restart <repo_id> [flags]

Flags:
-factory
Full factory rebuild

logs
Stream logs from the container

Usage:
hfhub.exe space logs <repo_id> [flags]

Flags:
-build
Show build logs instead of run logs
-follow
Follow log stream continuously

vars
List public variables

Usage:
hfhub.exe space vars <repo_id>

secret-add
Add or update a secret

Usage:
hfhub.exe space secret-add <repo_id> <key> <value> [flags]

Flags:
-desc string
Description

secret-rm
Remove a secret

Usage:
hfhub.exe space secret-rm <repo_id> <key>

var-add
Add or update a public variable

Usage:
hfhub.exe space var-add <repo_id> <key> <value> [flags]

Flags:
-desc string
Description

var-rm
Remove a public variable

Usage:
hfhub.exe space var-rm <repo_id> <key>

Run 'hfhub.exe space <subcommand> -h' to see specific options.
════════════════════════════════════════════════════════════════════════════
Tip: run 'hfhub.exe <command> -h' to see all flags for a specific command.
════════════════════════════════════════════════════════════════════════════
</pre>
</details>


### File transfer

```bash
# Download an entire model repo
hfhub download google/gemma-2b ./gemma-2b

# Download a specific revision
hfhub download google/gemma-2b ./gemma-2b -revision v1.1

# Download only the safetensors weights, skip PyTorch files
hfhub download mistralai/Mistral-7B-v0.1 ./mistral \
    -ignore "*.pt,*.ot,flax_model*"

# Download a dataset subfolder
hfhub download HuggingFaceFW/fineweb-edu ./fineweb \
    -type dataset \
    -remote-dir data/CC-MAIN-2024-10

# Download a single file — three equivalent syntaxes
hfhub download-file https://huggingface.co/google/gemma-2b/resolve/main/config.json
hfhub download-file google/gemma-2b/config.json
hfhub download-file google/gemma-2b config.json ./config.json

# Download with 16 parallel connections
hfhub download-file google/gemma-2b model-00001-of-00002.safetensors ./shard1.safetensors \
    -workers 16

# Upload a folder
hfhub upload ./my-model myorg/my-model -message "Initial release"

# Upload to a private dataset repo (auto-creates if missing)
hfhub upload ./data myorg/my-dataset -type dataset -message "Add training data"

# Upload into a subdirectory of the repo
hfhub upload ./raw myorg/my-dataset -type dataset -prefix data/raw

# Upload a single file
hfhub upload-file ./checkpoint.safetensors myorg/my-model \
    -message "Add checkpoint epoch 42"
```

### Repository management

```bash
# Create a public model repo
hfhub repo create myorg/my-model

# Create a private dataset repo
hfhub repo create myorg/my-dataset -type dataset -private

# Create a Gradio Space
hfhub repo create myorg/my-app -type space -sdk gradio

# Check if a repo exists (exits 0 either way, prints result)
hfhub repo exists google/gemma-2b
hfhub repo exists myorg/private -type dataset

# Verify your token has read access
hfhub repo check-auth myorg/private-model

# Verify write access
hfhub repo check-auth myorg/private-model -write

# Rename a repo
hfhub repo move myorg/old-name myorg/new-name

# Move a dataset repo to another namespace
hfhub repo move myorg/dataset partnerorg/dataset -type dataset

# Squash all commits into one
hfhub repo squash myorg/my-model -message "Squash pre-release history"

# Make a repo private and enable gated access
hfhub repo settings myorg/my-model -private true -gated auto

# List all files in a repo
hfhub repo info google/gemma-2b
hfhub repo info HuggingFaceFW/fineweb-edu -type dataset
```

### Space management

```bash
# Get current hardware and runtime stage
hfhub space runtime myorg/my-space

# Pause a Space (stops billing)
hfhub space pause myorg/my-space

# Restart the container
hfhub space restart myorg/my-space

# Factory rebuild (reinstalls dependencies from scratch)
hfhub space restart myorg/my-space -factory

# Tail the last few seconds of run logs
hfhub space logs myorg/my-space

# Follow run logs until Ctrl-C
hfhub space logs myorg/my-space -follow

# Show build logs
hfhub space logs myorg/my-space -build -follow

# List all public variables
hfhub space vars myorg/my-space

# Add or update a secret
hfhub space secret-add myorg/my-space OPENAI_API_KEY sk-... -desc "OpenAI key"

# Remove a secret
hfhub space secret-rm myorg/my-space OPENAI_API_KEY

# Add a public variable
hfhub space var-add myorg/my-space MAX_TOKENS 2048

# Remove a public variable
hfhub space var-rm myorg/my-space MAX_TOKENS
```

---

## Configuration

| Environment variable  | Effect                                                                                             |
|-----------------------|----------------------------------------------------------------------------------------------------|
| `HF_TOKEN`            | Hugging Face access token. Set to enable authenticated requests, private repo access, and uploads. |
| `NO_COLOR`            | If set (any value), disables ANSI colour output in the CLI.                                        |
| `FORCE_COLOR`         | Forces colour output even when stdout is not a terminal.                                           |
| `COLORTERM=truecolor` | Treated as an explicit signal that the terminal supports 24-bit colour.                            |

The token is never required upfront: the library starts anonymous and loads it automatically on the first authorization failure.

---

## License

MIT
