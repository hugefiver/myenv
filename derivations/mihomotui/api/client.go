package api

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

	"mihomotui/internal/termtext"
)

const (
	TestURL             = "https://www.gstatic.com/generate_204"
	MaxBodyBytes  int64 = 32 << 20
	MaxErrorBytes int64 = 64 << 10
)

type Client struct {
	baseURL             *url.URL
	unixSocket          string
	Secret              string
	HTTP                *http.Client
	directProfileClient func() (*http.Client, error)
}

func New(base, secret string) (*Client, error) {
	if strings.HasPrefix(base, "unix://") {
		return NewUnix(strings.TrimPrefix(base, "unix://"), secret)
	}
	baseURL, err := parseBaseURL(base)
	if err != nil {
		return nil, err
	}
	return &Client{
		baseURL:             baseURL,
		Secret:              secret,
		HTTP:                &http.Client{Timeout: 10 * time.Second},
		directProfileClient: newDirectProfileClient,
	}, nil
}

func NewUnix(socketPath, secret string) (*Client, error) {
	socketPath = strings.TrimSpace(socketPath)
	if socketPath == "" {
		return nil, errors.New("unix socket path is empty")
	}
	baseURL, _ := url.Parse("http://mihomo.local")
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", socketPath)
		},
	}
	return &Client{
		baseURL:             baseURL,
		unixSocket:          socketPath,
		Secret:              secret,
		HTTP:                &http.Client{Timeout: 10 * time.Second, Transport: transport},
		directProfileClient: newDirectProfileClient,
	}, nil
}

func parseBaseURL(rawURL string) (*url.URL, error) {
	if rawURL == "" {
		return nil, errors.New("controller URL is empty")
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parse controller URL: %w", err)
	}
	if !u.IsAbs() || u.Hostname() == "" {
		return nil, errors.New("controller URL must be absolute with a host")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("controller URL scheme must be http or https")
	}
	if u.User != nil {
		return nil, errors.New("controller URL must not contain userinfo")
	}
	if u.RawQuery != "" || u.ForceQuery {
		return nil, errors.New("controller URL must not contain a query")
	}
	if u.Fragment != "" {
		return nil, errors.New("controller URL must not contain a fragment")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = strings.TrimRight(u.RawPath, "/")
	return u, nil
}

func validateDownloadURL(u *url.URL) error {
	if u == nil || !u.IsAbs() || u.Hostname() == "" {
		return errors.New("download URL must be absolute with a host")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("download URL scheme must be http or https")
	}
	if u.User != nil {
		return errors.New("download URL must not contain userinfo")
	}
	return nil
}

func (c *Client) Warning() string {
	if c.unixSocket != "" || c.baseURL.Scheme == "https" {
		return ""
	}
	host := c.baseURL.Hostname()
	if strings.EqualFold(host, "localhost") {
		return ""
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return ""
	}
	return "plaintext HTTP sends the Mihomo secret"
}

func (c *Client) endpointURL(endpoint string) (*url.URL, error) {
	endpointURL, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("parse endpoint: %w", err)
	}
	if endpointURL.IsAbs() || endpointURL.Host != "" {
		return nil, errors.New("endpoint must be relative")
	}

	u := *c.baseURL
	basePath := strings.TrimRight(u.EscapedPath(), "/")
	endpointPath := strings.TrimLeft(endpointURL.EscapedPath(), "/")
	rawPath := basePath + "/" + endpointPath
	if rawPath == "" {
		rawPath = "/"
	}
	path, err := url.PathUnescape(rawPath)
	if err != nil {
		return nil, fmt.Errorf("decode endpoint path: %w", err)
	}
	u.Path = path
	u.RawPath = rawPath
	u.RawQuery = endpointURL.RawQuery
	u.ForceQuery = endpointURL.ForceQuery
	u.Fragment = ""
	u.RawFragment = ""
	return &u, nil
}

func (c *Client) newReq(ctx context.Context, method, endpoint string, body any) (*http.Request, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(data)
	}
	u, err := c.endpointURL(endpoint)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), reader)
	if err != nil {
		return nil, err
	}
	if c.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.Secret)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

func requestLabel(method, endpoint string) string {
	return method + " " + endpoint
}

type bodyLimitError struct {
	limit int64
}

func (e *bodyLimitError) Error() string {
	return fmt.Sprintf("response body exceeds %d bytes", e.limit)
}

