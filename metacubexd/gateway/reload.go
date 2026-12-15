package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type configReload struct {
	Path    string `json:"path"`
	Payload string `json:"payload"`
}

func protectReload(next http.Handler, dashboard http.RoundTripper, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/configs" {
			next.ServeHTTP(w, r)
			return
		}
		var input configReload
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, "Invalid Mihomo configuration request", http.StatusBadRequest)
			return
		}
		if input.Payload == "" && input.Path != "" && input.Path != "/data/active.yaml" && input.Path != "/data/.lazycat-mihomo.yaml" {
			http.Error(w, "Supply YAML in payload or reload the managed configuration", http.StatusBadRequest)
			return
		}
		// The dashboard's Reload Config action sends an empty path and payload.
		// Read the current composed file so edits saved without a restart are
		// included even though the kernel runs from its own protected copy.
		if input.Payload == "" {
			content, err := readComposedConfig(r, dashboard, token)
			if err != nil {
				http.Error(w, "MetaCubeXD active configuration unavailable", http.StatusBadGateway)
				return
			}
			input.Path = ""
			input.Payload = string(content)
		}
		content, err := protectConfig([]byte(input.Payload))
		if err != nil {
			http.Error(w, "Invalid Mihomo YAML configuration", http.StatusBadRequest)
			return
		}
		input.Path = ""
		input.Payload = string(content)

		body, err := json.Marshal(input)
		if err != nil {
			http.Error(w, "Invalid Mihomo configuration request", http.StatusBadRequest)
			return
		}
		forward := r.Clone(r.Context())
		forward.Body = io.NopCloser(bytes.NewReader(body))
		forward.ContentLength = int64(len(body))
		forward.Header.Del("Content-Length")
		next.ServeHTTP(w, forward)
	})
}

func readComposedConfig(r *http.Request, dashboard http.RoundTripper, token string) ([]byte, error) {
	probe, err := http.NewRequestWithContext(r.Context(), http.MethodGet, "http://localhost/api/control/config/runtime", nil)
	if err != nil {
		return nil, err
	}
	probe.Header.Set("Authorization", "Bearer "+token)
	response, err := dashboard.RoundTrip(probe)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("control agent returned HTTP %d", response.StatusCode)
	}
	return io.ReadAll(response.Body)
}
