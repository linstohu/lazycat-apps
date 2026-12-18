package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

const (
	gatewayHeader = "X-Obsync-Gateway-Token"
	sessionCookie = "__Host-obsync_session"
	loginPath     = "/api/auth/login"
	mePath        = "/api/auth/me"
)

func rewriteUpstream(request *httputil.ProxyRequest, upstream *url.URL) {
	request.SetURL(upstream)
	request.Out.Host = request.In.Host
	request.Out.Header.Set("X-Forwarded-Proto", "https")
	request.Out.Header["X-Forwarded-For"] = request.In.Header.Values("X-Forwarded-For")
	request.Out.Header.Del(gatewayHeader)
	request.Out.Header.Del("Cookie")
	for name := range request.Out.Header {
		if strings.HasPrefix(strings.ToLower(name), "x-hc-") {
			request.Out.Header.Del(name)
		}
	}
}

func syncPath(path string) string {
	if path == "/sync" {
		return "/"
	}
	return strings.TrimPrefix(path, "/sync")
}

func newGateway(upstream, syncUpstream *url.URL, origin, token, password string) http.Handler {
	loginBody, _ := json.Marshal(map[string]string{"username": "admin", "password": password})
	loginURL := upstream.ResolveReference(&url.URL{Path: loginPath}).String()
	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	syncProxy := &httputil.ReverseProxy{
		Rewrite: func(request *httputil.ProxyRequest) {
			rewriteUpstream(request, syncUpstream)
			request.Out.URL.Path = syncPath(request.In.URL.Path)
			request.Out.URL.RawPath = syncPath(request.In.URL.RawPath)
		},
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(request *httputil.ProxyRequest) {
			rewriteUpstream(request, upstream)
			request.Out.Header.Del("Authorization")
			if cookie, err := request.In.Cookie(sessionCookie); err == nil {
				request.Out.AddCookie(cookie)
			}
		},
		ModifyResponse: func(response *http.Response) error {
			request := response.Request
			if request.Method != http.MethodGet || request.URL.Path != mePath || response.StatusCode != http.StatusUnauthorized {
				return nil
			}

			login, err := http.NewRequestWithContext(request.Context(), http.MethodPost, loginURL, bytes.NewReader(loginBody))
			if err != nil {
				return err
			}
			login.Host = request.Host
			login.Header.Set("Content-Type", "application/json")
			login.Header.Set("Origin", origin)
			login.Header.Set("X-Forwarded-Proto", "https")
			login.Header.Set("User-Agent", request.UserAgent())
			login.Header["X-Forwarded-For"] = request.Header.Values("X-Forwarded-For")
			session, err := client.Do(login)
			if err != nil {
				return err
			}
			if session.StatusCode != http.StatusOK {
				session.Body.Close()
				return fmt.Errorf("managed Obsync login returned HTTP %d", session.StatusCode)
			}
			response.Body.Close()
			*response = *session
			return nil
		},
	}
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if path := request.URL.EscapedPath(); path == "/sync" || strings.HasPrefix(path, "/sync/") {
			syncProxy.ServeHTTP(response, request)
			return
		}
		if subtle.ConstantTimeCompare([]byte(request.Header.Get(gatewayHeader)), []byte(token)) != 1 {
			response.Header().Set("Cache-Control", "no-store")
			http.Error(response, "Forbidden", http.StatusForbidden)
			return
		}
		path := request.URL.Path
		managedAccount := request.Method == http.MethodPost && (path == loginPath || path == "/api/auth/password" || path == "/api/admins")
		if managedAccount || request.Method == http.MethodDelete && strings.HasPrefix(path, "/api/admins/") {
			response.Header().Set("Cache-Control", "no-store")
			response.Header().Set("Content-Type", "application/json")
			response.WriteHeader(http.StatusForbidden)
			_, _ = response.Write([]byte(`{"error":{"code":"managed_admin","message":"The Obsync administrator is managed by Lazycat."}}`))
			return
		}
		proxy.ServeHTTP(response, request)
	})
}

func run(server *http.Server) error {
	signals, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithCancel(signals)
	defer cancel()

	obsync := exec.CommandContext(ctx, "/lzcapp/pkg/content/start-managed-obsync")
	obsync.Stdout, obsync.Stderr = os.Stdout, os.Stderr
	obsync.Cancel = func() error { return obsync.Process.Signal(syscall.SIGTERM) }
	obsync.WaitDelay = 10 * time.Second
	if err := obsync.Start(); err != nil {
		return fmt.Errorf("start Obsync: %w", err)
	}
	obsyncDone := make(chan error, 1)
	go func() { obsyncDone <- obsync.Wait() }()

	gatewayDone := make(chan error, 1)
	go func() { gatewayDone <- server.ListenAndServe() }()
	select {
	case err := <-gatewayDone:
		cancel()
		<-obsyncDone
		return err
	case err := <-obsyncDone:
		_ = server.Close()
		if signals.Err() != nil {
			return nil
		}
		return fmt.Errorf("Obsync stopped: %v", err)
	case <-signals.Done():
		_ = server.Close()
		<-obsyncDone
		return nil
	}
}

func main() {
	password := os.Getenv("OBSYNC_LAZYCAT_ADMIN_PASSWORD")
	token := os.Getenv("OBSYNC_LAZYCAT_GATEWAY_TOKEN")
	for _, secret := range []string{password, token} {
		if _, err := hex.DecodeString(secret); err != nil || len(secret) != 64 {
			log.Fatal("Lazycat did not provide the Obsync gateway secrets")
		}
	}
	origin, err := url.Parse(os.Getenv("OBSYNC__ADMIN__PUBLIC_URL"))
	if err != nil || origin.Scheme != "https" || origin.Host == "" {
		log.Fatal("Missing or invalid Obsync HTTPS origin")
	}
	server := &http.Server{
		Addr:              "127.0.0.1:8082",
		Handler:           newGateway(&url.URL{Scheme: "http", Host: "127.0.0.1:8081"}, &url.URL{Scheme: "http", Host: "127.0.0.1:8080"}, "https://"+origin.Host, token, password),
		ReadHeaderTimeout: 10 * time.Second,
	}
	if err := run(server); err != nil {
		log.Fatal(err)
	}
}
