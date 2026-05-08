package core

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

const maxQueryDepth = 10

func QueryDepthLimiter(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/graphql") {
			bodyBytes, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, `{"error":"cannot read body"}`, http.StatusBadRequest)
				return
			}
			r.Body.Close()

			var body struct {
				Query     string                 `json:"query"`
				Variables map[string]interface{} `json:"variables"`
			}
			if err := json.Unmarshal(bodyBytes, &body); err == nil && body.Query != "" {
				// Allow introspection queries without depth check
				if !strings.Contains(body.Query, "__schema") && !strings.Contains(body.Query, "__type") {
					if calculateDepth(body.Query) > maxQueryDepth {
						http.Error(w, `{"error":"Query too deep"}`, http.StatusBadRequest)
						return
					}
				}
			}
			r.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		}
		next.ServeHTTP(w, r)
	})
}

func calculateDepth(query string) int {
	depth, max := 0, 0
	for _, ch := range query {
		if ch == '{' {
			depth++
			if depth > max {
				max = depth
			}
		}
		if ch == '}' {
			depth--
		}
	}
	return max
}
