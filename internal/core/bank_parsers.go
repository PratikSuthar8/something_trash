package core

import (
    "bufio"
    "fmt"
    "net/http"
    "strconv"
    "strings"
    "time"
    "github.com/jackc/pgx/v5/pgxpool"
)

type BankStatementImportHandler struct {
    pool *pgxpool.Pool
}

func NewBankStatementImportHandler(pool *pgxpool.Pool) *BankStatementImportHandler {
    return &BankStatementImportHandler{pool: pool}
}

func (h *BankStatementImportHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodPost {
        http.Error(w, "POST only", http.StatusMethodNotAllowed)
        return
    }
    accountID := r.URL.Query().Get("account_id")
    if accountID == "" {
        http.Error(w, "account_id required", http.StatusBadRequest)
        return
    }
    format := r.URL.Query().Get("format") // mt940 or camt053
    scanner := bufio.NewScanner(r.Body)
    var lines []map[string]interface{}
    if format == "mt940" {
        lines = parseMT940(scanner)
    } else {
        lines = parseCAMT053(scanner)
    }
    // Insert lines into bank_statement_line (requires an existing bank_statement header)
    // For simplicity, we create a header automatically
    var statementID int
    h.pool.QueryRow(r.Context(),
        "INSERT INTO finance.bank_statement (tenant_id, bank_account_id, statement_date, status) VALUES (1, $1, CURRENT_DATE, 'draft') RETURNING id",
        accountID).Scan(&statementID)
    tx, _ := h.pool.Begin(r.Context())
    defer tx.Rollback(r.Context())
    for _, l := range lines {
        tx.Exec(r.Context(),
            "INSERT INTO finance.bank_statement_line (tenant_id, bank_statement_id, transaction_date, description, amount) VALUES (1, $1, $2, $3, $4)",
            statementID, l["date"], l["description"], l["amount"])
    }
    tx.Commit(r.Context())
    w.WriteHeader(http.StatusCreated)
    fmt.Fprintf(w, `{"status":"imported","lines":%d}`, len(lines))
}

func parseMT940(scanner *bufio.Scanner) []map[string]interface{} {
    var lines []map[string]interface{}
    for scanner.Scan() {
        text := scanner.Text()
        if strings.HasPrefix(text, ":61:") {
            // simplified MT940 parser: extract date and amount
            parts := strings.Fields(text)
            if len(parts) >= 3 {
                dateStr := parts[1][:6] // YYMMDD
                amountStr := strings.ReplaceAll(parts[2], ",", ".")
                amount, _ := strconv.ParseFloat(amountStr, 64)
                t, _ := time.Parse("060102", dateStr)
                lines = append(lines, map[string]interface{}{
                    "date": t.Format("2006-01-02"),
                    "description": strings.Join(parts[3:], " "),
                    "amount": amount,
                })
            }
        }
    }
    return lines
}

func parseCAMT053(scanner *bufio.Scanner) []map[string]interface{} {
    // Stub parser – real implementation would parse XML
    var lines []map[string]interface{}
    lines = append(lines, map[string]interface{}{
        "date": time.Now().Format("2006-01-02"),
        "description": "CAMT.053 import stub",
        "amount": 0.0,
    })
    return lines
}
