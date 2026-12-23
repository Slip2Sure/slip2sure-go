// Package slip2surego is the Go SDK for the Slip2Sure slip verification API.
//
// Create a client with New and verify slips with ScanTruemoneySlip or
// ScanBankSlipByPayload. Every call takes a context.Context so it can be
// cancelled or bounded by the caller.
//
//	client := slip2surego.New("YOUR_API_KEY")
//	result, err := client.ScanBankSlipByPayload(ctx, "YOUR_QR_CODE")
package slip2surego

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	s2serrors "github.com/Slip2Sure/slip2sure-go/v2/errors"
)

// Defaults applied to any Slip2SureAPI field left at its zero value.
const (
	DefaultBaseURL      = "https://api.slip2sure.com/api/v0"
	DefaultTimeout      = 30 * time.Second
	DefaultMaxRetries   = 2
	DefaultRetryBackoff = 500 * time.Millisecond
)

// maxRetryBackoff caps exponential growth so a long retry chain cannot stall
// a call well past what the caller expected.
const maxRetryBackoff = 10 * time.Second

// Slip2SureAPI is a Slip2Sure API client. It is safe for concurrent use.
//
// Prefer New, which applies the defaults explicitly. A zero value with only
// ApiToken set also works, so existing code keeps compiling.
type Slip2SureAPI struct {
	// ApiToken is the Application API Key, sent as the x-api-key header.
	// Required by the slip verification and transaction endpoints.
	ApiToken string

	// UserApiToken is the User API Token, sent as an Authorization bearer
	// token. Required by the credit and application management endpoints,
	// which the Application API Key cannot authenticate.
	UserApiToken string

	// BaseURL overrides the API root, for staging or for a local mock.
	// Empty means DefaultBaseURL.
	BaseURL string

	// HTTPClient is the client used for requests, letting you supply your
	// own transport, proxy or instrumentation. Nil means
	// http.DefaultClient. Timeout is applied through the request context,
	// so it is honoured whichever client is used.
	HTTPClient *http.Client

	// Timeout bounds one whole call including retries. Zero means
	// DefaultTimeout; negative means no timeout.
	Timeout time.Duration

	// MaxRetries is how many times a failed request is retried. Zero means
	// DefaultMaxRetries; negative disables retries.
	MaxRetries int

	// RetryBackoff is the base delay for exponential backoff with jitter.
	// Zero means DefaultRetryBackoff.
	RetryBackoff time.Duration

	// APIVersion is sent as x-api-version. Empty means APIVersion
	// ("2026-12-08"); set "2025-02-07" to keep the old error names.
	APIVersion string
}

// Option configures a Slip2SureAPI built by New.
type Option func(*Slip2SureAPI)

// New returns a client for apiToken with the given options applied.
func New(apiToken string, opts ...Option) *Slip2SureAPI {
	client := &Slip2SureAPI{ApiToken: apiToken}
	for _, opt := range opts {
		opt(client)
	}
	return client
}

// WithUserApiToken sets the User API Token used by the credit and
// application management endpoints.
func WithUserApiToken(userApiToken string) Option {
	return func(c *Slip2SureAPI) { c.UserApiToken = userApiToken }
}

// WithAPIVersion pins the API version sent as x-api-version.
func WithAPIVersion(version string) Option {
	return func(c *Slip2SureAPI) { c.APIVersion = version }
}

// WithBaseURL overrides the API root.
func WithBaseURL(baseURL string) Option {
	return func(c *Slip2SureAPI) { c.BaseURL = baseURL }
}

// WithHTTPClient supplies the *http.Client used for requests.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(c *Slip2SureAPI) { c.HTTPClient = httpClient }
}

// WithTimeout bounds one whole call including retries. Pass a negative
// duration to disable the timeout.
func WithTimeout(timeout time.Duration) Option {
	return func(c *Slip2SureAPI) { c.Timeout = timeout }
}

// WithMaxRetries sets how many times a failed request is retried. Pass a
// negative value to disable retries.
func WithMaxRetries(maxRetries int) Option {
	return func(c *Slip2SureAPI) { c.MaxRetries = maxRetries }
}

