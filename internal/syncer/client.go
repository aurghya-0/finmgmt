package syncer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/aurghya-0/finmgmt/internal/syncapi"
)

// ConflictError reports that the server is at a different revision than the
// client's last synced revision.
type ConflictError struct {
	Status syncapi.Status
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("server is at revision %d (use finmgmt sync pull or push -force)", e.Status.Revision)
}

// HTTPError is a non-2xx response from the sync server.
type HTTPError struct {
	Code    int
	Message string
}

func (e *HTTPError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("server returned HTTP %d", e.Code)
}

// Client talks to a remote finmgmt server.
type Client struct {
	BaseURL string
	Token   string
	Device  string
	HTTP    *http.Client
}

// NewClient validates cfg.URL and returns a client.
func NewClient(cfg Config) (*Client, error) {
	base, err := NormalizeURL(cfg.URL)
	if err != nil {
		return nil, err
	}
	return &Client{
		BaseURL: base,
		Token:   strings.TrimSpace(cfg.Token),
		Device:  SanitizeDevice(cfg.Device),
		HTTP:    &http.Client{Timeout: 120 * time.Second},
	}, nil
}

func (c *Client) newRequest(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return nil, err
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	return req, nil
}

func (c *Client) Status(ctx context.Context) (syncapi.Status, error) {
	var st syncapi.Status
	req, err := c.newRequest(ctx, http.MethodGet, syncapi.PathStatus, nil)
	if err != nil {
		return st, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return st, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return st, decodeHTTPError(resp)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&st); err != nil {
		return st, fmt.Errorf("decode server status: %w", err)
	}
	return st, nil
}

// Changes fetches server-side mutations recorded since revision since.
func (c *Client) Changes(ctx context.Context, since int64) (syncapi.ChangesResponse, error) {
	var out syncapi.ChangesResponse
	req, err := c.newRequest(ctx, http.MethodGet, fmt.Sprintf("%s?since=%d", syncapi.PathChanges, since), nil)
	if err != nil {
		return out, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return out, decodeHTTPError(resp)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&out); err != nil {
		return out, fmt.Errorf("decode server changes: %w", err)
	}
	return out, nil
}

// PushUpload uploads a database snapshot. baseRevision must match the server's
// current revision unless force is true.
func (c *Client) PushUpload(ctx context.Context, snapshot []byte, baseRevision int64, force bool) (syncapi.Status, error) {
	var st syncapi.Status
	req, err := c.newRequest(ctx, http.MethodPost, syncapi.PathSync, bytes.NewReader(snapshot))
	if err != nil {
		return st, err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set(syncapi.HeaderBaseRevision, strconv.FormatInt(baseRevision, 10))
	if force {
		req.Header.Set(syncapi.HeaderForce, "1")
	}
	if c.Device != "" {
		req.Header.Set(syncapi.HeaderDevice, c.Device)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return st, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusConflict {
		var conflict syncapi.ConflictResponse
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&conflict)
		return st, &ConflictError{Status: conflict.Status}
	}
	if resp.StatusCode != http.StatusOK {
		return st, decodeHTTPError(resp)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&st); err != nil {
		return st, fmt.Errorf("decode sync response: %w", err)
	}
	return st, nil
}

// DownloadSnapshot fetches the current server snapshot and its status.
func (c *Client) DownloadSnapshot(ctx context.Context) ([]byte, syncapi.Status, error) {
	var st syncapi.Status
	req, err := c.newRequest(ctx, http.MethodGet, syncapi.PathSnapshot, nil)
	if err != nil {
		return nil, st, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, st, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, st, decodeHTTPError(resp)
	}
	rev, _ := strconv.ParseInt(resp.Header.Get(syncapi.HeaderRevision), 10, 64)
	st.Revision = rev
	st.Hash = resp.Header.Get(syncapi.HeaderHash)
	st.UpdatedAt = resp.Header.Get(syncapi.HeaderUpdatedAt)
	data, err := io.ReadAll(io.LimitReader(resp.Body, 256<<20))
	if err != nil {
		return nil, st, err
	}
	return data, st, nil
}

// IsOffline reports whether err is a network/transport failure (server
// unreachable, DNS failure, timeout) rather than an HTTP or conflict error.
// The TUI uses it to queue changes and retry when connectivity returns.
func IsOffline(err error) bool {
	if err == nil {
		return false
	}
	var conflict *ConflictError
	if errors.As(err, &conflict) {
		return false
	}
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		return false
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}

// IsRetryable reports whether a sync failure may resolve on its own when the
// server is upgraded, restarted or temporarily overloaded.
func IsRetryable(err error) bool {
	if IsOffline(err) {
		return true
	}
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		switch {
		case httpErr.Code == http.StatusNotFound, httpErr.Code == http.StatusRequestTimeout,
			httpErr.Code == http.StatusTooManyRequests, httpErr.Code >= 500:
			return true
		}
	}
	return false
}

func decodeHTTPError(resp *http.Response) error {
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var body syncapi.ErrorResponse
	msg := strings.TrimSpace(string(data))
	if json.Unmarshal(data, &body) == nil && body.Error != "" {
		msg = body.Error
	}
	if resp.StatusCode == http.StatusUnauthorized {
		msg = "server rejected the token (HTTP 401)"
	}
	return &HTTPError{Code: resp.StatusCode, Message: msg}
}
