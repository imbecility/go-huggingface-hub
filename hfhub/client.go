package hfhub

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const defaultBaseURL = "https://huggingface.co"

// defaultTimeout - a reasonable timeout for normal API requests.
// Downloading and uploading files use separate http.Clients without a timeout so that large files don't get cut off.
const defaultTimeout = 60 * time.Second

// HubClient manages interactions with the Hugging Face Hub API.
// It encapsulates HTTP clients for standard API requests and large file transfers,
// and handles thread-safe authentication state.
type HubClient struct {
	BaseURL    string
	HTTPClient *http.Client // for api requests with timeout
	fileClient *http.Client // for file transfer without timeout
	Auth       *Auth
	authMu     sync.RWMutex
}

// NewHubClient returns a new HubClient initialized with default timeouts and base URLs.
// It attempts to load authentication credentials from the environment (HF_TOKEN), otherwise anonymous access.
// When receiving a 401/403, the client will automatically try to download the token and retry the request.
func NewHubClient() *HubClient {
	return &HubClient{
		BaseURL:    defaultBaseURL,
		HTTPClient: &http.Client{Timeout: defaultTimeout},
		fileClient: &http.Client{}, // no timeout - files can be large
		Auth:       NewAuthFromEnv(),
	}
}

// doRequest executes an HTTP request and automatically retries with loaded credentials
// if the initial anonymous request returns an unauthorized or forbidden status code.
func (c *HubClient) doRequest(method, endpoint string, body interface{}, headers map[string]string) (*http.Response, error) {
	resp, err := c.doRequestOnce(method, endpoint, body, headers)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		c.authMu.RLock()
		isAnon := c.Auth == nil
		c.authMu.RUnlock()
		if isAnon {
			auth, authErr := EnsureAuth()
			if authErr != nil {
				return resp, nil
			}
			c.authMu.Lock()
			c.Auth = auth
			c.authMu.Unlock()
			err := resp.Body.Close()
			if err != nil {
				fmt.Printf("HubClient.doRequest: failed to close response body: %v\n", err)
			}
			resp, err = c.doRequestOnce(method, endpoint, body, headers)
		}
	}
	return resp, err
}

// doRequestOnce executes a single HTTP request without any credential retry logic.
func (c *HubClient) doRequestOnce(method, endpoint string, body interface{}, headers map[string]string) (*http.Response, error) {
	reqBody, err := c.prepareRequestBody(body)
	if err != nil {
		return nil, err
	}

	fullURL := c.prepareFullURL(endpoint)
	req, err := http.NewRequest(method, fullURL, reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request %s %s: %w", method, fullURL, err)
	}

	c.setHeaders(req, headers)
	return c.HTTPClient.Do(req)
}

// prepareRequestBody serializes the provided interface into a JSON-encoded reader.
// It returns nil if the input body is nil.
func (c *HubClient) prepareRequestBody(body interface{}) (io.Reader, error) {
	if body == nil {
		return nil, nil
	}
	data, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request body: %w", err)
	}
	return bytes.NewBuffer(data), nil
}

// prepareFullURL constructs an absolute URL by appending the endpoint to the base URL
// if the endpoint is not already an absolute URL.
func (c *HubClient) prepareFullURL(endpoint string) string {
	if strings.HasPrefix(endpoint, "http://") || strings.HasPrefix(endpoint, "https://") {
		return endpoint
	}
	return c.BaseURL + endpoint
}

// setHeaders applies default content-type, authentication, and custom headers to the request.
func (c *HubClient) setHeaders(req *http.Request, headers map[string]string) {
	c.authMu.RLock()
	auth := c.Auth
	c.authMu.RUnlock()
	if h := auth.Header(); h != "" {
		req.Header.Set("Authorization", h)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
}

// parseResponse decodes a successful HTTP response into the provided destination interface
// or returns a structured error if the response indicates a failure.
// It guarantees that the response body is closed.
func parseResponse(resp *http.Response, v interface{}) error {
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if v == nil {
			return nil
		}
		return json.NewDecoder(resp.Body).Decode(v)
	}

	rawBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("%w (HTTP %d)", ErrUnauthorized, resp.StatusCode)
	}
	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%w (HTTP %d)", ErrNotFound, resp.StatusCode)
	}

	var errResp map[string]interface{}
	if json.Unmarshal(rawBody, &errResp) == nil {
		if msg, ok := errResp["message"].(string); ok && msg != "" {
			return NewAPIError(resp.StatusCode, msg)
		}
		if msg, ok := errResp["error"].(string); ok && msg != "" {
			return NewAPIError(resp.StatusCode, msg)
		}
	}

	return NewAPIError(resp.StatusCode, fmt.Sprintf("%s: %s", resp.Status, string(rawBody)))
}
