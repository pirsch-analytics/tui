package api

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// DefaultBaseURL is the URL of the Pirsch API.
	DefaultBaseURL = "https://api.pirsch.io"

	// SessionCookieName is the name of the session cookie set when logging in as a user.
	SessionCookieName = "pirsch_session"

	apiPath        = "/api/v2"
	defaultTimeout = time.Second * 70
	maxErrorBody   = 1 << 16
)

// ErrUnauthorized is returned if the session or client secret is invalid.
var ErrUnauthorized = errors.New("unauthorized")

// Error is an error returned by the API.
type Error struct {
	Status  int
	Code    string
	Message string
	Field   string
}

// Error implements the error interface.
func (e *Error) Error() string {
	if e.Message != "" {
		return e.Message
	}

	if e.Code != "" {
		return fmt.Sprintf("%s (%d)", e.Code, e.Status)
	}

	return fmt.Sprintf("request failed with status %d", e.Status)
}

// Is returns true if the error is ErrUnauthorized and the status code is 401.
func (e *Error) Is(target error) bool {
	return target == ErrUnauthorized && e.Status == http.StatusUnauthorized
}

// IsCode returns true if the error is an API error with given code.
func IsCode(err error, code string) bool {
	var apiErr *Error
	return errors.As(err, &apiErr) && apiErr.Code == code
}

// ClientConfig is the configuration for a Client.
type ClientConfig struct {
	BaseURL string

	// Insecure disables the TLS certificate verification (for local development only).
	Insecure bool

	// UserAgent is sent with every request.
	UserAgent string
}

// Client is a client for API version 2.
// It authenticates using either a client secret (bearer token) or a user session (cookie).
type Client struct {
	baseURL   string
	origin    string
	userAgent string
	http      *http.Client
	secret    string
	session   string
}

// NewClient creates a new client for the configuration.
func NewClient(config ClientConfig) (*Client, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(config.BaseURL), "/")

	if baseURL == "" {
		baseURL = DefaultBaseURL
	}

	baseURL = strings.TrimSuffix(baseURL, apiPath)
	u, err := url.Parse(baseURL)

	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("invalid URL: %s", config.BaseURL)
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()

	if config.Insecure {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}

	userAgent := config.UserAgent

	if userAgent == "" {
		userAgent = "pirsch-tui"
	}

	return &Client{
		baseURL:   baseURL,
		origin:    u.Scheme + "://" + u.Host,
		userAgent: userAgent,
		http: &http.Client{
			Transport: transport,
			Timeout:   defaultTimeout,
		},
	}, nil
}

// BaseURL returns the base URL of the API (without the version path).
func (c *Client) BaseURL() string {
	return c.baseURL
}

// SetSecret sets the client secret used to authenticate requests.
func (c *Client) SetSecret(secret string) {
	c.secret = strings.TrimSpace(secret)
	c.session = ""
}

// SetSession sets the session token used to authenticate requests as a user.
func (c *Client) SetSession(session string) {
	c.session = session
	c.secret = ""
}

// ClearCredentials removes the client secret and session token.
func (c *Client) ClearCredentials() {
	c.secret = ""
	c.session = ""
}

// Clone returns a copy of the client with the same credentials.
func (c *Client) Clone() *Client {
	clone := *c
	return &clone
}

// Secret returns the client secret.
func (c *Client) Secret() string {
	return c.secret
}

// SessionToken returns the session token.
func (c *Client) SessionToken() string {
	return c.session
}

// IsUser returns true if the client is authenticated as a user (session).
func (c *Client) IsUser() bool {
	return c.session != ""
}

// Login logs in using the email and password and stores the session token.
// Existing credentials are not sent, as the login must not be authenticated using a client secret.
func (c *Client) Login(ctx context.Context, email, password string, stayLoggedIn bool) (*Session, error) {
	body := map[string]any{
		"email":          strings.TrimSpace(email),
		"password":       password,
		"stay_logged_in": stayLoggedIn,
	}
	req, err := c.newRequestWithCredentials(ctx, http.MethodPost, "/auth/login", body, false)

	if err != nil {
		return nil, err
	}

	resp, err := c.http.Do(req)

	if err != nil {
		return nil, err
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, parseError(resp)
	}

	var session Session

	if err := json.NewDecoder(resp.Body).Decode(&session); err != nil {
		return nil, err
	}

	for _, cookie := range resp.Cookies() {
		if cookie.Name == SessionCookieName && cookie.Value != "" {
			c.SetSession(cookie.Value)
			return &session, nil
		}
	}

	return nil, errors.New("the server did not return a session")
}

// Logout ends the session of the user. Client secrets are only removed from the client.
func (c *Client) Logout(ctx context.Context) error {
	var err error

	if c.session != "" {
		err = c.do(ctx, http.MethodDelete, "/auth/session", nil, nil)
	}

	c.session = ""
	c.secret = ""
	return err
}

