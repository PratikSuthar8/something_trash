package core

import (
    "encoding/json"
    "net/http"
    "strconv"
    "github.com/jackc/pgx/v5/pgxpool"
)

type BankImportHandler struct {
    pool *pgxpool.Pool
}

func NewBankImportHandler(pool *pgxpool.Pool) *BankImportHandler {
    return &BankImportHandler{pool: pool}
}

func (h *BankImportHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodPost {
        http.Error(w, "POST only", http.StatusMethodNotAllowed)
        return
    }
    var lines []struct {
        TransactionDate string  `json:"transaction_date"`
        Description     string  `json:"description"`
        Amount          float64 `json:"amount"`
    }
    if err := json.NewDecoder(r.Body).Decode(&lines); err != nil {
        http.Error(w, "invalid JSON", http.StatusBadRequest)
        return
    }
    bankAccountID, _ := strconv.Atoi(r.URL.Query().Get("account_id"))
    if bankAccountID == 0 {
        http.Error(w, "account_id required", http.StatusBadRequest)
        return
    }
    tx, _ := h.pool.Begin(r.Context())
    defer tx.Rollback(r.Context())
    for _, l := range lines {
        tx.Exec(r.Context(),
            "INSERT INTO finance.bank_statement_line (tenant_id, bank_statement_id, transaction_date, description, amount) VALUES (1, NULL, $1, $2, $3)",
            l.TransactionDate, l.Description, l.Amount)
    }
    tx.Commit(r.Context())
    w.WriteHeader(http.StatusCreated)
    json.NewEncoder(w).Encode(map[string]string{"status": "imported"})
}
