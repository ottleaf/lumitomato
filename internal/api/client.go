package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client talks to the tomato-clock cloud backend.
type Client struct {
	http *http.Client
}

func NewClient() *Client {
	return &Client{
		http: &http.Client{Timeout: 10 * time.Second},
	}
}

func normalizeURL(baseURL, path string) string {
	return strings.TrimRight(strings.TrimSpace(baseURL), "/") + path
}

// TestServer calls GET /api to verify connectivity.
func (c *Client) TestServer(baseURL string) error {
	return c.TestServerCtx(context.Background(), baseURL)
}

// TestServerCtx calls GET /api with context cancellation support.
func (c *Client) TestServerCtx(ctx context.Context, baseURL string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, normalizeURL(baseURL, "/api"), nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("server returned %d", resp.StatusCode)
	}
	return nil
}

// LoginResponse is returned by POST /api-admin/auth/login.
type LoginResponse struct {
	Token    string `json:"token"`
	UserID   int    `json:"userId"`
	Username string `json:"username"`
}

// Login authenticates with the cloud server.
func (c *Client) Login(baseURL, account, password string) (LoginResponse, error) {
	return c.LoginCtx(context.Background(), baseURL, account, password)
}

// LoginCtx authenticates with the cloud server with context cancellation support.
func (c *Client) LoginCtx(ctx context.Context, baseURL, account, password string) (LoginResponse, error) {
	payload := map[string]string{
		"account":  account,
		"password": password,
		"audience": "lwd-web-and-app",
	}
	var out LoginResponse
	if err := c.doJSON(ctx, http.MethodPost, normalizeURL(baseURL, "/api-admin/auth/login"), "", payload, &out); err != nil {
		return LoginResponse{}, err
	}
	return out, nil
}

// WorkLogRequest matches POST /api/work-log/tomato.
type WorkLogRequest struct {
	Content    string `json:"content"`
	TimeSpan   int    `json:"timeSpan"`
	CreateDate string `json:"createDate"`
}

// WorkLogResponse returns the created server ID.
type WorkLogResponse struct {
	ID int `json:"id"`
}

// UploadWorkLog posts a work log to the server.
func (c *Client) UploadWorkLog(baseURL, token string, req WorkLogRequest) (int, error) {
	return c.UploadWorkLogCtx(context.Background(), baseURL, token, req)
}

// UploadWorkLogCtx posts a work log with context cancellation support.
func (c *Client) UploadWorkLogCtx(ctx context.Context, baseURL, token string, req WorkLogRequest) (int, error) {
	var out WorkLogResponse
	if err := c.doJSON(ctx, http.MethodPost, normalizeURL(baseURL, "/api/work-log/tomato"), token, req, &out); err != nil {
		return 0, err
	}
	return out.ID, nil
}

// GetLatestContents fetches recent work log content suggestions.
func (c *Client) GetLatestContents(baseURL, token string) ([]string, error) {
	return c.GetLatestContentsCtx(context.Background(), baseURL, token)
}

// GetLatestContentsCtx fetches recent work log content suggestions with context support.
func (c *Client) GetLatestContentsCtx(ctx context.Context, baseURL, token string) ([]string, error) {
	var out []string
	if err := c.doJSON(ctx, http.MethodGet, normalizeURL(baseURL, "/api/work-log/tomato-latest-contents"), token, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) doJSON(ctx context.Context, method, url, token string, body any, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, r)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errBody struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(data, &errBody) == nil && errBody.Message != "" {
			return fmt.Errorf("%s", errBody.Message)
		}
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return err
		}
	}
	return nil
}
