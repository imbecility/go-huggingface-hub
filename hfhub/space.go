package hfhub

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// SpaceRuntime represents the runtime configuration, hardware allocation, and execution state of a Hugging Face Space.
type SpaceRuntime struct {
	Stage             string `json:"stage"`
	Hardware          string `json:"hardware"`
	RequestedHardware string `json:"requested_hardware"`
	SleepTime         int    `json:"gcTimeout"`
}

// SpaceVariable represents a key-value configuration pair defined within a Hugging Face Space.
type SpaceVariable struct {
	Key         string `json:"key"`
	Value       string `json:"value"`
	Description string `json:"description,omitempty"`
}

// AddSpaceSecret adds or updates a secret key-value pair for the specified Space repository.
func (c *HubClient) AddSpaceSecret(repoId, key, value, description string) error {
	if err := validateRepoId(repoId); err != nil {
		return err
	}
	payload := map[string]string{"key": key, "value": value}
	if description != "" {
		payload["description"] = description
	}
	return c.updateSpaceKV(repoId, "secrets", "POST", payload)
}

// DeleteSpaceSecret removes a secret key-value pair from the specified Space repository.
func (c *HubClient) DeleteSpaceSecret(repoId, key string) error {
	if err := validateRepoId(repoId); err != nil {
		return err
	}
	return c.updateSpaceKV(repoId, "secrets", "DELETE", map[string]string{"key": key})
}

// AddSpaceVariable adds or updates an environment variable for the specified Space repository.
func (c *HubClient) AddSpaceVariable(repoId, key, value, description string) error {
	if err := validateRepoId(repoId); err != nil {
		return err
	}
	payload := map[string]string{"key": key, "value": value}
	if description != "" {
		payload["description"] = description
	}
	return c.updateSpaceKV(repoId, "variables", "POST", payload)
}

// DeleteSpaceVariable removes an environment variable from the specified Space repository.
func (c *HubClient) DeleteSpaceVariable(repoId, key string) error {
	if err := validateRepoId(repoId); err != nil {
		return err
	}
	return c.updateSpaceKV(repoId, "variables", "DELETE", map[string]string{"key": key})
}

// GetSpaceVariables retrieves all environment variables configured for the specified Space repository.
func (c *HubClient) GetSpaceVariables(repoId string) (map[string]SpaceVariable, error) {
	if err := validateRepoId(repoId); err != nil {
		return nil, err
	}
	url := fmt.Sprintf("/api/spaces/%s/variables", repoId)
	resp, err := c.doRequest("GET", url, nil, nil)
	if err != nil {
		return nil, err
	}

	var raw map[string]interface{}
	if err := parseResponse(resp, &raw); err != nil {
		return nil, err
	}

	result := make(map[string]SpaceVariable, len(raw))
	for k, vData := range raw {
		vMap, ok := vData.(map[string]interface{})
		if !ok {
			continue
		}
		sv := SpaceVariable{Key: k}
		if val, ok := vMap["value"].(string); ok {
			sv.Value = val
		}
		if desc, ok := vMap["description"].(string); ok {
			sv.Description = desc
		}
		result[k] = sv
	}
	return result, nil
}

// updateSpaceKV performs an HTTP request to modify or delete a key-value configuration (secret or variable) in a Space.
func (c *HubClient) updateSpaceKV(repoId, kvType, method string, payload map[string]string) error {
	url := fmt.Sprintf("/api/spaces/%s/%s", repoId, kvType)
	resp, err := c.doRequest(method, url, payload, nil)
	if err != nil {
		return err
	}
	return parseResponse(resp, nil)
}

// GetSpaceRuntime retrieves the current runtime status, hardware configuration, and sleep settings of the specified Space.
func (c *HubClient) GetSpaceRuntime(repoId string) (*SpaceRuntime, error) {
	if err := validateRepoId(repoId); err != nil {
		return nil, err
	}
	url := fmt.Sprintf("/api/spaces/%s/runtime", repoId)
	resp, err := c.doRequest("GET", url, nil, nil)
	if err != nil {
		return nil, err
	}

	var raw map[string]interface{}
	if err := parseResponse(resp, &raw); err != nil {
		return nil, err
	}

	rt := &SpaceRuntime{}
	if stage, ok := raw["stage"].(string); ok {
		rt.Stage = stage
	}
	if gct, ok := raw["gcTimeout"].(float64); ok {
		rt.SleepTime = int(gct)
	}
	if hw, ok := raw["hardware"].(map[string]interface{}); ok {
		if cur, ok := hw["current"].(string); ok {
			rt.Hardware = cur
		}
		if req, ok := hw["requested"].(string); ok {
			rt.RequestedHardware = req
		}
	}
	return rt, nil
}