func readBounded(body io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, &bodyLimitError{limit: limit}
	}
	return data, nil
}

type HTTPStatusError struct {
	Label      string
	StatusCode int
	Detail     string
}

func (e *HTTPStatusError) Error() string {
	if e.Detail == "" {
		return fmt.Sprintf("%s: http %d", e.Label, e.StatusCode)
	}
	return fmt.Sprintf("%s: http %d: %s", e.Label, e.StatusCode, e.Detail)
}

func IsStatusCode(err error, code int) bool {
	var statusErr *HTTPStatusError
	return errors.As(err, &statusErr) && statusErr.StatusCode == code
}

func (c *Client) statusError(label string, resp *http.Response) error {
	data, err := readBounded(resp.Body, MaxErrorBytes)
	detail := ""
	if err != nil {
		detail = termtext.SingleLine(err.Error())
	} else {
		detail = strings.TrimSpace(termtext.SingleLine(string(data)))
	}
	return &HTTPStatusError{Label: label, StatusCode: resp.StatusCode, Detail: detail}
}

func (c *Client) do(ctx context.Context, method, endpoint string, body any, out any) error {
	label := requestLabel(method, endpoint)
	req, err := c.newReq(ctx, method, endpoint, body)
	if err != nil {
		return fmt.Errorf("%s: request: %w", label, err)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%s: request: %w", label, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return c.statusError(label, resp)
	}
	data, err := readBounded(resp.Body, MaxBodyBytes)
	if err != nil {
		return fmt.Errorf("%s: read response: %w", label, err)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%s: decode: %w", label, err)
	}
	return nil
}

func (c *Client) Proxies(ctx context.Context) (map[string]Proxy, error) {
	var response ProxiesResp
	if err := c.do(ctx, http.MethodGet, "/proxies", nil, &response); err != nil {
		return nil, err
	}
	return response.Proxies, nil
}

func (c *Client) Groups(ctx context.Context) ([]Proxy, error) {
	var response GroupsResp
	if err := c.do(ctx, http.MethodGet, "/group", nil, &response); err != nil {
		return nil, err
	}
	return response.Proxies, nil
}

func delayQuery(testURL, expectedStatus string, timeoutMs int) string {
	if testURL == "" {
		testURL = TestURL
	}
	query := fmt.Sprintf("?url=%s&timeout=%d", url.QueryEscape(testURL), timeoutMs)
	if expectedStatus != "" {
		query += "&expected=" + url.QueryEscape(expectedStatus)
	}
	return query
}

func (c *Client) ProxyProviders(ctx context.Context) (map[string]ProxyProvider, error) {
	var response ProxyProvidersResp
	if err := c.do(ctx, http.MethodGet, "/providers/proxies", nil, &response); err != nil {
		return nil, err
	}
	return response.Providers, nil
}

func (c *Client) UpdateProxyProvider(ctx context.Context, name string) error {
	return c.do(ctx, http.MethodPut, "/providers/proxies/"+url.PathEscape(name), nil, nil)
}

func (c *Client) HealthCheckProxyProvider(ctx context.Context, name string) error {
	return c.do(ctx, http.MethodGet, "/providers/proxies/"+url.PathEscape(name)+"/healthcheck", nil, nil)
}

func (c *Client) SelectProxy(ctx context.Context, group, node string) error {
	return c.do(ctx, http.MethodPut, "/proxies/"+url.PathEscape(group), map[string]string{"name": node}, nil)
}

func (c *Client) UnfixProxy(ctx context.Context, group string) error {
	return c.do(ctx, http.MethodDelete, "/proxies/"+url.PathEscape(group), nil, nil)
}

func (c *Client) ProxyDelay(ctx context.Context, name string, timeoutMs int) (int, error) {
	return c.ProxyDelayWithOptions(ctx, name, "", "", timeoutMs)
}

func (c *Client) ProxyDelayWithOptions(ctx context.Context, name, testURL, expectedStatus string, timeoutMs int) (int, error) {
	endpoint := "/proxies/" + url.PathEscape(name) + "/delay" + delayQuery(testURL, expectedStatus, timeoutMs)
	var response DelayResp
	if err := c.do(ctx, http.MethodGet, endpoint, nil, &response); err != nil {
		return 0, err
	}
	if response.Message != "" {
		return 0, fmt.Errorf("GET %s: %s", endpoint, termtext.SingleLine(response.Message))
	}
	return response.Delay, nil
}

