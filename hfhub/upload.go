package hfhub

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
)

// FileCommitOp represents a single file staged for upload to the Hugging Face Hub.
// It encapsulates the local and remote paths, file size, cryptographic hash, and upload metadata.
type FileCommitOp struct {
	LocalPath    string
	PathInRepo   string
	FileSize     int64
	FileHash     string
	Sample       string
	UploadMode   string
	ShouldIgnore bool
}

// UploadOptions configures the behavior of file and folder upload operations.
// It allows customization of repository path prefixes, commit messages, repository auto-creation, and progress tracking.
type UploadOptions struct {
	PathInRepoPrefix string
	CommitMessage    string
	AutoCreateRepo   bool
	OnProgress       ProgressCallback
}

// PreuploadResponse holds the server's decision regarding the upload mode and ignore status for each staged file, along with the parent commit OID.
type PreuploadResponse struct {
	Files []struct {
		Path         string `json:"path"`
		UploadMode   string `json:"uploadMode"`
		ShouldIgnore bool   `json:"shouldIgnore"`
	} `json:"files"`
	CommitOid string `json:"commitOid"`
}

// LFSBatchResponse represents the Git LFS batch API response containing the upload instructions for each object.
type LFSBatchResponse struct {
	Objects []LFSObject `json:"objects"`
}

