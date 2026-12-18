package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/dl-alexandre/cli-tools/retry"
)

type Client struct {
	httpClient *http.Client
	limiter    *RateLimiter
	maxRetries int
	userAgent  string
}

func New(httpClient *http.Client, limiter *RateLimiter, maxRetries int, userAgent string) *Client {
	if maxRetries <= 0 {
		maxRetries = 5
	}
	if userAgent == "" {
		userAgent = "mpr-cli/0.1"
	}
	return &Client{
		httpClient: httpClient,
		limiter:    limiter,
		maxRetries: maxRetries,
		userAgent:  userAgent,
	}
}

func (c *Client) Get(ctx context.Context, url string) ([]byte, int, error) {
	type response struct {
		body   []byte
		status int
	}

	result := retry.Do(ctx, retry.Config{
		MaxAttempts:  c.maxRetries,
		InitialDelay: time.Second,
		MaxDelay:     30 * time.Second,
		Multiplier:   2,
	}, func(ctx context.Context) retry.Result[response] {
		if c.limiter != nil {
			c.limiter.Wait(ctx)
		}
		if err := ctx.Err(); err != nil {
			return retry.Result[response]{Err: err}
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return retry.Result[response]{Err: err}
		}
		req.Header.Set("User-Agent", c.userAgent)

		resp, err := c.httpClient.Do(req)
		if err != nil {
			if isRetryableError(err) {
				return retry.Result[response]{Err: err, Retry: true}
			}
			return retry.Result[response]{Err: err}
		}

		body, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil {
			return retry.Result[response]{Value: response{status: resp.StatusCode}, Err: readErr}
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return retry.Result[response]{Value: response{body: body, status: resp.StatusCode}}
		}

		if isRetryableStatus(resp.StatusCode) {
			result := retry.Result[response]{
				Value: response{body: body, status: resp.StatusCode},
				Err:   fmt.Errorf("http %d", resp.StatusCode),
				Retry: true,
			}
			if wait, ok := retry.RetryAfter(resp.Header.Get("Retry-After")); ok {
				result.RetryAfter = wait
			}
			return result
		}

		return retry.Result[response]{Value: response{body: body, status: resp.StatusCode}, Err: fmt.Errorf("http %d", resp.StatusCode)}
	})

	if result.Err != nil {
		if result.Retry {
			return result.Value.body, result.Value.status, fmt.Errorf("request failed after retries: %w", result.Err)
		}
		return result.Value.body, result.Value.status, result.Err
	}
	return result.Value.body, result.Value.status, nil
}

func isRetryableStatus(code int) bool {
	if code == http.StatusTooManyRequests {
		return true
	}
	return code >= 500 && code <= 599
}

func isRetryableError(err error) bool {
	var netErr net.Error
	if errors.As(err, &netErr) {
		return netErr.Timeout()
	}
	return false
}
