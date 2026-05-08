package core

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

type FinancialReportsHandler struct {
	pool *pgxpool.Pool
}

func NewFinancialReportsHandler(pool *pgxpool.Pool) *FinancialReportsHandler {
	return &FinancialReportsHandler{pool: pool}
}

// TrialBalance returns debit, credit, balance per account for a period
func (h *FinancialReportsHandler) TrialBalance(w http.ResponseWriter, r *http.Request) {
	tenantID, _ := strconv.Atoi(r.URL.Query().Get("tenant_id"))
	if tenantID == 0 {
		tenantID = 1
	}
	periodStart := r.URL.Query().Get("period_start")
	periodEnd := r.URL.Query().Get("period_end")
	currency := r.URL.Query().Get("currency")
	if currency == "" {
		currency = "USD"
	}

	rate := 1.0
	if currency != "USD" {
		h.pool.QueryRow(r.Context(),
			`SELECT COALESCE(exchange_rate, 1) FROM finance.currency WHERE code = $1`, currency).Scan(&rate)
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT a.code, a.name,
			COALESCE(SUM(jl.debit),0) as debit,
			COALESCE(SUM(jl.credit),0) as credit
		FROM finance.account a
		LEFT JOIN finance.journal_line jl ON a.id = jl.account_id
		LEFT JOIN finance.journal_entry je ON jl.journal_entry_id = je.id
		WHERE a.tenant_id = $1 AND je.status = 'posted'
			AND je.entry_date BETWEEN $2 AND $3
		GROUP BY a.id, a.code, a.name
		ORDER BY a.code`, tenantID, periodStart, periodEnd)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	var results []map[string]interface{}
	for rows.Next() {
		var code, name string
		var debit, credit float64
		rows.Scan(&code, &name, &debit, &credit)
		balance := (debit - credit) * rate
		results = append(results, map[string]interface{}{
			"account_code": code,
			"account_name": name,
			"debit":        debit * rate,
			"credit":       credit * rate,
			"balance":      balance,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}

// ProfitLoss returns income/expense balances for a period
func (h *FinancialReportsHandler) ProfitLoss(w http.ResponseWriter, r *http.Request) {
	tenantID, _ := strconv.Atoi(r.URL.Query().Get("tenant_id"))
	if tenantID == 0 {
		tenantID = 1
	}
	periodStart := r.URL.Query().Get("period_start")
	periodEnd := r.URL.Query().Get("period_end")
	currency := r.URL.Query().Get("currency")
	if currency == "" {
		currency = "USD"
	}

	rate := 1.0
	if currency != "USD" {
		h.pool.QueryRow(r.Context(),
			`SELECT COALESCE(exchange_rate, 1) FROM finance.currency WHERE code = $1`, currency).Scan(&rate)
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT a.code, a.name,
			COALESCE(SUM(jl.debit),0) - COALESCE(SUM(jl.credit),0) as balance
		FROM finance.account a
		LEFT JOIN finance.journal_line jl ON a.id = jl.account_id
		LEFT JOIN finance.journal_entry je ON jl.journal_entry_id = je.id
		WHERE a.tenant_id = $1 AND je.status = 'posted'
			AND a.account_type IN ('income', 'expense')
			AND je.entry_date BETWEEN $2 AND $3
		GROUP BY a.id, a.code, a.name
		ORDER BY a.code`, tenantID, periodStart, periodEnd)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	var results []map[string]interface{}
	for rows.Next() {
		var code, name string
		var balance float64
		rows.Scan(&code, &name, &balance)
		results = append(results, map[string]interface{}{
			"account_code": code,
			"account_name": name,
			"balance":      balance * rate,
		})
	}
	json.NewEncoder(w).Encode(results)
}

// BalanceSheet returns asset/liability/equity balances as of a date
func (h *FinancialReportsHandler) BalanceSheet(w http.ResponseWriter, r *http.Request) {
	tenantID, _ := strconv.Atoi(r.URL.Query().Get("tenant_id"))
	if tenantID == 0 {
		tenantID = 1
	}
	asOfDate := r.URL.Query().Get("as_of_date")
	currency := r.URL.Query().Get("currency")
	if currency == "" {
		currency = "USD"
	}

	rate := 1.0
	if currency != "USD" {
		h.pool.QueryRow(r.Context(),
			`SELECT COALESCE(exchange_rate, 1) FROM finance.currency WHERE code = $1`, currency).Scan(&rate)
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT a.code, a.name, a.account_type,
			COALESCE(SUM(jl.debit),0) - COALESCE(SUM(jl.credit),0) as balance
		FROM finance.account a
		LEFT JOIN finance.journal_line jl ON a.id = jl.account_id
		LEFT JOIN finance.journal_entry je ON jl.journal_entry_id = je.id
		WHERE a.tenant_id = $1 AND je.status = 'posted'
			AND a.account_type IN ('asset', 'liability', 'equity')
			AND je.entry_date <= $2
		GROUP BY a.id, a.code, a.name, a.account_type
		ORDER BY a.code`, tenantID, asOfDate)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	var results []map[string]interface{}
	for rows.Next() {
		var code, name, actType string
		var balance float64
		rows.Scan(&code, &name, &actType, &balance)
		results = append(results, map[string]interface{}{
			"account_code": code,
			"account_name": name,
			"account_type": actType,
			"balance":      balance * rate,
		})
	}
	json.NewEncoder(w).Encode(results)
}
