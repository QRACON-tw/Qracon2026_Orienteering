package httpapi

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// ParseAllowedOrigins validates a comma-separated list of exact web origins.
// Plain HTTP is accepted only for localhost or a loopback IP, for local use.
func ParseAllowedOrigins(value string) ([]string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, errors.New("CORS_ALLOWED_ORIGINS is required")
	}
	var origins []string
	seen := make(map[string]struct{})
	for _, item := range strings.Split(value, ",") {
		origin, err := canonicalOrigin(strings.TrimSpace(item))
		if err != nil {
			return nil, errors.New("CORS_ALLOWED_ORIGINS contains an invalid origin")
		}
		if _, exists := seen[origin]; !exists {
			seen[origin] = struct{}{}
			origins = append(origins, origin)
		}
	}
	if len(origins) == 0 {
		return nil, errors.New("CORS_ALLOWED_ORIGINS is required")
	}
	return origins, nil
}

func originMiddleware(allowedOrigins []string, next http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, value := range allowedOrigins {
		if origin, err := canonicalOrigin(value); err == nil {
			allowed[origin] = struct{}{}
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if r.Method == http.MethodOptions {
			canonical, err := canonicalOrigin(origin)
			if err != nil || !containsOrigin(allowed, canonical) {
				writeOriginError(w)
				return
			}
			setOriginHeaders(w, canonical)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key")
			w.Header().Set("Access-Control-Max-Age", "600")
			w.WriteHeader(http.StatusNoContent)
			return
		}

		if origin == "" {
			if isWriteMethod(r.Method) {
				writeOriginError(w)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		canonical, err := canonicalOrigin(origin)
		if err != nil || !containsOrigin(allowed, canonical) {
			writeOriginError(w)
			return
		}
		setOriginHeaders(w, canonical)
		next.ServeHTTP(w, r)
	})
}

func canonicalOrigin(value string) (string, error) {
	if value == "" {
		return "", errors.New("origin is empty")
	}
	u, err := url.Parse(value)
	if err != nil || u.Opaque != "" || u.User != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("invalid origin")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" {
		if scheme != "http" {
			return "", errors.New("unsupported origin scheme")
		}
		host := strings.ToLower(u.Hostname())
		ip := net.ParseIP(host)
		if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return "", errors.New("HTTP origins must be loopback")
		}
	}
	return scheme + "://" + strings.ToLower(u.Host), nil
}

func containsOrigin(allowed map[string]struct{}, origin string) bool {
	_, ok := allowed[origin]
	return ok
}

func setOriginHeaders(w http.ResponseWriter, origin string) {
	w.Header().Add("Vary", "Origin")
	w.Header().Set("Access-Control-Allow-Origin", origin)
}

func isWriteMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func writeOriginError(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "origin_not_allowed"})
}
