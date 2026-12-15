package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	controllerPath = "/_mihomo"
	socketDir      = "/run/metacubexd/"
)

func main() {
	if len(os.Args) == 4 && os.Args[1] == "prepare-config" {
		if err := writeProtectedConfig(os.Args[2], os.Args[3]); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) != 1 {
		log.Fatal("Usage: web-linux-amd64 [prepare-config INPUT OUTPUT]")
	}
	token := os.Getenv("CONTROL_TOKEN")
	if token == "" {
		log.Fatal("Missing MetaCubeXD control token")
	}
	server := &http.Server{
		Addr:              ":8080",
		Handler:           gateway(token, unixTransport(socketDir+"control.sock"), unixTransport(socketDir+"mihomo.sock")),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       90 * time.Second,
	}
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func unixTransport(socket string) *http.Transport {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	return &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", socket)
		},
		IdleConnTimeout: 90 * time.Second,
	}
}

func upstream(transport http.RoundTripper) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Transport: transport,
		Rewrite: func(request *httputil.ProxyRequest) {
			request.SetURL(&url.URL{Scheme: "http", Host: "localhost"})
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			// The proxy is often reached while the kernel is starting or switching profiles.
			http.Error(w, "MetaCubeXD backend unavailable", http.StatusBadGateway)
		},
	}
}

func gateway(token string, dashboard, controller http.RoundTripper) http.Handler {
	config, err := json.Marshal(map[string]string{"controlToken": token})
	if err != nil {
		panic(err)
	}
	panel := upstream(dashboard)
	clash := http.StripPrefix(controllerPath, protectReload(upstream(controller), dashboard, token))
	mux := http.NewServeMux()
	mux.Handle(controllerPath+"/", clash)
	mux.HandleFunc("/config.js", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = fmt.Fprintf(w, "window.__METACUBEXD_CONFIG__ = %s;\nwindow.__METACUBEXD_CONFIG__.defaultBackendURL = window.location.origin + %q;\n", config, controllerPath)
	})
	mux.HandleFunc("/_lpk/health", func(w http.ResponseWriter, r *http.Request) {
		probe := r.Clone(r.Context())
		probe.URL.Path = "/api/control/health"
		probe.URL.RawPath = ""
		panel.ServeHTTP(w, probe)
	})
	mux.Handle("/", panel)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/config.js" || path == controllerPath || strings.HasPrefix(path, controllerPath+"/") || strings.HasPrefix(path, "/api/control") {
			w.Header().Set("Cache-Control", "no-store")
			site := r.Header.Get("Sec-Fetch-Site")
			if site == "cross-site" || site == "same-site" {
				http.Error(w, "Open the dashboard from its app URL", http.StatusForbidden)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}
