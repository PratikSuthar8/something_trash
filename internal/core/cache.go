package core

import (
    "context"
    "log"
    "sync"
    "time"

    "github.com/jackc/pgx/v5/pgxpool"
)

type MetadataCache struct {
    mu    sync.RWMutex
    graph *MetadataGraph
    pool  *pgxpool.Pool
}

func NewMetadataCache(pool *pgxpool.Pool) *MetadataCache {
    return &MetadataCache{pool: pool}
}

func (c *MetadataCache) Load(ctx context.Context) error {
    loader := NewLoader(c.pool)
    g, err := loader.LoadMetadataGraph(ctx)
    if err != nil {
        return err
    }
    c.mu.Lock()
    c.graph = g
    c.mu.Unlock()
    return nil
}

func (c *MetadataCache) Get() *MetadataGraph {
    c.mu.RLock()
    defer c.mu.RUnlock()
    return c.graph
}

func (c *MetadataCache) Watch(ctx context.Context) {
    var lastEpoch int64
    for {
        select {
        case <-ctx.Done():
            return
        case <-time.After(2 * time.Second):
            var epoch int64
            err := c.pool.QueryRow(ctx, "SELECT epoch FROM core.metadata_version WHERE id = 1").Scan(&epoch)
            if err != nil {
                log.Printf("metadata watcher: query failed (retrying): %v", err)
                continue
            }
            if epoch != lastEpoch {
                log.Printf("metadata version changed %d -> %d, reloading...", lastEpoch, epoch)
                if err := c.Load(ctx); err != nil {
                    log.Printf("metadata reload failed: %v", err)
                } else {
                    lastEpoch = epoch
                }
            }
        }
    }
}