func (c *Client) ProviderProxyDelay(ctx context.Context, provider, name, testURL, expectedStatus string, timeoutMs int) (int, error) {
	endpoint := "/providers/proxies/" + url.PathEscape(provider) + "/" + url.PathEscape(name) + "/healthcheck" + delayQuery(testURL, expectedStatus, timeoutMs)
	var response DelayResp
	if err := c.do(ctx, http.MethodGet, endpoint, nil, &response); err != nil {
		return 0, err
	}
	if response.Message != "" {
		return 0, fmt.Errorf("GET %s: %s", endpoint, termtext.SingleLine(response.Message))
	}
	return response.Delay, nil
}

func (c *Client) GroupDelay(ctx context.Context, name string, timeoutMs int) (GroupDelayResp, error) {
	return c.GroupDelayWithOptions(ctx, name, "", "", timeoutMs)
}

func (c *Client) GroupDelayWithOptions(ctx context.Context, name, testURL, expectedStatus string, timeoutMs int) (GroupDelayResp, error) {
	var response GroupDelayResp
	if err := c.do(ctx, http.MethodGet, "/group/"+url.PathEscape(name)+"/delay"+delayQuery(testURL, expectedStatus, timeoutMs), nil, &response); err != nil {
		return nil, err
	}
	return response, nil
}

func (c *Client) CloseConnection(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/connections/"+url.PathEscape(id), nil, nil)
}

func (c *Client) CloseAllConnections(ctx context.Context) error {
	return c.do(ctx, http.MethodDelete, "/connections", nil, nil)
}

