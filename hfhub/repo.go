package hfhub

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// CreateRepoOptions holds configuration parameters for creating a new repository.
type CreateRepoOptions struct {
	ExistsOK bool
	Private  bool
	License  string
	Sdk      string
}

// CreateRepoResponse encapsulates the response payload returned after a successful repository creation.
type CreateRepoResponse struct {
	URL string `json:"url"`
}

// SuperSquashResponse represents the API response containing the commit identifier resulting from a squash operation.
type SuperSquashResponse struct {
	CommitID string `json:"commitId"`
	Error    string `json:"error,omitempty"`
}

// repoURL constructs the full URL for a repository based on its type and identifier.
func repoURL(baseURL, repoId, repoType string) string {
	switch repoType {
	case "dataset":
		return fmt.Sprintf("%s/datasets/%s", baseURL, repoId)
	case "space":
		return fmt.Sprintf("%s/spaces/%s", baseURL, repoId)
	default:
		return fmt.Sprintf("%s/%s", baseURL, repoId)
	}
}

// validateRepoId ensures the repository identifier conforms to the required "namespace/repoName" format.
// It also performs basic sanitization to prevent injection attacks.
func validateRepoId(repoId string) error {
	parts := strings.Split(repoId, "/")
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return fmt.Errorf("invalid repository ID %q: must be 'namespace/repoName'", repoId)
	}

	for _, part := range parts {
		if strings.ContainsAny(part, "?#\\ ") {
			return fmt.Errorf("invalid repository ID %q: contains forbidden characters", repoId)
		}
	}
	return nil
}

// CreateRepo provisions a new repository of the specified type on the Hugging Face Hub.
// If ExistsOK is set to true in the options, a conflict error is suppressed and the existing repository URL is returned.
func (c *HubClient) CreateRepo(repoId, repoType string, opts *CreateRepoOptions) (*CreateRepoResponse, error) {
	if err := validateRepoId(repoId); err != nil {
		return nil, err
	}

	parts := strings.SplitN(repoId, "/", 2)
	payload := map[string]interface{}{
		"name":         parts[1],
		"organization": parts[0],
		"type":         repoType,
		"private":      false,
	}
	if opts != nil {
		if opts.Private {
			payload["private"] = true
		}
		if opts.License != "" {
			payload["license"] = opts.License
		}
		if opts.Sdk != "" {
			payload["sdk"] = opts.Sdk
		}
	}

	resp, err := c.doRequest("POST", "/api/repos/create", payload, nil)
	if err != nil {
		return nil, err
	}

	var result CreateRepoResponse
	if err := parseResponse(resp, &result); err != nil {
		if opts != nil && opts.ExistsOK {
			// Syntax update in Go 1.26: replace 'errors.As' with the type-safe 'errors.AsType'
			if apiErr, ok := errors.AsType[*APIError](err); ok && apiErr.StatusCode == http.StatusConflict {
				return &CreateRepoResponse{URL: repoURL(c.BaseURL, repoId, repoType)}, nil
			}
		}
		return nil, err
	}
	return &result, nil
}

// SuperSquash squashes all commits in the repository's main branch into a single commit with the specified message.
// It returns the resulting commit identifier.
func (c *HubClient) SuperSquash(repoId, repoType, commitMessage string) (string, error) {
	if err := validateRepoId(repoId); err != nil {
		return "", err
	}
	url := fmt.Sprintf("/api/%s/%s/super-squash/main", getAPIPrefix(repoType), repoId)
	resp, err := c.doRequest("POST", url, map[string]interface{}{"message": commitMessage}, nil)
	if err != nil {
		return "", err
	}
	var result SuperSquashResponse
	if err := parseResponse(resp, &result); err != nil {
		return "", err
	}
	if result.Error != "" {
		return "", fmt.Errorf("super-squash: %s", result.Error)
	}
	return result.CommitID, nil
}

// AuthCheck verifies whether the client has the necessary read or write permissions for the specified repository.
func (c *HubClient) AuthCheck(repoId, repoType string, write bool) error {
	if err := validateRepoId(repoId); err != nil {
		return err
	}
	path := fmt.Sprintf("/api/%s/%s/auth-check", getAPIPrefix(repoType), repoId)
	if write {
		path += "/write"
	}
	resp, err := c.doRequest("GET", path, nil, nil)
	if err != nil {
		return err
	}
	return parseResponse(resp, nil)
}

// RepoExists reports whether the specified repository exists on the Hugging Face Hub.
// It returns true even if the repository is private or unauthorized, as long as it exists.
func (c *HubClient) RepoExists(repoId, repoType string) (bool, error) {
	if err := validateRepoId(repoId); err != nil {
		return false, err
	}
	path := fmt.Sprintf("/api/%s/%s", getAPIPrefix(repoType), repoId)
	resp, err := c.doRequest("GET", path, nil, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	case http.StatusForbidden, http.StatusUnauthorized:
		// Репо существует, но доступ ограничен
		return true, nil
	default:
		return false, fmt.Errorf("unexpected status %d for RepoExists", resp.StatusCode)
	}
}

// MoveRepo renames or transfers a repository from one namespace/name to another.
// It validates both the source and destination paths, ensuring the source exists and the destination is not occupied.
func (c *HubClient) MoveRepo(fromId, toId, repoType string) error {
	if err := validateRepoId(fromId); err != nil {
		return fmt.Errorf("source: %w", err)
	}
	if err := validateRepoId(toId); err != nil {
		return fmt.Errorf("destination: %w", err)
	}

	// Check the source
	sourceExists, err := c.RepoExists(fromId, repoType)
	if err != nil {
		return fmt.Errorf("failed to verify source repo: %w", err)
	}
	if !sourceExists {
		return fmt.Errorf("source repository '%s' does not exist", fromId)
	}

	// Check that dest is not busy - HF will not overwrite an existing repo
	destExists, err := c.RepoExists(toId, repoType)
	if err != nil {
		return fmt.Errorf("failed to verify destination repo: %w", err)
	}
	if destExists {
		return fmt.Errorf("destination repository '%s' already exists, cannot overwrite", toId)
	}

	resp, err := c.doRequest("POST", "/api/repos/move", map[string]interface{}{
		"fromRepo": fromId,
		"toRepo":   toId,
		"type":     repoType,
	}, nil)
	if err != nil {
		return err
	}
	return parseResponse(resp, nil)
}

// UpdateRepoSettings modifies the configuration parameters of an existing repository.
func (c *HubClient) UpdateRepoSettings(repoId, repoType string, settings map[string]interface{}) error {
	if err := validateRepoId(repoId); err != nil {
		return err
	}
	if len(settings) == 0 {
		return fmt.Errorf("no settings provided")
	}
	path := fmt.Sprintf("/api/%s/%s/settings", getAPIPrefix(repoType), repoId)
	resp, err := c.doRequest("PUT", path, settings, nil)
	if err != nil {
		return err
	}
	return parseResponse(resp, nil)
}
