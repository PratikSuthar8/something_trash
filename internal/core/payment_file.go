package core

import (
    "fmt"
    "net/http"
    "strings"
    "time"
    "github.com/jackc/pgx/v5/pgxpool"
)

type PaymentFileHandler struct {
    pool *pgxpool.Pool
}

func NewPaymentFileHandler(pool *pgxpool.Pool) *PaymentFileHandler {
    return &PaymentFileHandler{pool: pool}
}

func (h *PaymentFileHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    format := r.URL.Query().Get("format")
    if format == "" {
        format = "csv"
    }
    rows, err := h.pool.Query(r.Context(),
        "SELECT v.name, vp.amount, vp.payment_date, vp.reference FROM finance.vendor_payment vp JOIN finance.vendor v ON vp.vendor_id = v.id WHERE vp.tenant_id = 1 ORDER BY vp.payment_date")
    if err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }
    defer rows.Close()
    if format == "sepa" {
        w.Header().Set("Content-Type", "application/xml; charset=utf-8")
        w.Header().Set("Content-Disposition", "attachment; filename=payments.xml")
        w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><Document xmlns="urn:iso:std:iso:20022:tech:xsd:pain.001.001.03"><CstmrCdtTrfInitn><GrpHdr><MsgId>MSG`))
        w.Write([]byte(time.Now().Format("20060102150405")))
        w.Write([]byte(`</MsgId><CreDtTm>`))
        w.Write([]byte(time.Now().Format(time.RFC3339)))
        w.Write([]byte(`</CreDtTm><NbOfTxs>`))
        count := 0
        var xmlLines strings.Builder
        for rows.Next() {
            var name, ref string
            var amt float64
            var dt string
            rows.Scan(&name, &amt, &dt, &ref)
            xmlLines.WriteString(fmt.Sprintf(`<PmtInf><PmtInfId>%s</PmtInfId><PmtMtd>TRF</PmtMtd><NbOfTxs>1</NbOfTxs><CtrlSum>%.2f</CtrlSum><PmtTpInf><SvcLvl><Cd>SEPA</Cd></SvcLvl></PmtTpInf><ReqdExctnDt>%s</ReqdExctnDt><Dbtr><Nm>InnoWebix</Nm></Dbtr><CdtTrfTxInf><PmtId><EndToEndId>%s</EndToEndId></PmtId><Amt><InstdAmt Ccy="EUR">%.2f</InstdAmt></Amt><Cdtr><Nm>%s</Nm></Cdtr></CdtTrfTxInf></PmtInf>`,
                ref, amt, dt, ref, amt, name))
            count++
        }
        w.Write([]byte(fmt.Sprintf(`</NbOfTxs>%d</NbOfTxs><CtrlSum>0</CtrlSum></GrpHdr>`, count)))
        w.Write([]byte(xmlLines.String()))
        w.Write([]byte(`</CstmrCdtTrfInitn></Document>`))
    } else {
        // CSV fallback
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
}