// WithRetryBackoff sets the base delay for exponential backoff.
func WithRetryBackoff(backoff time.Duration) Option {
	return func(c *Slip2SureAPI) { c.RetryBackoff = backoff }
}

func (cfg *Slip2SureAPI) baseURL() string {
	if cfg.BaseURL == "" {
		return DefaultBaseURL
	}
	return strings.TrimRight(cfg.BaseURL, "/")
}

func (cfg *Slip2SureAPI) apiVersion() string {
	if cfg.APIVersion == "" {
		return APIVersion
	}
	return cfg.APIVersion
}

func (cfg *Slip2SureAPI) httpClient() *http.Client {
	if cfg.HTTPClient == nil {
		return http.DefaultClient
	}
	return cfg.HTTPClient
}

func (cfg *Slip2SureAPI) timeout() time.Duration {
	if cfg.Timeout == 0 {
		return DefaultTimeout
	}
	if cfg.Timeout < 0 {
		return 0
	}
	return cfg.Timeout
}

func (cfg *Slip2SureAPI) maxRetries() int {
	if cfg.MaxRetries == 0 {
		return DefaultMaxRetries
	}
	if cfg.MaxRetries < 0 {
		return 0
	}
	return cfg.MaxRetries
}

func (cfg *Slip2SureAPI) retryBackoff() time.Duration {
	if cfg.RetryBackoff <= 0 {
		return DefaultRetryBackoff
	}
	return cfg.RetryBackoff
}

// authMode selects which credential a request authenticates with.
type authMode int

const (
	// authAPIKey sends the Application API Key as x-api-key.
	authAPIKey authMode = iota
	// authUserToken sends the User API Token as an Authorization bearer.
	authUserToken
)

// requestSpec describes one API call.
type requestSpec struct {
	method      string
	path        string
	query       url.Values
	contentType string
	// body is held as a []byte rather than an io.Reader so each retry can
	// send a fresh reader over the same bytes; a consumed reader cannot be
	// replayed.
	body []byte
	auth authMode
	// retryable gates automatic retries. It is false for calls whose
	// side effect must not happen twice, such as creating an application
	// or rotating a key, where a retried 502 could duplicate the effect.
	retryable bool
	// noRetryIfLost narrows retryable to failures where the request was
	// certainly not processed, for calls whose answer changes when they are
	// repeated.
	noRetryIfLost bool
	// allowEmptyBody permits a success response with no body, as returned
	// by DELETE with 204 No Content.
	allowEmptyBody bool
	// accept overrides the Accept header; empty means application/json.
	accept string
}

// request sends spec and returns the successful response's body and headers.
func (cfg *Slip2SureAPI) request(ctx context.Context, spec requestSpec) ([]byte, http.Header, error) {
	if err := cfg.checkAuth(spec.auth); err != nil {
		return nil, nil, err
	}
	if ctx == nil {
		ctx = context.Background()
	}

	if timeout := cfg.timeout(); timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	url := cfg.baseURL() + spec.path
	if len(spec.query) > 0 {
		url += "?" + spec.query.Encode()
	}

	attempts := 1
	if spec.retryable {
		attempts = cfg.maxRetries() + 1
	}

	var lastErr error
	var retryAfter time.Duration

	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			if err := sleepCtx(ctx, cfg.backoffFor(attempt, retryAfter)); err != nil {
				return nil, nil, errors.Join(err, lastErr)
			}
		}
		retryAfter = 0

		respBody, status, header, err := cfg.attempt(ctx, url, spec)
		isLast := attempt == attempts-1

		if err != nil {
			// A cancelled or expired context is the caller's decision,
			// never something to retry around.
			if ctx.Err() != nil {
				return nil, nil, err
			}
			lastErr = err
			if isLast || spec.noRetryIfLost {
				return nil, nil, err
			}
			continue
		}

		if status >= 400 {
			apiErr := s2serrors.ParseResponse(respBody, status, header)
			if isLast || !isRetryableStatus(status) || (spec.noRetryIfLost && isLostAnswerStatus(status)) {
				return nil, nil, apiErr
			}
			lastErr = apiErr
			retryAfter = parseRetryAfter(header.Get("Retry-After"))
			continue
		}

		return respBody, header, nil
	}

	return nil, nil, lastErr
}