// LFSObject describes an individual Git LFS object, including its size, hash, potential errors, and authorized upload actions.
type LFSObject struct {
	Oid   string `json:"oid"`
	Size  int64  `json:"size"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Actions *struct {
		Upload *struct {
			Href   string            `json:"href"`
			Header map[string]string `json:"header,omitempty"`
		} `json:"upload"`
		Verify *struct {
			Href string `json:"href"`
		} `json:"verify"`
	} `json:"actions"`
}

// Part represents an individual chunk of a multipart upload, containing its part number and ETag.
type Part struct {
	PartNumber int    `json:"partNumber"`
	Etag       string `json:"etag"`
}

// UploadFolder recursively uploads all files from a local directory to the specified repository.
// It skips ".git" directories, preserves the relative directory structure, and applies any path prefixes specified in the options.
func (c *HubClient) UploadFolder(repoId, repoType, folderPath string, opts *UploadOptions) error {
	if opts == nil {
		opts = &UploadOptions{CommitMessage: "Upload folder", AutoCreateRepo: true}
	}

	var ops []FileCommitOp
	err := filepath.Walk(folderPath, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if info.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		relPath, _ := filepath.Rel(folderPath, p)
		repoPath := filepath.ToSlash(relPath)
		if opts.PathInRepoPrefix != "" {
			repoPath = opts.PathInRepoPrefix + "/" + repoPath
		}
		ops = append(ops, FileCommitOp{LocalPath: p, PathInRepo: repoPath})
		return nil
	})
	if err != nil {
		return fmt.Errorf("error scanning directory: %w", err)
	}
	if len(ops) == 0 {
		return fmt.Errorf("no files found in '%s'", folderPath)
	}

	return c.UploadFiles(repoId, repoType, ops, opts)
}

// UploadFile uploads a single local file to the specified repository.
// It automatically initializes default upload options if none are provided and resolves the destination path.
func (c *HubClient) UploadFile(repoId, repoType, filePath string, opts *UploadOptions) error {
	if opts == nil {
		opts = &UploadOptions{CommitMessage: "Upload file", AutoCreateRepo: true}
	}
	repoPath := filepath.Base(filePath)
	if opts.PathInRepoPrefix != "" {
		repoPath = opts.PathInRepoPrefix + "/" + repoPath
	}
	return c.UploadFiles(repoId, repoType, []FileCommitOp{{
		LocalPath:  filePath,
		PathInRepo: filepath.ToSlash(repoPath),
	}}, opts)
}

// UploadFiles coordinates the multi-step upload process, including preupload analysis, LFS object transfer, and final commit creation.
// It automatically handles repository auto-creation if the repository is missing and the option is enabled.
func (c *HubClient) UploadFiles(repoId, repoType string, ops []FileCommitOp, opts *UploadOptions) error {
	if opts == nil {
		opts = &UploadOptions{CommitMessage: "Update files", AutoCreateRepo: true}
	}

	if opts.OnProgress != nil {
		opts.OnProgress(ProgressEvent{
			Action:  ActionDiscover,
			Message: fmt.Sprintf("Preparing %d files for upload", len(ops)),
		})
	}

	// collecting file statistics
	for i := range ops {
		size, hash, sample, err := getFileStatsForPreupload(ops[i].LocalPath)
		if err != nil {
			return fmt.Errorf("failed reading %s: %w", ops[i].LocalPath, err)
		}
		ops[i].FileSize = size
		ops[i].FileHash = hash
		ops[i].Sample = sample
	}

	// preupload - find out the uploading mode of each file
	preuploadData, err := c.preUploadOps(repoId, repoType, ops)
	// if the repo does not exist and AutoCreateRepo is enabled, create and repeat
	if err != nil {
		// Syntax update in Go 1.26: replace 'errors.As' with the type-safe 'errors.AsType'
		if apiErr, ok := errors.AsType[*APIError](err); ok && apiErr.StatusCode == http.StatusNotFound && opts.AutoCreateRepo {
			if c.Auth == nil {
				if c.Auth, err = EnsureAuth(); err != nil {
					return fmt.Errorf("repo not found and no token to auto-create it: %w", err)
				}
			}
			if opts.OnProgress != nil {
				opts.OnProgress(ProgressEvent{Action: ActionDiscover, Message: fmt.Sprintf("Repository '%s' not found — creating automatically", repoId)})
			}
			if _, crErr := c.CreateRepo(repoId, repoType, &CreateRepoOptions{ExistsOK: true}); crErr != nil {
				return fmt.Errorf("auto-create repo failed: %w", crErr)
			}
			preuploadData, err = c.preUploadOps(repoId, repoType, ops)
		}
		if err != nil {
			return err
		}
	}

	if len(preuploadData.Files) != len(ops) {
		return fmt.Errorf("preupload response mismatch: sent %d files, got %d back", len(ops), len(preuploadData.Files))
	}

	for i, f := range preuploadData.Files {
		ops[i].UploadMode = f.UploadMode
		ops[i].ShouldIgnore = f.ShouldIgnore
	}

	if err := c.uploadLFSFiles(repoId, repoType, ops, opts); err != nil {
		return err
	}

	return c.commitFiles(repoId, repoType, preuploadData.CommitOid, opts.CommitMessage, ops)
}

// uploadLFSFiles negotiates LFS batch uploads and transfers the required LFS objects to the remote repository.
func (c *HubClient) uploadLFSFiles(repoId, repoType string, ops []FileCommitOp, opts *UploadOptions) error {
	var lfsObjects []map[string]interface{}
	for _, op := range ops {
		if !op.ShouldIgnore && op.UploadMode == "lfs" {
			lfsObjects = append(lfsObjects, map[string]interface{}{
				"oid":  op.FileHash,
				"size": op.FileSize,
			})
		}
	}
	if len(lfsObjects) == 0 {
		return nil
	}

	lfsBatchBody := map[string]interface{}{
		"operation": "upload",
		"transfers": []string{"basic", "multipart"},
		"hash_algo": "sha_256",
		"ref":       map[string]interface{}{"name": "main"},
		"objects":   lfsObjects,
	}

	batchURL := fmt.Sprintf("/%s.git/info/lfs/objects/batch", getGitPrefix(repoId, repoType))
	batchResp, err := c.doRequest("POST", batchURL, lfsBatchBody, lfsHeaders())
	if err != nil {
		return fmt.Errorf("LFS batch request failed: %w", err)
	}

	var batch LFSBatchResponse
	if err := parseResponse(batchResp, &batch); err != nil {
		return fmt.Errorf("LFS batch parse failed: %w", err)
	}

	for _, lfsObj := range batch.Objects {
		if lfsObj.Error != nil {
			return fmt.Errorf("LFS server error for oid %s: %s", lfsObj.Oid, lfsObj.Error.Message)
		}
		if lfsObj.Actions == nil || lfsObj.Actions.Upload == nil {
			if opts.OnProgress != nil {
				opts.OnProgress(ProgressEvent{Action: ActionDiscover, Message: fmt.Sprintf("Already in sync (LFS): %s", lfsObj.Oid[:8])})
			}
			continue
		}

		var matchedOp *FileCommitOp
		for i := range ops {
			if ops[i].FileHash == lfsObj.Oid {
				matchedOp = &ops[i]
				break
			}
		}
		if matchedOp == nil {
			return fmt.Errorf("LFS oid %s has no matching local file", lfsObj.Oid)
		}

		if opts.OnProgress != nil {
			opts.OnProgress(ProgressEvent{Action: ActionStart, Path: matchedOp.PathInRepo, TotalBytes: matchedOp.FileSize})
		}

		pt := &progressTracker{path: matchedOp.PathInRepo, totalBytes: matchedOp.FileSize, cb: opts.OnProgress}
		if err := c.uploadLFSSingleOrMultipart(lfsObj, matchedOp.LocalPath, pt); err != nil {
			return fmt.Errorf("LFS upload failed for %s: %w", matchedOp.PathInRepo, err)
		}

		if opts.OnProgress != nil {
			opts.OnProgress(ProgressEvent{Action: ActionDone, Path: matchedOp.PathInRepo, TotalBytes: matchedOp.FileSize, BytesDone: matchedOp.FileSize})
		}
	}
	return nil
}

// getFileStatsForPreupload retrieves the size, SHA-256 hash, and a base64-encoded prefix sample of the specified local file.
func getFileStatsForPreupload(filePath string) (size int64, hash, sample string, err error) {
	f, err := os.Open(filePath)
	if err != nil {
		return 0, "", "", err
	}
	defer func() { _ = f.Close() }()

	stat, err := f.Stat()
	if err != nil {
		return 0, "", "", err
	}

	sampleBuf := make([]byte, 512)
	n, _ := io.ReadFull(f, sampleBuf)
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return 0, "", "", err
	}

	hasher := sha256.New()
	if _, err := io.Copy(hasher, f); err != nil {
		return 0, "", "", err
	}

	return stat.Size(),
		fmt.Sprintf("%x", hasher.Sum(nil)),
		base64.StdEncoding.EncodeToString(sampleBuf[:n]),
		nil
}

// preUploadOps queries the Hugging Face API to determine the upload strategy and ignore rules for the staged files.
func (c *HubClient) preUploadOps(repoId, repoType string, ops []FileCommitOp) (*PreuploadResponse, error) {
	filesPayload := make([]map[string]interface{}, len(ops))
	for i, op := range ops {
		filesPayload[i] = map[string]interface{}{
			"path":   op.PathInRepo,
			"size":   op.FileSize,
			"sample": op.Sample,
		}
	}

	url := fmt.Sprintf("/api/%s/%s/preupload/main", getAPIPrefix(repoType), repoId)
	resp, err := c.doRequest("POST", url, map[string]interface{}{"files": filesPayload}, nil)
	if err != nil {
		return nil, err
	}

	var result PreuploadResponse
	if err := parseResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// uploadLFSSingleOrMultipart uploads an LFS object using either a single PUT request or a concurrent multipart upload based on the server's instructions.
func (c *HubClient) uploadLFSSingleOrMultipart(lfsObj LFSObject, localPath string, pt *progressTracker) error {
	if chunkSizeStr, ok := lfsObj.Actions.Upload.Header["chunk_size"]; ok {
		chunkSize, _ := strconv.ParseInt(chunkSizeStr, 10, 64)
		return c.uploadMultipartLFS(lfsObj, localPath, chunkSize, pt)
	}
	return c.uploadSingleLFS(lfsObj, localPath, pt)
}

// uploadSingleLFS uploads an LFS object in a single HTTP PUT request, explicitly setting the Content-Length header.
func (c *HubClient) uploadSingleLFS(lfsObj LFSObject, localPath string, pt *progressTracker) error {
	f, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	var body io.Reader = f
	if pt != nil {
		body = &trackReader{r: f, pt: pt}
	}

	req, err := http.NewRequest("PUT", lfsObj.Actions.Upload.Href, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")

	req.ContentLength = lfsObj.Size

	resp, err := c.fileClient.Do(req)
	if err != nil {
		return fmt.Errorf("single LFS PUT failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("single LFS upload bad status %d: %s", resp.StatusCode, string(body))
	}

	if lfsObj.Actions.Verify != nil {
		return c.verifyLFSUpload(lfsObj.Actions.Verify.Href, lfsObj.Oid, lfsObj.Size)
	}
	return nil
}

// uploadMultipartLFS uploads an LFS object concurrently in chunks and notifies the server upon completion.
func (c *HubClient) uploadMultipartLFS(lfsObj LFSObject, localPath string, chunkSize int64, pt *progressTracker) error {
	var partNumbers []int
	partUrls := make(map[int]string)
	for k, v := range lfsObj.Actions.Upload.Header {
		if k == "chunk_size" {
			continue
		}
		if n, err := strconv.Atoi(k); err == nil {
			partNumbers = append(partNumbers, n)
			partUrls[n] = v
		}
	}
	sort.Ints(partNumbers)

	var (
		mu       sync.Mutex
		parts    []Part
		firstErr error
		wg       sync.WaitGroup
		sem      = make(chan struct{}, 5)
	)

	for _, pNum := range partNumbers {
		wg.Add(1)
		go func(partNum int, uploadURL string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			mu.Lock()
			if firstErr != nil {
				mu.Unlock()
				return
			}
			mu.Unlock()

			startOffset := int64(partNum-1) * chunkSize
			chunkData := make([]byte, chunkSize)

			lf, err := os.Open(localPath)
			if err != nil {
				mu.Lock()
				firstErr = err
				mu.Unlock()
				return
			}
			defer func() { _ = lf.Close() }()

			n, err := lf.ReadAt(chunkData, startOffset)
			if err != nil && err != io.EOF {
				mu.Lock()
				firstErr = err
				mu.Unlock()
				return
			}

			var body io.Reader = bytes.NewReader(chunkData[:n])
			if pt != nil {
				body = &trackReader{r: body, pt: pt}
			}

			req, _ := http.NewRequest("PUT", uploadURL, body)
			req.ContentLength = int64(n)
			resp, err := c.fileClient.Do(req)
			if err != nil {
				mu.Lock()
				firstErr = err
				mu.Unlock()
				return
			}
			etag := resp.Header.Get("ETag")
			_ = resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				mu.Lock()
				firstErr = fmt.Errorf("chunk %d bad status %d", partNum, resp.StatusCode)
				mu.Unlock()
				return
			}

			mu.Lock()
			parts = append(parts, Part{PartNumber: partNum, Etag: etag})
			mu.Unlock()
		}(pNum, partUrls[pNum])
	}

	wg.Wait()
	if firstErr != nil {
		return firstErr
	}

	sort.Slice(parts, func(i, j int) bool { return parts[i].PartNumber < parts[j].PartNumber })

	completionResp, err := c.doRequest("POST", lfsObj.Actions.Upload.Href,
		map[string]interface{}{"oid": lfsObj.Oid, "parts": parts}, lfsHeaders())
	if err != nil {
		return fmt.Errorf("multipart completion request failed: %w", err)
	}
	if err := parseResponse(completionResp, nil); err != nil {
		return fmt.Errorf("multipart completion failed: %w", err)
	}

	if lfsObj.Actions.Verify != nil {
		return c.verifyLFSUpload(lfsObj.Actions.Verify.Href, lfsObj.Oid, lfsObj.Size)
	}
	return nil
}

// verifyLFSUpload verifies the integrity of the uploaded LFS object with the remote server.
func (c *HubClient) verifyLFSUpload(verifyURL, oid string, size int64) error {
	resp, err := c.doRequest("POST", verifyURL, map[string]interface{}{"oid": oid, "size": size}, lfsHeaders())
	if err != nil {
		return fmt.Errorf("LFS verify request failed: %w", err)
	}
	return parseResponse(resp, nil)
}

// commitFiles creates a commit on the Hugging Face Hub by sending an NDJSON payload containing file metadata and inline content.
func (c *HubClient) commitFiles(repoId, repoType, commitOid, commitMessage string, ops []FileCommitOp) error {
	var buf bytes.Buffer

	header, _ := json.Marshal(map[string]interface{}{
		"key": "header",
		"value": map[string]interface{}{
			"summary":      commitMessage,
			"parentCommit": commitOid,
		},
	})
	buf.Write(header)
	buf.WriteByte('\n')

	for _, op := range ops {
		if op.ShouldIgnore {
			continue
		}

		var line []byte
		if op.UploadMode == "lfs" {
			line, _ = json.Marshal(map[string]interface{}{
				"key": "lfsFile",
				"value": map[string]interface{}{
					"path": op.PathInRepo,
					"algo": "sha256",
					"size": op.FileSize,
					"oid":  op.FileHash,
				},
			})
		} else {
			content, err := os.ReadFile(op.LocalPath)
			if err != nil {
				return fmt.Errorf("failed to read %s for commit: %w", op.LocalPath, err)
			}
			line, _ = json.Marshal(map[string]interface{}{
				"key": "file",
				"value": map[string]interface{}{
					"path":     op.PathInRepo,
					"encoding": "base64",
					"content":  base64.StdEncoding.EncodeToString(content),
				},
			})
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}

	commitURL := c.prepareFullURL(fmt.Sprintf("/api/%s/%s/commit/main", getAPIPrefix(repoType), repoId))
	req, err := http.NewRequest("POST", commitURL, &buf)
	if err != nil {
		return fmt.Errorf("failed to build commit request: %w", err)
	}
	c.setHeaders(req, map[string]string{"Content-Type": "application/x-ndjson"})

	//goland:noinspection GoResourceLeak
	resp, err := c.fileClient.Do(req) //nolint:bodyclose // closed inside parseResponse
	if err != nil {
		return fmt.Errorf("commit request failed: %w", err)
	}
	return parseResponse(resp, nil)
}

// getGitPrefix returns the Git repository path prefix corresponding to the specified repository type.
func getGitPrefix(repoId, repoType string) string {
	switch repoType {
	case "dataset":
		return "datasets/" + repoId
	case "space":
		return "spaces/" + repoId
	default:
		return repoId
	}
}

// getAPIPrefix returns the API path segment corresponding to the specified repository type.
func getAPIPrefix(repoType string) string {
	switch repoType {
	case "dataset":
		return "datasets"
	case "space":
		return "spaces"
	default:
		return "models"
	}
}

// lfsHeaders returns the standard HTTP headers required for Git LFS API requests.
func lfsHeaders() map[string]string {
	return map[string]string{
		"Accept":       "application/vnd.git-lfs+json",
		"Content-Type": "application/vnd.git-lfs+json",
	}
}
