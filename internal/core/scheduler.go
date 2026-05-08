package core

import (
    "context"
    "log"
    "time"
    "github.com/jackc/pgx/v5/pgxpool"
)

func StartScheduler(pool *pgxpool.Pool) {
    go func() {
        for {
            now := time.Now()
            nextMidnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
            time.Sleep(time.Until(nextMidnight))
            _, err := pool.Exec(context.Background(),
                "INSERT INTO core.scheduled_task (tenant_id, task_type, task_name) VALUES (1, 'accrual', 'Auto‑accrual')")
            if err != nil {
                log.Printf("scheduler: accrual task insert failed: %v", err)
            }
            if now.Month() == time.December && now.Day() == 31 {
                _, err = pool.Exec(context.Background(),
                    "INSERT INTO core.scheduled_task (tenant_id, task_type, task_name) VALUES (1, 'carryover', 'Auto‑carryover')")
                if err != nil {
                    log.Printf("scheduler: carryover task insert failed: %v", err)
                }
            }
        }
    }()
    log.Println("Scheduler started (midnight trigger)")
}