// PauseSpace pauses the execution of the specified Space repository and returns its updated runtime status.
func (c *HubClient) PauseSpace(repoId string) (*SpaceRuntime, error) {
	if err := validateRepoId(repoId); err != nil {
		return nil, err
	}
	return c.triggerSpaceAction(repoId, "pause", nil)
}

// RestartSpace restarts the specified Space repository, optionally performing a factory reboot to rebuild the container.
func (c *HubClient) RestartSpace(repoId string, factoryReboot bool) (*SpaceRuntime, error) {
	if err := validateRepoId(repoId); err != nil {
		return nil, err
	}
	url := fmt.Sprintf("/api/spaces/%s/restart", repoId)
	if factoryReboot {
		url += "?factory=true"
	}
	resp, err := c.doRequest("POST", url, nil, nil)
	if err != nil {
		return nil, err
	}
	if err := parseResponse(resp, nil); err != nil {
		return nil, err
	}
	return c.GetSpaceRuntime(repoId)
}

// triggerSpaceAction executes a lifecycle action on the specified Space and returns the updated runtime status.
func (c *HubClient) triggerSpaceAction(repoId, action string, payload interface{}) (*SpaceRuntime, error) {
	url := fmt.Sprintf("/api/spaces/%s/%s", repoId, action)
	resp, err := c.doRequest("POST", url, payload, nil)
	if err != nil {
		return nil, err
	}
	if err := parseResponse(resp, nil); err != nil {
		return nil, err
	}
	return c.GetSpaceRuntime(repoId)
}

// FetchSpaceLogs streams container execution or build logs from the specified Space repository via Server-Sent Events (SSE).
// If follow is false, it reads logs until the context deadline or a default timeout is reached.
// If follow is true, it streams logs continuously until the provided context is canceled.
func (c *HubClient) FetchSpaceLogs(ctx context.Context, repoId string, build bool, follow bool) (<-chan string, error) {
	if err := validateRepoId(repoId); err != nil {
		return nil, err
	}

	logType := "run"
	if build {
		logType = "build"
	}

	// For non-follow mode, create a child context with a timeout.
	// Important: cancel is passed to the goroutine rather than called with defer here -
	// otherwise the context will be canceled before the goroutine has time to read the buffer.
	streamCtx := ctx
	var cancelFn context.CancelFunc
	if !follow {
		streamCtx, cancelFn = context.WithTimeout(ctx, 5*time.Second)
	}

	url := fmt.Sprintf("%s/api/spaces/%s/logs/%s", c.BaseURL, repoId, logType)
	req, err := http.NewRequestWithContext(streamCtx, "GET", url, nil)
	if err != nil {
		if cancelFn != nil {
			cancelFn()
		}
		return nil, err
	}
	c.setHeaders(req, nil)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		if cancelFn != nil {
			cancelFn()
		}
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		if cancelFn != nil {
			cancelFn()
		}
		return nil, fmt.Errorf("logs stream returned HTTP %d", resp.StatusCode)
	}

	logsCh := make(chan string, 64) // buffered channel so as not to block the goroutine

	go func() {
		defer func(Body io.ReadCloser) {
			err := Body.Close()
			if err != nil {
				fmt.Printf("HubClient.FetchSpaceLogs: failed to close resp.Body: %v\n", err)
			}
		}(resp.Body)
		defer close(logsCh)
		if cancelFn != nil {
			defer cancelFn() // cancel the context when the goroutine finishes
		}

		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 64*1024), 10*1024*1024)

		for scanner.Scan() {
			select {
			case <-ctx.Done(): // listen to the external ctx, not streamCtx
				return
			default:
				line := scanner.Bytes()
				if !bytes.HasPrefix(line, []byte("data: {")) {
					continue
				}
				var evt struct {
					Data string `json:"data"`
				}
				if err := json.Unmarshal(bytes.TrimPrefix(line, []byte("data: ")), &evt); err == nil && evt.Data != "" {
					select {
					case logsCh <- evt.Data:
					case <-ctx.Done():
						return
					}
				}
			}
		}
	}()

	return logsCh, nil
}
