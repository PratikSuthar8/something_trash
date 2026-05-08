package core

import (
    "context"
    "encoding/csv"
    "fmt"
    "net/http"
    "strings"

    "github.com/innowebix/innowebix/internal/auth"
    "github.com/jackc/pgx/v5/pgxpool"
)

type ExportHandler struct {
    pool  *pgxpool.Pool
    cache *MetadataCache
}

func NewExportHandler(pool *pgxpool.Pool, cache *MetadataCache) *ExportHandler {
    return &ExportHandler{pool: pool, cache: cache}
}

func (h *ExportHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    entityName := strings.TrimPrefix(r.URL.Path, "/export/")
    if entityName == "" {
        http.Error(w, "entity required", http.StatusBadRequest)
        return
    }

    graph := h.cache.Get()
    if graph == nil {
        http.Error(w, "metadata not loaded", http.StatusServiceUnavailable)
        return
    }
    entity, ok := graph.Entities[entityName]
    if !ok {
        http.Error(w, "entity not found", http.StatusNotFound)
        return
    }

    // Extract tenant ID from the JWT claims (set by auth middleware)
    tenantID := 0
    if v, ok := r.Context().Value(auth.UserTenantKey).(int); ok {
        tenantID = v
    }

    // Build column list, skip sensitive/encrypted fields if user is not HR
    userRaw := r.Context().Value("user")
    var user *User
    if userRaw != nil {
        user, _ = userRaw.(*User)
    }
    isHR := userHasRole(user, "hr_admin")

    columns := []string{"id"}
    for _, f := range entity.Fields {
        if f.IsSensitive && !isHR {
            continue
        }
        if f.IsEncrypted && !isHR {
            continue
        }
        columns = append(columns, f.Name)
    }

    query := fmt.Sprintf("SELECT %s FROM %s", strings.Join(columns, ", "), entity.TableName)
    args := []interface{}{}
    if entity.IsTenantScoped && tenantID > 0 {
        query += " WHERE tenant_id = $1"
        args = append(args, tenantID)
    }

    rows, err := h.pool.Query(context.Background(), query, args...)
    if err != nil {
        http.Error(w, "query failed: "+err.Error(), http.StatusInternalServerError)
        return
    }
    defer rows.Close()

    w.Header().Set("Content-Type", "text/csv")
    w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s.csv\"", entityName))

    writer := csv.NewWriter(w)
    defer writer.Flush()

    writer.Write(columns)

    dests := make([]interface{}, len(columns))
    for i := range dests {
        var v interface{}
        dests[i] = &v
    }

    for rows.Next() {
        if err := rows.Scan(dests...); err != nil {
            http.Error(w, "scan failed: "+err.Error(), http.StatusInternalServerError)
            return
        }
        record := make([]string, len(columns))
        for i, d := range dests {
            val := *(d.(*interface{}))
            if val == nil {
                record[i] = ""
            } else {
                record[i] = fmt.Sprintf("%v", val)
            }
        }
        writer.Write(record)
    }
}

func userHasRole(user *User, role string) bool {
    if user == nil {
        return false
    }
    for _, r := range user.Roles {
        if r == role {
            return true
        }
    }
    return false
}

// Placeholder: download endpoint will be added in separate commit.
