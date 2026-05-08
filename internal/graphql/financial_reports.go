package graphql

import (
	"github.com/graphql-go/graphql"
	"github.com/innowebix/innowebix/internal/core"
)

type FinancialReportResolver struct {
	b *Builder
}

func (r *FinancialReportResolver) TrialBalance(params graphql.ResolveParams) (interface{}, error) {
	currencyCode, _ := params.Args["currency_code"].(string)
	periodStart, _ := params.Args["period_start"].(string)
	periodEnd, _ := params.Args["period_end"].(string)
	if currencyCode == "" {
		currencyCode = "USD"
	}
	tenantID, _ := core.ExtractTenantID(params.Context)
	if tenantID == 0 {
		tenantID = 1
	}

	rate := 1.0
	if currencyCode != "USD" {
		err := r.b.pool.QueryRow(params.Context,
			`SELECT rate FROM finance.exchange_rate
			 WHERE to_currency_id = (SELECT id FROM finance.currency WHERE code = $1)
			 AND valid_from <= $2
			 ORDER BY valid_from DESC LIMIT 1`,
			currencyCode, periodEnd).Scan(&rate)
		if err != nil {
			r.b.pool.QueryRow(params.Context,
				`SELECT exchange_rate FROM finance.currency WHERE code = $1`, currencyCode).Scan(&rate)
			if rate == 0 {
				rate = 1
			}
		}
	}

	query := `
		SELECT a.code, a.name, a.account_type,
			COALESCE(SUM(jl.debit),0) AS total_debit,
			COALESCE(SUM(jl.credit),0) AS total_credit
		FROM finance.account a
		LEFT JOIN finance.journal_line jl ON a.id = jl.account_id
		LEFT JOIN finance.journal_entry je ON jl.journal_entry_id = je.id
		WHERE a.tenant_id = $1
			AND je.status = 'posted'
			AND je.entry_date BETWEEN $2 AND $3
		GROUP BY a.id, a.code, a.name, a.account_type
		ORDER BY a.code
	`
	rows, err := r.b.pool.Query(params.Context, query, tenantID, periodStart, periodEnd)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []map[string]interface{}
	for rows.Next() {
		var code, name, actType string
		var debit, credit float64
		rows.Scan(&code, &name, &actType, &debit, &credit)
		balance := 0.0
		if actType == "asset" || actType == "expense" {
			balance = (debit - credit) * rate
		} else {
			balance = (credit - debit) * rate
		}
		results = append(results, map[string]interface{}{
			"account_code": code,
			"account_name": name,
			"debit":        debit * rate,
			"credit":       credit * rate,
			"balance":      balance,
		})
	}
	return results, nil
}

func (r *FinancialReportResolver) ProfitLoss(params graphql.ResolveParams) (interface{}, error) {
	currencyCode, _ := params.Args["currency_code"].(string)
	periodStart, _ := params.Args["period_start"].(string)
	periodEnd, _ := params.Args["period_end"].(string)
	if currencyCode == "" {
		currencyCode = "USD"
	}
	tenantID, _ := core.ExtractTenantID(params.Context)
	if tenantID == 0 {
		tenantID = 1
	}
	rate := 1.0
	if currencyCode != "USD" {
		err := r.b.pool.QueryRow(params.Context,
			`SELECT rate FROM finance.exchange_rate WHERE to_currency_id = (SELECT id FROM finance.currency WHERE code = $1) AND valid_from <= $2 ORDER BY valid_from DESC LIMIT 1`,
			currencyCode, periodEnd).Scan(&rate)
		if err != nil {
			r.b.pool.QueryRow(params.Context, `SELECT exchange_rate FROM finance.currency WHERE code = $1`, currencyCode).Scan(&rate)
			if rate == 0 {
				rate = 1
			}
		}
	}
	query := `
		SELECT a.code, a.name,
			COALESCE(SUM(jl.debit),0) - COALESCE(SUM(jl.credit),0) AS balance
		FROM finance.account a
		LEFT JOIN finance.journal_line jl ON a.id = jl.account_id
		LEFT JOIN finance.journal_entry je ON jl.journal_entry_id = je.id
		WHERE a.tenant_id = $1
			AND a.account_type IN ('income', 'expense')
			AND je.status = 'posted'
			AND je.entry_date BETWEEN $2 AND $3
		GROUP BY a.id, a.code, a.name
		ORDER BY a.code
	`
	rows, err := r.b.pool.Query(params.Context, query, tenantID, periodStart, periodEnd)
	if err != nil {
		return nil, err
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
	return results, nil
}

func (r *FinancialReportResolver) BalanceSheet(params graphql.ResolveParams) (interface{}, error) {
	currencyCode, _ := params.Args["currency_code"].(string)
	asOfDate, _ := params.Args["as_of_date"].(string)
	if currencyCode == "" {
		currencyCode = "USD"
	}
	tenantID, _ := core.ExtractTenantID(params.Context)
	if tenantID == 0 {
		tenantID = 1
	}
	rate := 1.0
	if currencyCode != "USD" {
		err := r.b.pool.QueryRow(params.Context,
			`SELECT rate FROM finance.exchange_rate WHERE to_currency_id = (SELECT id FROM finance.currency WHERE code = $1) AND valid_from <= $2 ORDER BY valid_from DESC LIMIT 1`,
			currencyCode, asOfDate).Scan(&rate)
		if err != nil {
			r.b.pool.QueryRow(params.Context, `SELECT exchange_rate FROM finance.currency WHERE code = $1`, currencyCode).Scan(&rate)
			if rate == 0 {
				rate = 1
			}
		}
	}
	query := `
		SELECT a.code, a.name, a.account_type,
			COALESCE(SUM(jl.debit),0) - COALESCE(SUM(jl.credit),0) AS balance
		FROM finance.account a
		LEFT JOIN finance.journal_line jl ON a.id = jl.account_id
		LEFT JOIN finance.journal_entry je ON jl.journal_entry_id = je.id
		WHERE a.tenant_id = $1
			AND a.account_type IN ('asset', 'liability', 'equity')
			AND je.status = 'posted'
			AND je.entry_date <= $2
		GROUP BY a.id, a.code, a.name, a.account_type
		ORDER BY a.code
	`
	rows, err := r.b.pool.Query(params.Context, query, tenantID, asOfDate)
	if err != nil {
		return nil, err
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
	return results, nil
}
