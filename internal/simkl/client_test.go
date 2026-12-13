package simkl

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestDeviceCodeSendsFormAndIdentity(t *testing.T) {
	var gotPath, gotBody, gotUserAgent, gotContentType string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotUserAgent = r.Header.Get("User-Agent")
		gotContentType = r.Header.Get("Content-Type")
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"device_code": "device-1",
			"user_code": "ABCD-1234",
			"verification_uri": "https://simkl.com/pin",
			"verification_uri_complete": "https://simkl.com/pin?user_code=ABCD-1234",
			"expires_in": 900,
			"interval": 5
		}`)
	}))
	defer server.Close()

	client := NewClientWithBaseURL(server.URL, server.Client())
	response, err := client.RequestDeviceCode(context.Background(), "client-1", "media:read")
	if err != nil {
		t.Fatalf("RequestDeviceCode returned error: %v", err)
	}

	if gotPath != "/oauth2/device" {
		t.Fatalf("unexpected path %q", gotPath)
	}
	if !strings.HasPrefix(gotContentType, "application/x-www-form-urlencoded") {
		t.Fatalf("unexpected content type %q", gotContentType)
	}
	if !strings.Contains(gotBody, "client_id=client-1") || !strings.Contains(gotBody, "scope=media%3Aread") {
		t.Fatalf("unexpected form body %q", gotBody)
	}
	if want := AppName + "/" + AppVersion; gotUserAgent != want {
		t.Fatalf("unexpected user agent %q, want %q", gotUserAgent, want)
	}
	if response.DeviceCode != "device-1" || response.UserCode != "ABCD-1234" {
		t.Fatalf("unexpected device response %#v", response)
	}
	if response.VerificationURLComplete == "" {
		t.Fatal("expected verification_uri_complete to be parsed")
	}
	if response.Interval != 5 || response.ExpiresIn != 900 {
		t.Fatalf("unexpected polling values %#v", response)
	}
}

func TestPollDeviceCodeReportsPendingAsKO(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":"authorization_pending","error_description":"Authorization pending"}`)
	}))
	defer server.Close()

	client := NewClientWithBaseURL(server.URL, server.Client())
	status, err := client.PollDeviceCode(context.Background(), "client-1", "device-1")
	if err != nil {
		t.Fatalf("PollDeviceCode returned error: %v", err)
	}
	if status.Result != "KO" || status.Message != "Authorization pending" {
		t.Fatalf("unexpected status %#v", status)
	}
}

func TestPollDeviceCodeReturnsTokens(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"access_token": "simkl_at_token-1",
			"refresh_token": "simkl_rt_refresh-1",
			"scope": "media:read",
			"expires_in": 604800
		}`)
	}))
	defer server.Close()

	client := NewClientWithBaseURL(server.URL, server.Client())
	status, err := client.PollDeviceCode(context.Background(), "client-1", "device-1")
	if err != nil {
		t.Fatalf("PollDeviceCode returned error: %v", err)
	}
	if status.Result != "OK" || status.AccessToken != "simkl_at_token-1" || status.RefreshToken != "simkl_rt_refresh-1" {
		t.Fatalf("unexpected status %#v", status)
	}
	if status.Scope != "media:read" || status.ExpiresIn != 604800 {
		t.Fatalf("unexpected scope/expiry %#v", status)
	}
}

func TestFetchAllItemsSendsIdentityAndNewFlags(t *testing.T) {
	var gotQuery string
	var gotUserAgent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		gotUserAgent = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"shows":[]}`)
	}))
	defer server.Close()

	client := NewClientWithBaseURL(server.URL, server.Client())
	_, err := client.FetchAllItems(context.Background(), "client-1", "simkl_at_token-1", FetchRequest{
		Type:                 "shows",
		Status:               "completed",
		Extended:             "full",
		IncludeAllEpisodes:   "yes",
		EpisodeRuntime:       true,
		EpisodeTvdbID:        true,
		AllowRewatch:         true,
		IncludeNextWatchInfo: true,
	})
	if err != nil {
		t.Fatalf("FetchAllItems returned error: %v", err)
	}

	for _, want := range []string{
		"client_id=client-1",
		"app-name=" + AppName,
		"app-version=" + AppVersion,
		"include_all_episodes=yes",
		"episode_runtime=yes",
		"episode_tvdb_id=yes",
		"allow_rewatch=yes",
		"next_watch_info=yes",
	} {
		if !strings.Contains(gotQuery, want) {
			t.Fatalf("query %q does not contain %q", gotQuery, want)
		}
	}
	if want := AppName + "/" + AppVersion; gotUserAgent != want {
		t.Fatalf("unexpected user agent %q, want %q", gotUserAgent, want)
	}
}

func TestRefreshAccessTokenUsesRefreshGrant(t *testing.T) {
	var gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"access_token": "simkl_at_new",
			"refresh_token": "simkl_rt_new",
			"scope": "media:read",
			"expires_in": 604800
		}`)
	}))
	defer server.Close()

	client := NewClientWithBaseURL(server.URL, server.Client())
	token, err := client.RefreshAccessToken(context.Background(), "client-1", "simkl_rt_old")
	if err != nil {
		t.Fatalf("RefreshAccessToken returned error: %v", err)
	}
	if !strings.Contains(gotBody, "grant_type=refresh_token") || !strings.Contains(gotBody, "refresh_token=simkl_rt_old") {
		t.Fatalf("unexpected form body %q", gotBody)
	}
	if token.AccessToken != "simkl_at_new" || token.RefreshToken != "simkl_rt_new" {
		t.Fatalf("unexpected token response %#v", token)
	}
}
