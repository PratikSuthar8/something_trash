package core

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
)

type I18nHandler struct {
    pool *pgxpool.Pool
}

func NewI18nHandler(pool *pgxpool.Pool) *I18nHandler {
    return &I18nHandler{pool: pool}
}

func (h *I18nHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    lang := r.URL.Query().Get("lang")
    if lang == "" {
        lang = "en"
    }
    module := r.URL.Query().Get("module")
    query := "SELECT msgid, msgstr FROM core.translation WHERE language_code = $1"
    args := []interface{}{lang}
    if module != "" {
        query += " AND module = $2"
        args = append(args, module)
    }
    rows, err := h.pool.Query(r.Context(), query, args...)
    if err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }
    defer rows.Close()
    translations := make(map[string]string)
    for rows.Next() {
        var msgid, msgstr string
        rows.Scan(&msgid, &msgstr)
        translations[msgid] = msgstr
    }
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(translations)
}
