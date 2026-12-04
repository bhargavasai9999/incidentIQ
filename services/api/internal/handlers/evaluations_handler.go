package handlers

import (
	"bytes"
	"io"
	"net/http"
	"time"
)

var evalHTTPClient = &http.Client{Timeout: 60 * time.Second}

// NewRunEvaluationsHandler handles POST /api/v1/evaluations/run by forwarding to the Python AI Engine.
func NewRunEvaluationsHandler(deps *Deps) http.HandlerFunc {
	return proxyAIEvaluations(deps, http.MethodPost, "/api/v1/evaluations/run")
}

// NewGetLatestEvaluationsHandler handles GET /api/v1/evaluations/latest.
func NewGetLatestEvaluationsHandler(deps *Deps) http.HandlerFunc {
	return proxyAIEvaluations(deps, http.MethodGet, "/api/v1/evaluations/latest")
}

func proxyAIEvaluations(deps *Deps, method, path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.AIEngineURL == "" {
			respondError(w, http.StatusServiceUnavailable, "ai_engine_unconfigured", "AI engine URL is not configured")
			return
		}

		var bodyReader io.Reader
		if method == http.MethodPost && r.Body != nil {
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				respondError(w, http.StatusBadRequest, "read_error", err.Error())
				return
			}
			if len(bytes.TrimSpace(raw)) > 0 {
				bodyReader = bytes.NewReader(raw)
			}
		}

		req, err := http.NewRequestWithContext(r.Context(), method, deps.AIEngineURL+path, bodyReader)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "request_error", err.Error())
			return
		}
		if bodyReader != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		resp, err := evalHTTPClient.Do(req)
		if err != nil {
			respondError(w, http.StatusBadGateway, "ai_engine_unreachable", err.Error())
			return
		}
		defer resp.Body.Close()

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}
}
