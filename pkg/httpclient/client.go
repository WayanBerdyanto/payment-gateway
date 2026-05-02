// Package httpclient provides a reusable HTTP client with retry logic,
// configurable timeouts, and request/response logging.
//
// Learning Notes:
//   - Uses exponential backoff for retries
//   - Supports context for cancellation and deadline propagation
//   - Wraps net/http.Client with additional capabilities
//   - All provider implementations share this client
package httpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"time"
)

// Client is a configurable HTTP client with retry and logging capabilities.
type Client struct {
	httpClient *http.Client
	maxRetries int
	baseDelay  time.Duration
	logger     *log.Logger
	debug      bool
}

// Option is a functional option for configuring the Client.
type Option func(*Client)

// WithTimeout sets the HTTP client timeout.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		c.httpClient.Timeout = d
	}
}

// WithMaxRetries sets the maximum number of retry attempts for failed requests.
func WithMaxRetries(n int) Option {
	return func(c *Client) {
		c.maxRetries = n
	}
}

// WithBaseDelay sets the base delay for exponential backoff between retries.
func WithBaseDelay(d time.Duration) Option {
	return func(c *Client) {
		c.baseDelay = d
	}
}

// WithLogger sets a custom logger for request/response logging.
func WithLogger(l *log.Logger) Option {
	return func(c *Client) {
		c.logger = l
	}
}

// WithDebug enables detailed request/response logging.
func WithDebug(enabled bool) Option {
	return func(c *Client) {
		c.debug = enabled
	}
}

// New creates a new HTTP client with the given options.
// Default configuration: 30s timeout, 3 retries, 1s base delay.
func New(opts ...Option) *Client {
	c := &Client{
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		maxRetries: 3,
		baseDelay:  1 * time.Second,
		logger:     log.Default(),
		debug:      false,
	}

	for _, opt := range opts {
		opt(c)
	}

	return c
}

// Request represents an HTTP request to be made.
type Request struct {
	Method  string
	URL     string
	Headers map[string]string
	Body    interface{} // Will be JSON-encoded if not nil
}

// Response represents the HTTP response received.
type Response struct {
	StatusCode int
	Headers    http.Header
	Body       []byte
}

// Do performs an HTTP request with retry logic and returns the response.
// It uses exponential backoff for retries on 5xx errors and network failures.
//
// Learning Notes:
//   - Only retries on 5xx status codes (server errors)
//   - Does NOT retry on 4xx (client errors) as they indicate bad input
//   - Uses exponential backoff: delay = baseDelay * 2^attempt
//   - Respects context cancellation at every retry step
func (c *Client) Do(ctx context.Context, req *Request) (*Response, error) {
	var lastErr error

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff: 1s, 2s, 4s, 8s...
			delay := c.baseDelay * time.Duration(math.Pow(2, float64(attempt-1)))
			c.logger.Printf("[httpclient] retry attempt %d/%d, waiting %v", attempt, c.maxRetries, delay)

			select {
			case <-ctx.Done():
				return nil, fmt.Errorf("request cancelled during retry: %w", ctx.Err())
			case <-time.After(delay):
			}
		}

		resp, err := c.doOnce(ctx, req)
		if err != nil {
			lastErr = err
			c.logger.Printf("[httpclient] request failed: %v", err)
			continue
		}

		// Don't retry on client errors (4xx), only on server errors (5xx)
		if resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("server error: status %d", resp.StatusCode)
			c.logger.Printf("[httpclient] server error %d, will retry", resp.StatusCode)
			continue
		}

		return resp, nil
	}

	return nil, fmt.Errorf("max retries exceeded: %w", lastErr)
}

// doOnce performs a single HTTP request without retries.
func (c *Client) doOnce(ctx context.Context, req *Request) (*Response, error) {
	// Encode body if present
	var bodyReader io.Reader
	if req.Body != nil {
		jsonBody, err := json.Marshal(req.Body)
		if err != nil {
			return nil, fmt.Errorf("marshal request body: %w", err)
		}
		bodyReader = bytes.NewReader(jsonBody)

		if c.debug {
			c.logger.Printf("[httpclient] → %s %s\n  Body: %s", req.Method, req.URL, string(jsonBody))
		}
	} else if c.debug {
		c.logger.Printf("[httpclient] → %s %s", req.Method, req.URL)
	}

	// Create HTTP request with context
	httpReq, err := http.NewRequestWithContext(ctx, req.Method, req.URL, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	// Set headers
	if req.Body != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	for key, value := range req.Headers {
		httpReq.Header.Set(key, value)
	}

	// Execute request
	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("execute request: %w", err)
	}
	defer httpResp.Body.Close()

	// Read response body
	body, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	if c.debug {
		c.logger.Printf("[httpclient] ← %d %s\n  Body: %s", httpResp.StatusCode, req.URL, string(body))
	}

	return &Response{
		StatusCode: httpResp.StatusCode,
		Headers:    httpResp.Header,
		Body:       body,
	}, nil
}

// DecodeJSON is a helper to decode a JSON response body into the given target.
func DecodeJSON(body []byte, target interface{}) error {
	if err := json.Unmarshal(body, target); err != nil {
		return fmt.Errorf("decode json response: %w", err)
	}
	return nil
}
