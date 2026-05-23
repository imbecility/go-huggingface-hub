package hfhub

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DownloadOptions holds configuration parameters for downloading files and folders from the Hugging Face Hub.
type DownloadOptions struct {
	Concurrency    int
	MaxRetries     int
	IgnorePatterns []string
	OnProgress     ProgressCallback
}

// offsetWriter wraps an os.File to allow writing data at a shifting offset, enabling concurrent writes to different parts of the same file.
type offsetWriter struct {
	f      *os.File
	offset int64
}

// Write writes a slice of bytes to the underlying file at the current offset and advances the offset by the number of bytes written.
func (o *offsetWriter) Write(p []byte) (n int, err error) {
	n, err = o.f.WriteAt(p, o.offset)
	o.offset += int64(n)
	return n, err
}

// defaultDownloadOptions returns a DownloadOptions instance populated with default values for concurrency and retries.
func defaultDownloadOptions() *DownloadOptions {
	return &DownloadOptions{
		Concurrency: 10,
		MaxRetries:  3,
	}
}

// DownloadFolder downloads an entire repository or a specific subfolder from the Hugging Face Hub to a local directory.
// It resolves the repository tree, filters files based on ignore patterns, and downloads matching files concurrently.
// folderPath="" downloads the root of the repository.
func (c *HubClient) DownloadFolder(repoId, repoType, revision, folderPath, localFolderPath string, opts *DownloadOptions) error {
	if opts == nil {
		opts = defaultDownloadOptions()
	}
	if revision == "" {
		revision = "main"
	}

	siblings, err := c.getRepoTree(repoId, repoType, revision)
	if err != nil {
		return fmt.Errorf("failed fetching repo tree: %w", err)
	}

	prefix := folderPath
	if prefix != "" && !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}

	var filesToDownload []string
	for _, s := range siblings {
		if s.Rfilename == ".gitattributes" || strings.HasPrefix(s.Rfilename, ".git/") {
			continue
		}
		if prefix != "" && !strings.HasPrefix(s.Rfilename, prefix) {
			continue
		}
		ignored := false
		for _, pattern := range opts.IgnorePatterns {
			matchBase, _ := path.Match(pattern, path.Base(s.Rfilename))
			matchFull, _ := path.Match(pattern, s.Rfilename)
			if matchBase || matchFull {
				ignored = true
				break
			}
		}
		if !ignored {
			filesToDownload = append(filesToDownload, s.Rfilename)
		}
	}

	if len(filesToDownload) == 0 {
		return fmt.Errorf("no files match the given criteria in '%s'", folderPath)
	}

	if opts.OnProgress != nil {
		opts.OnProgress(ProgressEvent{
			Action:  ActionDiscover,
			Message: fmt.Sprintf("Found %d files to download", len(filesToDownload)),
		})
	}

	fileSem := make(chan struct{}, 3)
	var wg sync.WaitGroup
	errCh := make(chan error, len(filesToDownload))

	for _, file := range filesToDownload {
		wg.Add(1)
		fileSem <- struct{}{}
		go func(fPath string) {
			defer wg.Done()
			defer func() { <-fileSem }()

			relPath := strings.TrimPrefix(fPath, prefix)
			localPath := filepath.Join(localFolderPath, filepath.FromSlash(relPath))

			if err := c.DownloadFileParallel(repoId, repoType, revision, fPath, localPath, opts); err != nil {
				errCh <- fmt.Errorf("%s: %w", fPath, err)
			}
		}(file)
	}

	wg.Wait()
	close(errCh)

	var errs []string
	for e := range errCh {
		errs = append(errs, e.Error())
	}
	if len(errs) > 0 {
		return fmt.Errorf("download finished with errors:\n%s", strings.Join(errs, "\n"))
	}
	return nil
}

