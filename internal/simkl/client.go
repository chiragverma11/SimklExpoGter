package simkl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

var (
	AllowedTypes          = []string{"shows", "movies", "anime"}
	AllowedStatuses       = []string{"watching", "plantowatch", "hold", "completed", "dropped"}
	AllowedExtendedValues = []string{"full", "full_anime_seasons", "simkl_ids_only", "ids_only"}

	// AppName and AppVersion identify this client on every Simkl API request.
	// Simkl has required both URL parameters plus a descriptive User-Agent
	// header since 2026-04-22.
	AppName = "simklexpogter"
	// AppVersion is overridden at build time with -ldflags.
	AppVersion = "0.1.2"

	// DefaultClientID is the bundled Simkl AUTH V2 client ID. Simkl AUTH V2
	// client IDs are public, so shipping one in the binary is expected. When
	// empty, the user must enter their own client ID in settings.
	DefaultClientID = ""
)

const (
	// DefaultScope is read-only. This application never writes to Simkl.
	DefaultScope = "media:read"
)

type Client struct {
	baseURL    string
	httpClient *http.Client
}

type DeviceCodeResponse struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURL         string `json:"verification_uri"`
	VerificationURLComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

type DeviceCodeStatusResponse struct {
	Result       string
	Message      string
	AccessToken  string
	RefreshToken string
	Scope        string
	ExpiresIn    int
}

type FetchRequest struct {
	Type                 string
	Status               string
	DateFrom             string
	Extended             string
	EpisodeWatchedAt     bool
	IncludeMemos         bool
	IncludeNextWatchInfo bool
	IncludeAllEpisodes   string
	EpisodeRuntime       bool
	EpisodeTvdbID        bool
	AllowRewatch         bool
}

