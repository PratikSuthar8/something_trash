package event

import (
    "context"
    "encoding/json"
    "log"
    "sync"
    "time"

    "github.com/jackc/pgx/v5"
    "github.com/jackc/pgx/v5/pgxpool"
    "github.com/nats-io/nats.go"
)

type Publisher struct {
    pool *pgxpool.Pool
    nc   *nats.Conn
}

func NewPublisher(pool *pgxpool.Pool, nc *nats.Conn) *Publisher {
    return &Publisher{pool: pool, nc: nc}
}

func (p *Publisher) Record(ctx context.Context, tx pgx.Tx, tenantID int, aggregateType, aggregateID, eventType string, payload map[string]interface{}) error {
    payloadJSON, err := json.Marshal(payload)
    if err != nil {
        return err
    }
    _, err = tx.Exec(ctx,
        "INSERT INTO core.outbox (tenant_id, aggregate_type, aggregate_id, event_type, payload) VALUES ($1,$2,$3,$4,$5)",
        tenantID, aggregateType, aggregateID, eventType, payloadJSON)
    return err
}

type Poller struct {
    pool   *pgxpool.Pool
    nc     *nats.Conn
    stopCh chan struct{}
    wg     sync.WaitGroup
}

func NewPoller(pool *pgxpool.Pool, nc *nats.Conn) *Poller {
    return &Poller{pool: pool, nc: nc, stopCh: make(chan struct{})}
}

func (p *Poller) Start() {
    p.wg.Add(1)
    go func() {
        defer p.wg.Done()
        defer func() {
            if r := recover(); r != nil {
                log.Printf("outbox poller recovered from panic: %v", r)
            }
        }()
        ticker := time.NewTicker(1 * time.Second)
        defer ticker.Stop()
        for {
            select {
            case <-p.stopCh:
                return
            case <-ticker.C:
                p.poll()
            }
        }
    }()
}

func (p *Poller) Stop() {
    close(p.stopCh)
    p.wg.Wait()
}

type outboxEntry struct {
    id            int64
    tenantID      int
    aggregateType string
    aggregateID   string
    eventType     string
    payload       []byte
}

func (p *Poller) poll() {
    defer func() {
        if r := recover(); r != nil {
            log.Printf("outbox poller recovered from panic: %v", r)
        }
    }()
    ctx := context.Background()

    rows, err := p.pool.Query(ctx,
        "SELECT id, tenant_id, aggregate_type, aggregate_id, event_type, payload FROM core.outbox WHERE sent_at IS NULL ORDER BY id LIMIT 100 FOR UPDATE SKIP LOCKED")
    if err != nil {
        log.Printf("outbox poller: query: %v", err)
        return
    }
    var entries []outboxEntry
    for rows.Next() {
        var e outboxEntry
        if err := rows.Scan(&e.id, &e.tenantID, &e.aggregateType, &e.aggregateID, &e.eventType, &e.payload); err != nil {
            log.Printf("outbox poller: scan: %v", err)
            rows.Close()
            return
        }
        entries = append(entries, e)
    }
    rows.Close()
    if len(entries) == 0 {
        return
    }

    for _, e := range entries {
        subject := "event." + e.eventType
        data, err := json.Marshal(map[string]interface{}{
            "tenant_id":      e.tenantID,
            "aggregate_type": e.aggregateType,
            "aggregate_id":   e.aggregateID,
            "event_type":     e.eventType,
            "payload":        string(e.payload),
        })
        if err != nil {
            log.Printf("outbox poller: marshal: %v", err)
            continue
        }

        // Retry up to 3 times with backoff
        var pubErr error
        for attempt := 1; attempt <= 3; attempt++ {
            pubErr = p.nc.Publish(subject, data)
            if pubErr == nil {
                break
            }
            time.Sleep(time.Duration(attempt) * 100 * time.Millisecond)
        }

        if pubErr != nil {
            // Move to DLQ
            log.Printf("outbox poller: publish failed after 3 attempts: %v", pubErr)
            _, dlqErr := p.pool.Exec(ctx, "INSERT INTO core.outbox_dlq (outbox_id, error) VALUES ($1, $2)", e.id, pubErr.Error())
            if dlqErr != nil {
                log.Printf("outbox poller: dlq insert: %v", dlqErr)
            }
            // Mark as sent so we don't retry forever
            if _, err := p.pool.Exec(ctx, "UPDATE core.outbox SET sent_at = now() WHERE id = $1", e.id); err != nil {
                log.Printf("outbox poller: update: %v", err)
            }
            continue
        }

        if _, err := p.pool.Exec(ctx, "UPDATE core.outbox SET sent_at = now() WHERE id = $1", e.id); err != nil {
            log.Printf("outbox poller: update: %v", err)
        }
    }
}
