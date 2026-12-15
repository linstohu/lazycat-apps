package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (fn transportFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return fn(r)
}

func echoTransport(service string) http.RoundTripper {
	return transportFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(service + " " + r.URL.RequestURI())),
		}, nil
	})
}

func TestGatewayRoutes(t *testing.T) {
	app := gateway("test-token", echoTransport("panel"), echoTransport("core"))
	for _, tc := range []struct{ path, site, body string }{
		{"/profiles", "same-site", "panel /profiles"},
		{"/api/control/profiles", "same-origin", "panel /api/control/profiles"},
		{"/_mihomo/proxies?include=all", "same-origin", "core /proxies?include=all"},
		{"/_lpk/health", "", "panel /api/control/health"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, tc.path, nil)
			request.Header.Set("Sec-Fetch-Site", tc.site)
			response := httptest.NewRecorder()
			app.ServeHTTP(response, request)
			if response.Code != http.StatusOK || response.Body.String() != tc.body {
				t.Fatalf("received %d %q, expected %q", response.Code, response.Body.String(), tc.body)
			}
		})
	}
}

func TestGatewayPrivatePaths(t *testing.T) {
	app := gateway("test-token", echoTransport("panel"), echoTransport("core"))
	for _, path := range []string{"/config.js", "/api/control/kernel/stop", "/_mihomo/configs"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("Sec-Fetch-Site", "same-site")
		response := httptest.NewRecorder()
		app.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: unexpected HTTP %d or cache header", path, response.Code)
		}
	}
	response := httptest.NewRecorder()
	app.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/config.js", nil))
	if !strings.Contains(response.Body.String(), `"test-token"`) ||
		!strings.Contains(response.Body.String(), `window.location.origin + "/_mihomo"`) {
		t.Fatalf("invalid dashboard bootstrap: %q", response.Body.String())
	}
}

func TestGatewayReloadReappliesPlatformExclusions(t *testing.T) {
	var reads int
	dashboard := transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/control/config/runtime" || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Fatalf("unexpected active config request: %s", r.URL.Path)
		}
		reads++
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("mode: rule\ntun:\n  route-exclude-address: [192.0.2.0/24]\n")),
		}, nil
	})
	var requests []configReload
	controller := transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodPut || r.URL.RequestURI() != "/configs?force=true" {
			t.Fatalf("unexpected controller request: %s %s", r.Method, r.URL.RequestURI())
		}
		if r.Header.Get("Authorization") != "Bearer core-secret" {
			t.Fatal("controller credentials changed")
		}
		var input configReload
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Fatal(err)
		}
		requests = append(requests, input)
		return &http.Response{StatusCode: http.StatusNoContent, Header: make(http.Header), Body: http.NoBody}, nil
	})
	app := gateway("test-token", dashboard, controller)
	for _, tc := range []struct {
		body        string
		wantCode    int
		wantAddress string
	}{
		{`{"path":"","payload":""}`, http.StatusNoContent, "192.0.2.0/24"},
		{`{"path":"/data/active.yaml","payload":""}`, http.StatusNoContent, "192.0.2.0/24"},
		{`{"payload":"tun: {route-exclude-address: ['198.51.100.0/24']}"}`, http.StatusNoContent, "198.51.100.0/24"},
		{`{"path":"/unmanaged.yaml"}`, http.StatusBadRequest, ""},
		{`{"payload":"tun: ["}`, http.StatusBadRequest, ""},
	} {
		request := httptest.NewRequest(http.MethodPut, "/_mihomo/configs?force=true", strings.NewReader(tc.body))
		request.Header.Set("Sec-Fetch-Site", "same-origin")
		request.Header.Set("Authorization", "Bearer core-secret")
		response := httptest.NewRecorder()
		app.ServeHTTP(response, request)
		if response.Code != tc.wantCode {
			t.Fatalf("reload %s: got HTTP %d, want %d", tc.body, response.Code, tc.wantCode)
		}
		if tc.wantAddress != "" {
			last := requests[len(requests)-1]
			if last.Path != "" || !strings.Contains(last.Payload, tc.wantAddress) || !strings.Contains(last.Payload, "172.18.0.1/32") {
				t.Fatalf("reload did not protect the YAML: %+v", last)
			}
		}
	}
	if reads != 2 || len(requests) != 3 {
		t.Fatalf("unexpected config request counts: dashboard %d, controller %d", reads, len(requests))
	}
}