func (c *Client) Version(ctx context.Context) (*VersionInfo, error) {
	var info VersionInfo
	if err := c.do(ctx, http.MethodGet, "/version", nil, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

func (c *Client) Configs(ctx context.Context) (*Config, error) {
	var config Config
	if err := c.do(ctx, http.MethodGet, "/configs", nil, &config); err != nil {
		return nil, err
	}
	return &config, nil
}

func (c *Client) PatchConfig(ctx context.Context, body any) error {
	return c.do(ctx, http.MethodPatch, "/configs", body, nil)
}

func (c *Client) SetMode(ctx context.Context, mode string) error {
	return c.PatchConfig(ctx, map[string]string{"mode": mode})
}

func (c *Client) SetTun(ctx context.Context, enable bool) error {
	return c.PatchConfig(ctx, map[string]any{"tun": map[string]any{"enable": enable}})
}

func (c *Client) SetTunStack(ctx context.Context, stack string) error {
	return c.PatchConfig(ctx, map[string]any{"tun": map[string]any{"stack": stack}})
}

func (c *Client) SetUnifiedDelay(ctx context.Context, enable bool) error {
	return c.PatchConfig(ctx, map[string]bool{"unified-delay": enable})
}

func (c *Client) Rules(ctx context.Context) ([]Rule, error) {
	var response RulesResp
	if err := c.do(ctx, http.MethodGet, "/rules", nil, &response); err != nil {
		return nil, err
	}
	return response.Rules, nil
}

func (c *Client) RuleProviders(ctx context.Context) (map[string]RuleProvider, error) {
	var response RuleProvidersResp
	if err := c.do(ctx, http.MethodGet, "/providers/rules", nil, &response); err != nil {
		return nil, err
	}
	return response.Providers, nil
}

func (c *Client) UpdateRuleProvider(ctx context.Context, name string) error {
	return c.do(ctx, http.MethodPut, "/providers/rules/"+url.PathEscape(name), nil, nil)
}

func (c *Client) DNSQuery(ctx context.Context, name, qtype string) (*DNSQueryResp, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("dns query domain is empty")
	}
	if qtype == "" {
		qtype = "A"
	}
	endpoint := fmt.Sprintf("/dns/query?name=%s&type=%s", url.QueryEscape(name), url.QueryEscape(strings.ToUpper(qtype)))
	var response DNSQueryResp
	if err := c.do(ctx, http.MethodGet, endpoint, nil, &response); err != nil {
		return nil, err
	}
	return &response, nil
}

func (c *Client) SetIPv6(ctx context.Context, enable bool) error {
	return c.PatchConfig(ctx, map[string]bool{"ipv6": enable})
}

func (c *Client) SetAllowLan(ctx context.Context, enable bool) error {
	return c.PatchConfig(ctx, map[string]bool{"allow-lan": enable})
}

func (c *Client) SetSniffing(ctx context.Context, enable bool) error {
	return c.PatchConfig(ctx, map[string]bool{"sniffing": enable})
}

func (c *Client) SetTCPConcurrent(ctx context.Context, enable bool) error {
	return c.PatchConfig(ctx, map[string]bool{"tcp-concurrent": enable})
}

func (c *Client) SetLogLevel(ctx context.Context, level string) error {
	return c.PatchConfig(ctx, map[string]string{"log-level": level})
}

func (c *Client) FlushFakeIP(ctx context.Context) error {
	return c.do(ctx, http.MethodPost, "/cache/fakeip/flush", nil, nil)
}

func (c *Client) FlushDNS(ctx context.Context) error {
	return c.do(ctx, http.MethodPost, "/cache/dns/flush", nil, nil)
}

func (c *Client) UpdateGeo(ctx context.Context) error {
	return c.do(ctx, http.MethodPost, "/configs/geo", nil, nil)
}

func (c *Client) PutConfig(ctx context.Context, payload []byte) error {
	return c.do(ctx, http.MethodPut, "/configs?force=true", map[string]string{"payload": string(payload)}, nil)
}

type profileDownloadError struct {
	label             string
	category          string
	cause             error
	retry             bool
	directUnavailable bool
}

func (e *profileDownloadError) Error() string {
	return e.label + ": " + e.category
}

func (e *profileDownloadError) Unwrap() error {
	return e.cause
}

type profileDownloadFallbackError struct {
	label  string
	normal *profileDownloadError
	direct *profileDownloadError
}

func (e *profileDownloadFallbackError) Error() string {
	return fmt.Sprintf("%s: normal route %s; direct route %s", e.label, e.normal.category, e.direct.category)
}

func (e *profileDownloadFallbackError) Unwrap() []error {
	return []error{e.normal, e.direct}
}

type profileRedirectError struct {
	category string
}

func (e *profileRedirectError) Error() string {
	return e.category
}

func (c *Client) DownloadProfile(ctx context.Context, rawURL string) ([]byte, string, error) {
	data, finalURL, _, err := c.DownloadProfileWithHeader(ctx, rawURL)
	return data, finalURL, err
}

func (c *Client) DownloadProfileWithInfo(ctx context.Context, rawURL string) ([]byte, string, *SubscriptionInfo, error) {
	data, finalURL, header, err := c.DownloadProfileWithHeader(ctx, rawURL)
	if err != nil {
		return nil, "", nil, err
	}
	return data, finalURL, ParseSubscriptionUserinfo(header), nil
}

func (c *Client) DownloadProfileWithHeader(ctx context.Context, rawURL string) ([]byte, string, string, error) {
	downloadURL, err := url.Parse(rawURL)
	label := downloadLabel(downloadURL)
	if err != nil {
		return nil, "", "", &profileDownloadError{label: label, category: "invalid download URL"}
	}
	if err := validateDownloadURL(downloadURL); err != nil {
		return nil, "", "", &profileDownloadError{label: label, category: "invalid download URL"}
	}

	var originalCheckRedirect func(*http.Request, []*http.Request) error
	baseHTTP := c.HTTP
	if c.unixSocket != "" {
		// Remote profile URLs must not be dialed over the local controller unix socket.
		baseHTTP = nil
	}
	if baseHTTP != nil {
		originalCheckRedirect = baseHTTP.CheckRedirect
	}
	normalHTTP := newProfileDownloadHTTP(baseHTTP, originalCheckRedirect)
	data, finalURL, header, normalErr := downloadProfileAttempt(ctx, normalHTTP, downloadURL, label)
	if normalErr == nil {
		return data, finalURL, header, nil
	}
	if !normalErr.retry || ctx.Err() != nil || c.directProfileClient == nil {
		return nil, "", "", normalErr
	}

	directClient, err := c.directProfileClient()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, "", "", newProfileTransportError(ctx, label, ctxErr)
	}
	if err != nil || directClient == nil {
		return nil, "", "", normalErr
	}
	directHTTP := newProfileDownloadHTTP(directClient, originalCheckRedirect)
	data, finalURL, header, directErr := downloadProfileAttempt(ctx, directHTTP, downloadURL, label)
	if directErr == nil {
		return data, finalURL, header, nil
	}
	if directErr.directUnavailable {
		return nil, "", "", normalErr
	}
	return nil, "", "", &profileDownloadFallbackError{label: label, normal: normalErr, direct: directErr}
}

