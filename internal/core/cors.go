package core

import (
    "net/http"
    "os"
    "strings"
)

func CorsMiddleware(next http.Handler) http.Handler {
    allowed := os.Getenv("CORS_ORIGINS")
    if allowed == "" {
        allowed = "http://localhost:5173,http://127.0.0.1:5173"
    }
    origins := strings.Split(allowed, ",")
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        origin := r.Header.Get("Origin")
        for _, o := range origins {
            if strings.TrimSpace(o) == origin {
                w.Header().Set("Access-Control-Allow-Origin", origin)
                break
            }
        }
        w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
        w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
        if r.Method == http.MethodOptions {
            w.WriteHeader(http.StatusNoContent)
            return
        }
        next.ServeHTTP(w, r)
    })
}
