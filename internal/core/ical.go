package core

import (
    "fmt"
    "net/http"
    "strconv"
    "time"
    "github.com/jackc/pgx/v5/pgxpool"
)

type ICalHandler struct {
    pool *pgxpool.Pool
}

func NewICalHandler(pool *pgxpool.Pool) *ICalHandler {
    return &ICalHandler{pool: pool}
}

func (h *ICalHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    managerIDStr := r.URL.Query().Get("manager_id")
    if managerIDStr == "" {
        http.Error(w, "manager_id required", http.StatusBadRequest)
        return
    }
    managerID, err := strconv.Atoi(managerIDStr)
    if err != nil {
        http.Error(w, "invalid manager_id", http.StatusBadRequest)
        return
    }

    rows, err := h.pool.Query(r.Context(),
        `SELECT lr.id, e.first_name||' '||e.last_name AS emp_name, lr.start_date, lr.end_date, lr.status
         FROM hcm.leave_request lr
         JOIN hcm.employee e ON lr.employee_id = e.id
         WHERE e.manager_id = $1 AND lr.status IN ('approved','submitted')
         ORDER BY lr.start_date`, managerID)
    if err != nil {
        http.Error(w, "query failed", http.StatusInternalServerError)
        return
    }
    defer rows.Close()

    w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
    w.Header().Set("Content-Disposition", "inline; filename=team_absences.ics")
    w.Header().Set("Cache-Control", "private, max-age=3600")
    w.Header().Set("ETag", fmt.Sprintf("\"%d\"", time.Now().Unix()))

    fmt.Fprintln(w, "BEGIN:VCALENDAR")
    fmt.Fprintln(w, "VERSION:2.0")
    fmt.Fprintln(w, "PRODID:-//InnoWebix//Team Absences//EN")

    for rows.Next() {
        var id int
        var empName, status string
        var startTime, endTime time.Time
        if err := rows.Scan(&id, &empName, &startTime, &endTime, &status); err != nil {
            continue
        }
        fmt.Fprintln(w, "BEGIN:VEVENT")
        fmt.Fprintf(w, "UID:leave-%d@innowebix\n", id)
        fmt.Fprintf(w, "DTSTART:%s\n", startTime.Format("20060102"))
        fmt.Fprintf(w, "DTEND:%s\n", endTime.Add(24*time.Hour).Format("20060102"))
        fmt.Fprintf(w, "SUMMARY:%s - %s\n", empName, status)
        fmt.Fprintln(w, "END:VEVENT")
    }
    fmt.Fprintln(w, "END:VCALENDAR")
}
