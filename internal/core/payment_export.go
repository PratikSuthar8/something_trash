package core

import (
    "fmt"
    "net/http"
    "github.com/jackc/pgx/v5/pgxpool"
)

type PaymentExportHandler struct {
    pool *pgxpool.Pool
}

func NewPaymentExportHandler(pool *pgxpool.Pool) *PaymentExportHandler {
    return &PaymentExportHandler{pool: pool}
}

func (h *PaymentExportHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    rows, err := h.pool.Query(r.Context(),
        "SELECT v.name, vp.amount, vp.payment_date, vp.reference FROM finance.vendor_payment vp JOIN finance.vendor v ON vp.vendor_id = v.id WHERE vp.tenant_id = 1 AND vp.reference IS NOT NULL")
    if err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }
    defer rows.Close()
    w.Header().Set("Content-Type", "text/csv")
    w.Header().Set("Content-Disposition", "attachment; filename=payments.csv")
    w.Write([]byte("Vendor,Amount,Date,Reference\n"))
    for rows.Next() {
        var name, ref string
        var amt float64
        var dt string
        rows.Scan(&name, &amt, &dt, &ref)
        w.Write([]byte(fmt.Sprintf("%s,%.2f,%s,%s\n", name, amt, dt, ref)))
    }
}
