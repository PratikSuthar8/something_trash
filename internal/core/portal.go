package core

import (
    "encoding/json"
    "net/http"
    "github.com/jackc/pgx/v5/pgxpool"
)

type PortalHandler struct {
    pool *pgxpool.Pool
}

func NewPortalHandler(pool *pgxpool.Pool) *PortalHandler {
    return &PortalHandler{pool: pool}
}

func (h *PortalHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(map[string]string{"message": "Customer portal stub"})
}
