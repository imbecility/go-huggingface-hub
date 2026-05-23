package hfhub

import (
	"fmt"
)

// RepoSibling represents a file entry within a Hugging Face repository.
type RepoSibling struct {
	Rfilename string `json:"rfilename"`
}

// ModelInfo holds metadata and file listings for a repository returned by the Hugging Face Hub API.
type ModelInfo struct {
	ID       string        `json:"id"`
	Siblings []RepoSibling `json:"siblings"`
}

// RepoInfo retrieves metadata and file listings for a specified repository type (such as model, dataset, or space) from the Hugging Face Hub.
func (c *HubClient) RepoInfo(repoId, repoType string) (*ModelInfo, error) {
	path := fmt.Sprintf("/api/%s/%s", getAPIPrefix(repoType), repoId)
	resp, err := c.doRequest("GET", path, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("repo info request failed: %w", err)
	}
	var info ModelInfo
	if err := parseResponse(resp, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

// ModelInfo retrieves metadata specifically for a model repository, serving as a backward-compatible wrapper around RepoInfo.
func (c *HubClient) ModelInfo(repoId string) (*ModelInfo, error) {
	return c.RepoInfo(repoId, "model")
}
