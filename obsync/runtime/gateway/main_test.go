package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestGatewayUsesNativeObsyncSession(t *testing.T) {
	const origin = "https://obsync.example.test"
	const password = "test-only-internal-password"
	const token = "test-only-gateway-token"
	var loginCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.Header.Get(gatewayHeader) != "" || request.Header.Get("X-HC-User-ID") != "" || request.Header.Get("Authorization") != "" {
			t.Error("gateway leaked platform headers to Obsync")
		}
		if _, err := request.Cookie("HC-Auth-Token"); err == nil {
			t.Error("gateway leaked the platform cookie to Obsync")
		}
		if request.Header.Get("X-Forwarded-Proto") != "https" {
			t.Error("Obsync did not see the HTTPS origin")
		}
		switch request.URL.Path {
		case loginPath:
			loginCalls.Add(1)
			var body map[string]string
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil || body["username"] != "admin" || body["password"] != password || request.Header.Get("Origin") != origin {
				t.Error("invalid request to the native login endpoint")
			}
			http.SetCookie(response, &http.Cookie{Name: sessionCookie, Value: "native", Secure: true, HttpOnly: true, Path: "/"})
			_, _ = io.WriteString(response, `{"username":"admin"}`)
		case mePath, "/api/events", "/api/auth/reauth":
			if cookie, err := request.Cookie(sessionCookie); err != nil || cookie.Value != "native" {
				response.WriteHeader(http.StatusUnauthorized)
				return
			}
			if request.URL.Path == "/api/auth/reauth" && request.Header.Get("Origin") != "https://other.example.test" {
				t.Error("gateway modified the browser Origin of a protected request")
			}
			_, _ = io.WriteString(response, "upstream response")
		default:
			t.Errorf("unexpected upstream request: %s %s", request.Method, request.URL.Path)
		}
	}))
	defer upstream.Close()
	backend, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	gateway := newGateway(backend, backend, origin, token, password)

	do := func(method, path, proof, cookie string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, origin+path, nil)
		request.Header.Set(gatewayHeader, proof)
		request.Header.Set("X-HC-User-ID", "test-platform-user")
		request.Header.Set("Authorization", "Bearer test-platform-token")
		request.Header.Set("Origin", "https://other.example.test")
		request.AddCookie(&http.Cookie{Name: "HC-Auth-Token", Value: "test-platform-cookie"})
		if cookie != "" {
			request.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
		}
		response := httptest.NewRecorder()
		gateway.ServeHTTP(response, request)
		return response
	}

	for _, proof := range []string{"", "wrong"} {
		if code := do(http.MethodGet, mePath, proof, "native").Code; code != http.StatusForbidden {
			t.Fatalf("request without a valid platform proof returned %d", code)
		}
	}
	for _, cookie := range []string{"", "expired"} {
		response := do(http.MethodGet, mePath, token, cookie)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"username":"admin"`) || strings.Contains(response.Body.String(), password) {
			t.Fatal("automatic login did not return the upstream account")
		}
		cookies := response.Result().Cookies()
		if len(cookies) != 1 || cookies[0].Name != sessionCookie || !cookies[0].Secure || !cookies[0].HttpOnly {
			t.Fatal("automatic login did not issue the native secure session cookie")
		}
	}
	if code := do(http.MethodGet, mePath, token, "native").Code; code != http.StatusOK {
		t.Fatalf("valid session returned %d", code)
	}
	if code := do(http.MethodGet, "/api/events", token, "").Code; code != http.StatusUnauthorized {
		t.Fatalf("stream request without a native session returned %d", code)
	}
	if code := do(http.MethodPost, "/api/auth/reauth", token, "native").Code; code != http.StatusOK {
		t.Fatalf("upstream reauthentication returned %d", code)
	}
	for _, path := range []string{loginPath, "/api/auth/password", "/api/admins"} {
		if code := do(http.MethodPost, path, token, "native").Code; code != http.StatusForbidden {
			t.Fatalf("managed account route %s returned %d", path, code)
		}
	}
	if calls := loginCalls.Load(); calls != 2 {
		t.Fatalf("expected two native logins, got %d", calls)
	}
}

func TestSyncPathsKeepDeviceAuthentication(t *testing.T) {
	const token = "test-only-gateway-token"
	type observed struct {
		method string
		uri    string
		body   string
	}
	seen := make(chan observed, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.Header.Get(gatewayHeader) != "" || request.Header.Get("X-HC-User-ID") != "" || request.Header.Get("Cookie") != "" {
			t.Error("gateway leaked platform credentials to the sync listener")
		}
		if request.Header.Get("Origin") != "app://obsidian.md" {
			t.Error("gateway did not preserve the LiveSync Origin")
		}
		body, err := io.ReadAll(request.Body)
		if err != nil {
			t.Error(err)
		}
		seen <- observed{request.Method, request.RequestURI, string(body)}
		if request.Method == http.MethodOptions {
			response.Header().Set("Access-Control-Allow-Origin", request.Header.Get("Origin"))
			response.WriteHeader(http.StatusNoContent)
			return
		}
		if user, password, ok := request.BasicAuth(); ok && user == "test-device" && password == "test-token" {
			response.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(response, `{"db_name":"v_test"}`)
			return
		}
		response.Header().Set("WWW-Authenticate", `Basic realm="obsync"`)
		response.WriteHeader(http.StatusUnauthorized)
	}))
	defer upstream.Close()
	backend, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	gateway := newGateway(backend, backend, "https://obsync.example.test", token, "test-only-internal-password")
	cases := []struct {
		method, path, upstreamURI, body string
		auth                            bool
		status                          int
	}{
		{http.MethodGet, "/sync", "/", "", false, http.StatusUnauthorized},
		{http.MethodGet, "/sync/", "/", "", false, http.StatusUnauthorized},
		{http.MethodGet, "/sync/v_test", "/v_test", "", true, http.StatusOK},
		{http.MethodGet, "/sync/v_test/_changes?feed=longpoll&since=5-g", "/v_test/_changes?feed=longpoll&since=5-g", "", true, http.StatusOK},
		{http.MethodGet, "/sync/v_test/note%2Fwith%20spaces", "/v_test/note%2Fwith%20spaces", "", true, http.StatusOK},
		{http.MethodPost, "/sync/v_test/_bulk_docs", "/v_test/_bulk_docs", `{"docs":[]}`, true, http.StatusOK},
		{http.MethodOptions, "/sync/v_test", "/v_test", "", false, http.StatusNoContent},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Origin", "app://obsidian.md")
		req.Header.Set(gatewayHeader, "must-not-reach-sync")
		req.Header.Set("X-HC-User-ID", "test-platform-user")
		req.AddCookie(&http.Cookie{Name: "HC-Auth-Token", Value: "test-platform-cookie"})
		if tc.auth {
			req.SetBasicAuth("test-device", "test-token")
		}
		out := httptest.NewRecorder()
		gateway.ServeHTTP(out, req)
		if out.Code != tc.status {
			t.Fatalf("%s %s returned %d, want %d", tc.method, tc.path, out.Code, tc.status)
		}
		select {
		case got := <-seen:
			if want := (observed{tc.method, tc.upstreamURI, tc.body}); got != want {
				t.Fatalf("upstream got %v, want %v", got, want)
			}
		default:
			t.Fatalf("%s %s did not reach the sync listener", tc.method, tc.path)
		}
		if tc.method == http.MethodOptions && out.Header().Get("Access-Control-Allow-Origin") != "app://obsidian.md" {
			t.Fatal("gateway did not preserve the CORS preflight response")
		}
	}
	for _, path := range []string{"/sync-other", "/api/auth/me"} {
		out := httptest.NewRecorder()
		gateway.ServeHTTP(out, httptest.NewRequest(http.MethodGet, path, nil))
		if out.Code != http.StatusForbidden {
			t.Fatalf("untrusted console request %s returned %d", path, out.Code)
		}
	}
}