type TokenResponse struct {
	AccessToken      string `json:"access_token"`
	TokenType        string `json:"token_type"`
	Scope            string `json:"scope"`
	ExpiresIn        int    `json:"expires_in"`
	RefreshToken     string `json:"refresh_token"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

// APIError is returned for non-2xx Simkl responses so callers can distinguish
// authentication failures and oversized payloads.
type APIError struct {
	StatusCode int
	Code       string
	Message    string
	Body       string
}

func (e *APIError) Error() string {
	switch {
	case strings.TrimSpace(e.Message) != "":
		return fmt.Sprintf("simkl request failed (%d): %s", e.StatusCode, e.Message)
	case strings.TrimSpace(e.Body) != "":
		return fmt.Sprintf("simkl request failed (%d): %s", e.StatusCode, e.Body)
	default:
		return fmt.Sprintf("simkl request failed (%d)", e.StatusCode)
	}
}

func IsUnauthorized(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusUnauthorized
}

func IsMaxItems(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	text := strings.ToLower(apiErr.Code + " " + apiErr.Message + " " + apiErr.Body)
	return strings.Contains(text, "max_items") ||
		strings.Contains(text, "too many items") ||
		strings.Contains(text, "too many episodes")
}

func IsEpisodesMaxItems(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	text := strings.ToLower(apiErr.Code + " " + apiErr.Message + " " + apiErr.Body)
	return strings.Contains(text, "too many episodes")
}

func NewClient() *Client {
	return NewClientWithBaseURL("https://api.simkl.com", &http.Client{
		Timeout: 45 * time.Second,
	})
}

func NewClientWithBaseURL(baseURL string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{
			Timeout: 45 * time.Second,
		}
	}

	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: httpClient,
	}
}

// ResolveClientID reports the client ID that requests will actually use: the
// saved value, then the bundled default, then SIMKL_CLIENT_ID.
func ResolveClientID(clientID string) string {
	return effectiveClientID(clientID)
}

func effectiveClientID(clientID string) string {
	clientID = strings.TrimSpace(clientID)
	if clientID != "" {
		return clientID
	}
	if clientID = strings.TrimSpace(DefaultClientID); clientID != "" {
		return clientID
	}
	// Allow packagers to supply a bundled public client ID without patching
	// the source tree.
	return strings.TrimSpace(os.Getenv("SIMKL_CLIENT_ID"))
}

func (c *Client) userAgent() string {
	return fmt.Sprintf("%s/%s", AppName, AppVersion)
}

// RequestDeviceCode starts an AUTH V2 device flow (RFC 8628).
func (c *Client) RequestDeviceCode(ctx context.Context, clientID, scope string) (DeviceCodeResponse, error) {
	clientID = effectiveClientID(clientID)
	if clientID == "" {
		return DeviceCodeResponse{}, errors.New("missing Simkl client ID")
	}
	if strings.TrimSpace(scope) == "" {
		scope = DefaultScope
	}

	values := url.Values{}
	values.Set("client_id", clientID)
	values.Set("scope", scope)

	var response DeviceCodeResponse
	if err := c.doForm(ctx, c.baseURL+"/oauth2/device", values, &response); err != nil {
		return DeviceCodeResponse{}, err
	}

	return response, nil
}

// PollDeviceCode exchanges the device code for tokens. While the user has not
// approved the request Simkl returns a 400 with a machine-readable error; those
// are reported as Result "KO" so the UI can keep polling.
func (c *Client) PollDeviceCode(ctx context.Context, clientID, deviceCode string) (DeviceCodeStatusResponse, error) {
	clientID = effectiveClientID(clientID)
	if clientID == "" {
		return DeviceCodeStatusResponse{}, errors.New("missing Simkl client ID")
	}

	values := url.Values{}
	values.Set("grant_type", "urn:ietf:params:oauth:grant-type:device_code")
	values.Set("client_id", clientID)
	values.Set("device_code", deviceCode)

	var token TokenResponse
	err := c.doForm(ctx, c.baseURL+"/oauth2/token", values, &token)
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) {
			switch apiErr.Code {
			case "authorization_pending":
				return DeviceCodeStatusResponse{Result: "KO", Message: "Authorization pending"}, nil
			case "slow_down":
				return DeviceCodeStatusResponse{Result: "KO", Message: "Slow down"}, nil
			case "expired_token":
				return DeviceCodeStatusResponse{Result: "KO", Message: "Expired token"}, nil
			case "access_denied":
				return DeviceCodeStatusResponse{Result: "KO", Message: "Access denied"}, nil
			}
		}
		return DeviceCodeStatusResponse{}, err
	}

	if strings.TrimSpace(token.AccessToken) == "" {
		return DeviceCodeStatusResponse{}, errors.New("Simkl returned an empty access token")
	}

	return DeviceCodeStatusResponse{
		Result:       "OK",
		Message:      "Authorized",
		AccessToken:  token.AccessToken,
		RefreshToken: token.RefreshToken,
		Scope:        token.Scope,
		ExpiresIn:    token.ExpiresIn,
	}, nil
}

// RefreshAccessToken uses a refresh token to obtain a new access token.
func (c *Client) RefreshAccessToken(ctx context.Context, clientID, refreshToken string) (TokenResponse, error) {
	clientID = effectiveClientID(clientID)
	if clientID == "" {
		return TokenResponse{}, errors.New("missing Simkl client ID")
	}
	if strings.TrimSpace(refreshToken) == "" {
		return TokenResponse{}, errors.New("missing Simkl refresh token")
	}

	values := url.Values{}
	values.Set("grant_type", "refresh_token")
	values.Set("client_id", clientID)
	values.Set("refresh_token", refreshToken)

	var token TokenResponse
	if err := c.doForm(ctx, c.baseURL+"/oauth2/token", values, &token); err != nil {
		return TokenResponse{}, err
	}
	if strings.TrimSpace(token.AccessToken) == "" {
		return TokenResponse{}, errors.New("Simkl returned an empty access token")
	}
	return token, nil
}

// RevokeToken invalidates the whole grant that issued token. Simkl always
// answers 200, so a nil error does not prove the token was live.
func (c *Client) RevokeToken(ctx context.Context, clientID, token string) error {
	clientID = effectiveClientID(clientID)
	if clientID == "" || strings.TrimSpace(token) == "" {
		return nil
	}

	values := url.Values{}
	values.Set("client_id", clientID)
	values.Set("token", token)

	return c.doForm(ctx, c.baseURL+"/oauth2/revoke", values, nil)
}

func (c *Client) FetchActivities(ctx context.Context, clientID, accessToken string) (map[string]any, error) {
	request, err := c.newRequest(ctx, http.MethodGet, c.baseURL+"/sync/activities", clientID, accessToken, nil)
	if err != nil {
		return nil, err
	}

	var response map[string]any
	if err := c.doJSON(request, &response); err != nil {
		return nil, err
	}

	return response, nil
}

func (c *Client) FetchAllItems(ctx context.Context, clientID, accessToken string, fetchRequest FetchRequest) (map[string]any, error) {
	endpoint := c.baseURL + "/sync/all-items"
	if strings.TrimSpace(fetchRequest.Type) != "" {
		endpoint += "/" + url.PathEscape(fetchRequest.Type)
	}
	if strings.TrimSpace(fetchRequest.Status) != "" {
		endpoint += "/" + url.PathEscape(fetchRequest.Status)
	}
	endpoint += "/"

	query := url.Values{}
	if strings.TrimSpace(fetchRequest.DateFrom) != "" {
		query.Set("date_from", fetchRequest.DateFrom)
	}
	if strings.TrimSpace(fetchRequest.Extended) != "" {
		query.Set("extended", fetchRequest.Extended)
	}
	if fetchRequest.EpisodeWatchedAt {
		query.Set("episode_watched_at", "yes")
	}
	if fetchRequest.IncludeMemos {
		query.Set("memos", "yes")
	}
	if fetchRequest.IncludeNextWatchInfo {
		query.Set("next_watch_info", "yes")
	}
	if strings.TrimSpace(fetchRequest.IncludeAllEpisodes) != "" {
		query.Set("include_all_episodes", fetchRequest.IncludeAllEpisodes)
	}
	if fetchRequest.EpisodeRuntime {
		query.Set("episode_runtime", "yes")
	}
	if fetchRequest.EpisodeTvdbID {
		query.Set("episode_tvdb_id", "yes")
	}
	if fetchRequest.AllowRewatch {
		query.Set("allow_rewatch", "yes")
	}
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}

	request, err := c.newRequest(ctx, http.MethodGet, endpoint, clientID, accessToken, nil)
	if err != nil {
		return nil, err
	}

	var raw any
	if err := c.doJSON(request, &raw); err != nil {
		return nil, err
	}
	if raw == nil {
		return map[string]any{}, nil
	}

	response, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("unexpected Simkl payload type %T", raw)
	}

	return response, nil
}

func (c *Client) newRequest(ctx context.Context, method, endpoint, clientID, accessToken string, body io.Reader) (*http.Request, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}

	query := parsed.Query()
	query.Set("client_id", effectiveClientID(clientID))
	query.Set("app-name", AppName)
	query.Set("app-version", AppVersion)
	parsed.RawQuery = query.Encode()

	request, err := http.NewRequestWithContext(ctx, method, parsed.String(), body)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", c.userAgent())
	if strings.TrimSpace(accessToken) != "" {
		request.Header.Set("Authorization", "Bearer "+accessToken)
	}
	return request, nil
}

func (c *Client) doJSON(request *http.Request, target any) error {
	if request.Header.Get("Accept") == "" {
		request.Header.Set("Accept", "application/json")
	}
	request.Header.Set("User-Agent", c.userAgent())

	response, err := c.httpClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return newAPIError(response)
	}

	if target == nil {
		return nil
	}

	decoder := json.NewDecoder(response.Body)
	if err := decoder.Decode(target); err != nil && err != io.EOF {
		return err
	}

	return nil
}

func (c *Client) doForm(ctx context.Context, endpoint string, values url.Values, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(values.Encode()))
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("User-Agent", c.userAgent())

	response, err := c.httpClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return newAPIError(response)
	}

	if target == nil {
		_, _ = io.Copy(io.Discard, response.Body)
		return nil
	}

	decoder := json.NewDecoder(response.Body)
	if err := decoder.Decode(target); err != nil && err != io.EOF {
		return err
	}
	return nil
}

func newAPIError(response *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(response.Body, 16*1024))
	text := strings.TrimSpace(string(body))

	apiErr := &APIError{
		StatusCode: response.StatusCode,
		Body:       text,
	}

	var payload struct {
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
		Message          string `json:"message"`
	}
	if json.Unmarshal(body, &payload) == nil {
		apiErr.Code = strings.TrimSpace(payload.Error)
		apiErr.Message = strings.TrimSpace(firstNonEmpty(payload.ErrorDescription, payload.Message))
	}
	if apiErr.Message == "" {
		apiErr.Message = text
	}

	return apiErr
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
