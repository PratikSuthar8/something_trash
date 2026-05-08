package core

import (
    "context"
    "net/http"
    "strconv"
	"fmt"
)

const TenantKey = "tenant_id"

func TenantMiddleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        tidStr := r.Header.Get("X-Tenant-ID")
        if tidStr == "" {
            http.Error(w, "X-Tenant-ID header required", http.StatusBadRequest)
            return
        }
        tid, err := strconv.Atoi(tidStr)
        if err != nil {
            http.Error(w, "invalid tenant id", http.StatusBadRequest)
            return
        }
        ctx := context.WithValue(r.Context(), TenantKey, tid)
        next.ServeHTTP(w, r.WithContext(ctx))
    })
}

func ExtractTenantID(ctx context.Context) (int, error) {
    if ctx == nil {
        return 0, fmt.Errorf("context not found")
    }
    tid, ok := ctx.Value(TenantKey).(int)
    if !ok {
        return 0, fmt.Errorf("tenant_id not found in context")
    }
    return tid, nil
}
