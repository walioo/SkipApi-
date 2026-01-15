package skipclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// maxResponseSize 限制响应体大小，防止异常响应导致 OOM
// Skip assets 响应约 10-20MB，设置 50MB 上限
const maxResponseSize = 50 << 20 // 50MB

type Config struct {
	BaseURL    string
	APIKey     string
	AuthHeader string // 鉴权头名称，默认 Authorization
	AuthFormat string // raw | bearer
	Timeout    time.Duration
}

type Client struct {
	baseURL    string
	apiKey     string
	authHeader string
	authFormat string
	hc         *http.Client
}

func New(cfg Config) *Client {
	base := strings.TrimRight(cfg.BaseURL, "/")
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	authHeader := cfg.AuthHeader
	if authHeader == "" {
		authHeader = "Authorization"
	}
	authFormat := cfg.AuthFormat
	if authFormat == "" {
		authFormat = "raw"
	}

	// 配置连接池以适应高并发场景
	transport := &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90 * time.Second,
		DisableCompression:  false,
	}

	return &Client{
		baseURL:    base,
		apiKey:     cfg.APIKey,
		authHeader: authHeader,
		authFormat: authFormat,
		hc: &http.Client{
			Timeout:   timeout,
			Transport: transport,
		},
	}
}

func (c *Client) GetAssets(ctx context.Context) (AssetsResponse, error) {
	var out AssetsResponse
	if err := c.doJSON(ctx, http.MethodGet, "/v2/fungible/assets", nil, &out); err != nil {
		return AssetsResponse{}, err
	}
	return out, nil
}

func (c *Client) GetVenues(ctx context.Context) (VenuesResponse, error) {
	var out VenuesResponse
	if err := c.doJSON(ctx, http.MethodGet, "/v2/fungible/venues", nil, &out); err != nil {
		return VenuesResponse{}, err
	}
	return out, nil
}

func (c *Client) Route(ctx context.Context, req RouteRequest) (RouteResponse, error) {
	var out RouteResponse
	if err := c.doJSON(ctx, http.MethodPost, "/v2/fungible/route", req, &out); err != nil {
		return RouteResponse{}, err
	}
	return out, nil
}

func (c *Client) Msgs(ctx context.Context, req MsgsRequest) (MsgsResponse, error) {
	var out MsgsResponse
	if err := c.doJSON(ctx, http.MethodPost, "/v2/fungible/msgs", req, &out); err != nil {
		return MsgsResponse{}, err
	}
	return out, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, body any, out any) error {
	var bodyBytes []byte
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request body: %w", err)
		}
		bodyBytes = b
	}

	// Skip 的这些接口都是“查询/组装交易”，无链上副作用，可以安全做少量重试来提升稳定性。
	const maxAttempts = 2
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		var r io.Reader
		if body != nil {
			r = bytes.NewReader(bodyBytes)
		}

		req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, r)
		if err != nil {
			return fmt.Errorf("new request: %w", err)
		}
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		// Skip 官方要求 Authorization: <key>（raw），通过配置支持其他格式
		if c.apiKey != "" {
			authValue := c.apiKey
			if c.authFormat == "bearer" {
				authValue = "Bearer " + c.apiKey
			}
			req.Header.Set(c.authHeader, authValue)
		}

		resp, err := c.hc.Do(req)
		if err != nil {
			if attempt < maxAttempts && isRetryableErr(ctx, err) {
				sleepBackoff(ctx, attempt)
				continue
			}
			return fmt.Errorf("do request: %w", err)
		}

		// 限制响应体大小，防止异常响应导致 OOM
		limitedBody := io.LimitReader(resp.Body, maxResponseSize)
		data, readErr := io.ReadAll(limitedBody)
		_ = resp.Body.Close()
		if readErr != nil {
			if attempt < maxAttempts && isRetryableErr(ctx, readErr) {
				sleepBackoff(ctx, attempt)
				continue
			}
			return fmt.Errorf("read response: %w", readErr)
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			apiErr := APIError{StatusCode: resp.StatusCode, Body: string(data)}
			if attempt < maxAttempts && isRetryableStatus(resp.StatusCode) {
				sleepBackoff(ctx, attempt)
				continue
			}
			return apiErr
		}

		if out == nil {
			return nil
		}
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("unmarshal response: %w", err)
		}
		return nil
	}

	// 理论上不会到这里
	return fmt.Errorf("skip request failed after %d attempts", maxAttempts)
}

func isRetryableStatus(code int) bool {
	// 429/5xx 通常是临时性问题
	return code == 429 || code >= 500
}

func isRetryableErr(ctx context.Context, err error) bool {
	// 请求被取消或超时就不重试
	if ctx.Err() != nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var ne net.Error
	if errors.As(err, &ne) {
		// Temporary() 已弃用，仅保留 Timeout() 判断
		return ne.Timeout()
	}
	// 兜底：包含 timeout 字样的错误（网络层临时故障）
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "timeout") || strings.Contains(msg, "connection reset")
}

func sleepBackoff(ctx context.Context, attempt int) {
	// attempt=1 => 250ms，attempt=2 => 500ms
	d := time.Duration(attempt) * 250 * time.Millisecond
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