// DownloadFileParallel downloads a single file from the Hugging Face Hub, utilizing parallel range requests for large files if supported by the server.
// It falls back to sequential downloading for smaller files or when range requests are unsupported.
func (c *HubClient) DownloadFileParallel(repoId, repoType, revision, filePath, localFilePath string, opts *DownloadOptions) error {
	if opts == nil {
		opts = defaultDownloadOptions()
	}
	if revision == "" {
		revision = "main"
	}

	downloadURL := buildDownloadURL(c.BaseURL, repoId, repoType, revision, filePath)

	size, supportsRanges, err := c.getFileInfo(downloadURL)
	if err != nil {
		return fmt.Errorf("HEAD request failed: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(localFilePath), os.ModePerm); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	// notify of the start
	if opts.OnProgress != nil {
		opts.OnProgress(ProgressEvent{
			Action:     ActionStart,
			Path:       filePath,
			TotalBytes: size,
		})
	}

	var pt *progressTracker
	if opts.OnProgress != nil {
		pt = &progressTracker{path: filePath, totalBytes: size, cb: opts.OnProgress}
	}

	if !supportsRanges || size < 5*1024*1024 {
		err = c.downloadFileSequential(downloadURL, localFilePath, pt)
	} else {
		err = c.downloadRanges(downloadURL, localFilePath, size, pt, opts)
	}

	if err != nil {
		if opts.OnProgress != nil {
			opts.OnProgress(ProgressEvent{Action: ActionError, Path: filePath, Error: err})
		}
		return err
	}

	if opts.OnProgress != nil {
		opts.OnProgress(ProgressEvent{Action: ActionDone, Path: filePath, TotalBytes: size, BytesDone: size})
	}
	return nil
}

// downloadFileSequential downloads a file sequentially in a single HTTP GET request.
// It is used for smaller files or when the server does not support range requests.
func (c *HubClient) downloadFileSequential(url, localFilePath string, pt *progressTracker) error {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}
	c.setHeaders(req, nil)

	// fileClient without timeout for large files
	resp, err := c.fileClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 300 {
		return CreateApiError(resp)
	}

	outFile, err := os.Create(localFilePath)
	if err != nil {
		return err
	}
	defer func() { _ = outFile.Close() }()

	var w io.Writer = outFile
	if pt != nil {
		w = &trackWriter{w: outFile, pt: pt}
	}
	_, err = io.Copy(w, resp.Body)
	return err
}

// downloadRanges downloads a file in parallel chunks using HTTP Range requests.
// It pre-allocates the local file to allow concurrent writes at specific offsets.
func (c *HubClient) downloadRanges(url, localFilePath string, size int64, pt *progressTracker, opts *DownloadOptions) error {
	f, err := os.Create(localFilePath)
	if err != nil {
		return err
	}

	if err := f.Truncate(size); err != nil {
		ferr := f.Close()
		if ferr != nil {
			fmt.Printf("HubClient.downloadRanges: failed to close pre-allocated file: %v\n", ferr)
		}
		return fmt.Errorf("failed to pre-allocate file: %w", err)
	}

	chunkSize := size / int64(opts.Concurrency)
	var wg sync.WaitGroup
	errCh := make(chan error, opts.Concurrency)

	for i := 0; i < opts.Concurrency; i++ {
		start := int64(i) * chunkSize
		end := start + chunkSize - 1
		if i == opts.Concurrency-1 {
			end = size - 1
		}
		wg.Add(1)
		go func(partNum int, start, end int64) {
			defer wg.Done()
			if err := c.downloadChunkWithRetry(url, f, start, end, opts.MaxRetries, pt); err != nil {
				errCh <- fmt.Errorf("part %d: %w", partNum, err)
			}
		}(i, start, end)
	}

	wg.Wait()
	ferr := f.Close()
	if ferr != nil {
		fmt.Printf("HubClient.downloadRanges: failed to close pre-allocated file: %v\n", err)
	}
	close(errCh)

	for e := range errCh {
		return e
	}
	return nil
}

// downloadChunkWithRetry downloads a specific byte range of a file, retrying the operation with exponential backoff if transient network errors occur.
func (c *HubClient) downloadChunkWithRetry(url string, file *os.File, start, end int64, maxRetries int, pt *progressTracker) error {
	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt*2) * time.Second)
		}

		req, err := http.NewRequest("GET", url, nil)
		if err != nil {
			return err
		}
		c.setHeaders(req, nil)
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))

		resp, err := c.fileClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}

		if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("unexpected status %d", resp.StatusCode)
			continue
		}

		var w io.Writer = &offsetWriter{f: file, offset: start}
		if pt != nil {
			w = &trackWriter{w: w, pt: pt}
		}
		_, err = io.Copy(w, resp.Body)
		_ = resp.Body.Close()

		if err == nil {
			return nil
		}
		lastErr = err
	}
	return fmt.Errorf("failed after %d attempts: %w", maxRetries, lastErr)
}

// getFileInfo performs a HEAD request to retrieve the size of the file and determine if the server supports HTTP Range requests.
func (c *HubClient) getFileInfo(url string) (size int64, supportsRanges bool, err error) {
	req, err := http.NewRequest("HEAD", url, nil)
	if err != nil {
		return 0, false, err
	}
	c.setHeaders(req, nil)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return 0, false, err
	}
	_ = resp.Body.Close()

	if resp.StatusCode >= 400 {
		return 0, false, fmt.Errorf("HEAD returned status %d", resp.StatusCode)
	}

	size, _ = strconv.ParseInt(resp.Header.Get("Content-Length"), 10, 64)
	supportsRanges = resp.Header.Get("Accept-Ranges") == "bytes"
	return size, supportsRanges, nil
}

// getRepoTree fetches the list of files (siblings) for a specific repository revision from the Hugging Face Hub API.
func (c *HubClient) getRepoTree(repoId, repoType, revision string) ([]RepoSibling, error) {
	apiPath := fmt.Sprintf("/api/%s/%s/revision/%s", getAPIPrefix(repoType), repoId, revision)
	resp, err := c.doRequest("GET", apiPath, nil, nil)
	if err != nil {
		return nil, err
	}
	var info ModelInfo
	if err := parseResponse(resp, &info); err != nil {
		return nil, err
	}
	return info.Siblings, nil
}

// buildDownloadURL constructs the fully qualified URL for downloading a specific file from a Hugging Face repository.
func buildDownloadURL(baseURL, repoId, repoType, revision, filePath string) string {
	prefix := ""
	if repoType == "dataset" {
		prefix = "datasets/"
	} else if repoType == "space" {
		prefix = "spaces/"
	}
	return fmt.Sprintf("%s/%s%s/resolve/%s/%s", baseURL, prefix, repoId, revision, filePath)
}