// requestJSON sends spec and decodes the response into out.
func (cfg *Slip2SureAPI) requestJSON(ctx context.Context, spec requestSpec, out any) error {
	body, _, err := cfg.request(ctx, spec)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if spec.allowEmptyBody && len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("failed to parse response: %w", err)
	}
	return nil
}

// checkAuth verifies the credential the request needs is configured, so a
// missing token fails locally instead of as an opaque 401.
func (cfg *Slip2SureAPI) checkAuth(auth authMode) error {
	switch auth {
	case authUserToken:
		if cfg.UserApiToken == "" {
			return s2serrors.New(
				s2serrors.CodeUnauthorized,
				"no User API Token configured; set WithUserApiToken",
				0,
			)
		}
	default:
		if cfg.ApiToken == "" {
			return s2serrors.New(
				s2serrors.CodeUnauthorized,
				"no Application API Key configured",
				0,
			)
		}
	}
	return nil
}

// attempt performs a single HTTP round trip and reads the whole body.
func (cfg *Slip2SureAPI) attempt(ctx context.Context, url string, spec requestSpec) ([]byte, int, http.Header, error) {
	var reader io.Reader
	if spec.body != nil {
		reader = bytes.NewReader(spec.body)
	}

	req, err := http.NewRequestWithContext(ctx, spec.method, url, reader)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("failed to create request: %w", err)
	}
	if spec.contentType != "" {
		req.Header.Set("Content-Type", spec.contentType)
	}
	if spec.auth == authUserToken {
		req.Header.Set("Authorization", "Bearer "+cfg.UserApiToken)
	} else {
		req.Header.Set("x-api-key", cfg.ApiToken)
	}
	if spec.accept != "" {
		req.Header.Set("Accept", spec.accept)
	} else {
		req.Header.Set("Accept", "application/json")
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("x-api-version", cfg.apiVersion())

	resp, err := cfg.httpClient().Do(req)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("request failed: %w", err)
	}
	// Deferred so the body is closed even if reading it fails, which the
	// previous explicit Close on the happy path alone would leak.
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("failed to read response: %w", err)
	}

	return respBody, resp.StatusCode, resp.Header, nil
}

// backoffFor returns the delay before the given attempt, honouring a
// Retry-After hint from the server over the computed backoff.
func (cfg *Slip2SureAPI) backoffFor(attempt int, retryAfter time.Duration) time.Duration {
	if retryAfter > 0 {
		if retryAfter > maxRetryBackoff {
			return maxRetryBackoff
		}
		return retryAfter
	}

	backoff := cfg.retryBackoff() << (attempt - 1)
	if backoff <= 0 || backoff > maxRetryBackoff {
		backoff = maxRetryBackoff
	}
	// Full jitter, so concurrent clients retrying after the same outage do
	// not line up into a second thundering herd.
	return backoff/2 + time.Duration(rand.Int63n(int64(backoff/2)+1))
}

// isRetryableStatus reports whether a status is worth retrying.
//
// Verification costs credits, so this deliberately excludes 500: the request
// may have been processed and billed before failing, and retrying it could
// bill the caller twice. The statuses listed here all mean the request did
// not reach or complete processing.
func isRetryableStatus(status int) bool {
	switch status {
	case http.StatusRequestTimeout, // 408
		http.StatusTooManyRequests,    // 429
		http.StatusBadGateway,         // 502
		http.StatusServiceUnavailable, // 503
		http.StatusGatewayTimeout:     // 504
		return true
	default:
		return false
	}
}

// isLostAnswerStatus reports whether a retryable status can also mean the API
// did the work and only its answer was lost on the way back.
func isLostAnswerStatus(status int) bool {
	switch status {
	case http.StatusRequestTimeout, http.StatusBadGateway, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

// parseRetryAfter reads a Retry-After header in either of its forms, a delay
// in seconds or an HTTP date.
func parseRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds <= 0 {
			return 0
		}
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(value); err == nil {
		if delay := time.Until(when); delay > 0 {
			return delay
		}
	}
	return 0
}

// sleepCtx waits for delay, returning early if ctx is done.
func sleepCtx(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
