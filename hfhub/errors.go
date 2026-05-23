package hfhub

import (
	"errors"
	"fmt"
	"io"
	"net/http"
)

var (
	// ErrUnauthorized indicates that the request lacks valid authentication credentials.
	ErrUnauthorized = errors.New("unauthorized: a valid HF_TOKEN is required for this operation")
	// ErrNotFound indicates that the requested repository or resource could not be found.
	ErrNotFound = errors.New("not found: repository or resource does not exist")
)

// APIError represents an error returned by the Hugging Face API,
// encapsulating the HTTP status code and the server's error message.
type APIError struct {
	StatusCode int
	Message    string
}

// Error returns the formatted string representation of the API error.
func (e *APIError) Error() string {
	return fmt.Sprintf("API error %d: %s", e.StatusCode, e.Message)
}

// NewAPIError returns a new APIError initialized with the given status code and message.
func NewAPIError(statusCode int, message string) *APIError {
	return &APIError{StatusCode: statusCode, Message: message}
}

// CreateApiError parses an HTTP response to construct and return a structured API error.
// It guarantees that the response body is closed after reading.
func CreateApiError(resp *http.Response) error {
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	return NewAPIError(resp.StatusCode, fmt.Sprintf("%s: %s", resp.Status, string(body)))
}