func downloadProfileAttempt(ctx context.Context, client *http.Client, downloadURL *url.URL, label string) ([]byte, string, string, *profileDownloadError) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL.String(), nil)
	if err != nil {
		return nil, "", "", &profileDownloadError{label: label, category: "request creation failed", cause: safeProfileDownloadCause(ctx, err)}
	}
	req.Header.Del("Authorization")

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", "", newProfileTransportError(ctx, label, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, "", "", &profileDownloadError{label: label, category: fmt.Sprintf("http %d", resp.StatusCode)}
	}
	data, err := readBounded(resp.Body, MaxBodyBytes)
	if err != nil {
		category := "response read failed"
		var limitErr *bodyLimitError
		if errors.As(err, &limitErr) {
			category = limitErr.Error()
		}
		return nil, "", "", &profileDownloadError{label: label, category: category, cause: safeProfileDownloadCause(ctx, err)}
	}
	finalURL := downloadURL.String()
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return data, finalURL, resp.Header.Get("Subscription-Userinfo"), nil
}

func ParseSubscriptionUserinfo(raw string) *SubscriptionInfo {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var info SubscriptionInfo
	found := false
	for _, part := range strings.Split(raw, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(kv[0]))
		val, err := strconv.ParseInt(strings.TrimSpace(kv[1]), 10, 64)
		if err != nil || val < 0 {
			continue
		}
		switch key {
		case "upload":
			info.Upload = val
			found = true
		case "download":
			info.Download = val
			found = true
		case "total":
			info.Total = val
			found = true
		case "expire":
			info.Expire = val
			found = true
		}
	}
	if !found {
		return nil
	}
	return &info
}

func newProfileTransportError(ctx context.Context, label string, err error) *profileDownloadError {
	category := "transport error"
	var redirectErr *profileRedirectError
	if errors.As(err, &redirectErr) {
		category = redirectErr.category
	}
	return &profileDownloadError{
		label:             label,
		category:          category,
		cause:             safeProfileDownloadCause(ctx, err),
		retry:             isRetryableProfileTransportError(ctx, err),
		directUnavailable: isDirectProfileUnavailable(err),
	}
}

func safeProfileDownloadCause(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return io.ErrUnexpectedEOF
	}
	if errors.Is(err, io.EOF) {
		return io.EOF
	}
	var limitErr *bodyLimitError
	if errors.As(err, &limitErr) {
		return limitErr
	}
	return nil
}

func isRetryableProfileTransportError(ctx context.Context, err error) bool {
	if ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var redirectErr *profileRedirectError
	if errors.As(err, &redirectErr) {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var opErr *net.OpError
	return errors.As(err, &opErr)
}

func newProfileDownloadHTTP(base *http.Client, originalCheckRedirect func(*http.Request, []*http.Request) error) *http.Client {
	var downloadHTTP http.Client
	if base != nil {
		downloadHTTP = *base
	}
	// Profile operations provide their own deadline, which may intentionally be
	// longer than the controller client's general request timeout.
	downloadHTTP.Timeout = 0
	downloadHTTP.CheckRedirect = safeProfileRedirectPolicy(originalCheckRedirect)
	return &downloadHTTP
}

func safeProfileRedirectPolicy(original func(*http.Request, []*http.Request) error) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if err := validateDownloadURL(req.URL); err != nil {
			return &profileRedirectError{category: "unsafe redirect"}
		}
		req.Header.Del("Authorization")
		if original != nil {
			if err := original(req, via); err != nil {
				if errors.Is(err, http.ErrUseLastResponse) {
					return http.ErrUseLastResponse
				}
				return &profileRedirectError{category: "redirect policy rejected"}
			}
		} else if len(via) >= 10 {
			return &profileRedirectError{category: "redirect limit reached"}
		}
		if err := validateDownloadURL(req.URL); err != nil {
			return &profileRedirectError{category: "unsafe redirect"}
		}
		req.Header.Del("Authorization")
		return nil
	}
}

func downloadLabel(u *url.URL) string {
	if u == nil || u.Host == "" {
		return "GET <invalid>"
	}
	return "GET " + termtext.SingleLine(u.Host)
}