// Dashboards returns all dashboards the client has access to.
func (c *Client) Dashboards(ctx context.Context) ([]Dashboard, error) {
	var dashboards []Dashboard

	if err := c.do(ctx, http.MethodGet, "/dashboards", nil, &dashboards); err != nil {
		return nil, err
	}

	return dashboards, nil
}

// Dashboard returns a single dashboard.
func (c *Client) Dashboard(ctx context.Context, id string) (*Dashboard, error) {
	var dashboard Dashboard

	if err := c.do(ctx, http.MethodGet, "/dashboards/"+url.PathEscape(id), nil, &dashboard); err != nil {
		return nil, err
	}

	return &dashboard, nil
}

// Goals returns the conversion goals of a dashboard.
func (c *Client) Goals(ctx context.Context, dashboardID string) ([]Goal, error) {
	var goals []Goal

	if err := c.do(ctx, http.MethodGet, "/dashboards/"+url.PathEscape(dashboardID)+"/goals", nil, &goals); err != nil {
		return nil, err
	}

	return goals, nil
}

// Funnels returns the funnels stored on a dashboard (empty without Pirsch Plus).
func (c *Client) Funnels(ctx context.Context, dashboardID string) ([]FunnelDefinition, error) {
	var funnels []FunnelDefinition

	if err := c.do(ctx, http.MethodGet, "/dashboards/"+url.PathEscape(dashboardID)+"/funnels", nil, &funnels); err != nil {
		return nil, err
	}

	return funnels, nil
}

// Report runs a report for a dashboard.
func (c *Client) Report(ctx context.Context, dashboardID string, req *ReportRequest) (*ReportResponse, error) {
	var resp ReportResponse

	if err := c.do(ctx, http.MethodPost, "/dashboards/"+url.PathEscape(dashboardID)+"/report", req, &resp); err != nil {
		return nil, err
	}

	return &resp, nil
}

// Funnel calculates a funnel for a dashboard.
func (c *Client) Funnel(ctx context.Context, dashboardID string, req *FunnelRequest) (*FunnelResponse, error) {
	var resp FunnelResponse

	if err := c.do(ctx, http.MethodPost, "/dashboards/"+url.PathEscape(dashboardID)+"/funnel", req, &resp); err != nil {
		return nil, err
	}

	return &resp, nil
}

// FunnelNext returns the actions following the last step of a funnel (visitor journey).
func (c *Client) FunnelNext(ctx context.Context, dashboardID string, req *FunnelNextRequest) (*FunnelNextResponse, error) {
	var resp FunnelNextResponse

	if err := c.do(ctx, http.MethodPost, "/dashboards/"+url.PathEscape(dashboardID)+"/funnel/next", req, &resp); err != nil {
		return nil, err
	}

	return &resp, nil
}

func (c *Client) do(ctx context.Context, method, path string, body, result any) error {
	req, err := c.newRequest(ctx, method, path, body)

	if err != nil {
		return err
	}

	resp, err := c.http.Do(req)

	if err != nil {
		return err
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return parseError(resp)
	}

	if result == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}

	return json.NewDecoder(resp.Body).Decode(result)
}

func (c *Client) newRequest(ctx context.Context, method, path string, body any) (*http.Request, error) {
	return c.newRequestWithCredentials(ctx, method, path, body, true)
}

func (c *Client) newRequestWithCredentials(ctx context.Context, method, path string, body any, credentials bool) (*http.Request, error) {
	var reader io.Reader

	if body != nil {
		data, err := json.Marshal(body)

		if err != nil {
			return nil, err
		}

		reader = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+apiPath+path, reader)

	if err != nil {
		return nil, err
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	if credentials && c.secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.secret)
	} else {
		// requests authenticated using the session cookie must be sent from a first-party origin
		req.Header.Set("Origin", c.origin)

		if credentials && c.session != "" {
			req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: c.session})
		}
	}

	return req, nil
}

func parseError(resp *http.Response) error {
	data, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	var body struct {
		Errors []struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Field   string `json:"field"`
		} `json:"errors"`
	}
	apiErr := &Error{Status: resp.StatusCode}

	if err := json.Unmarshal(data, &body); err == nil && len(body.Errors) > 0 {
		apiErr.Code = body.Errors[0].Code
		apiErr.Message = body.Errors[0].Message
		apiErr.Field = body.Errors[0].Field

		if len(body.Errors) > 1 {
			messages := make([]string, 0, len(body.Errors))

			for _, e := range body.Errors {
				messages = append(messages, e.Message)
			}

			apiErr.Message = strings.Join(messages, " ")
		}
	} else if resp.StatusCode == http.StatusUnauthorized {
		apiErr.Code = "unauthorized"
	}

	if apiErr.Message == "" {
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			apiErr.Message = "The session or client secret is invalid."
		case http.StatusPaymentRequired:
			apiErr.Message = "This feature requires Pirsch Plus."
		case http.StatusForbidden:
			apiErr.Message = "The permission for this action is missing."
		case http.StatusTooManyRequests:
			apiErr.Message = "Too many requests. Please try again later."
		}
	}

	return apiErr
}
