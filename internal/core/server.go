package core

import (
    "fmt"
    "net/http"
)

func (c *MetadataCache) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    graph := c.Get()
    if graph == nil {
        http.Error(w, "metadata not loaded", http.StatusServiceUnavailable)
        return
    }
    w.Header().Set("Content-Type", "text/plain")
    fmt.Fprintf(w, "Entities: %d\n", len(graph.Entities))
    for name, entity := range graph.Entities {
        fmt.Fprintf(w, "  - %s (%s) [%d fields]\n", name, entity.TableName, len(entity.Fields))
    }
    fmt.Fprintf(w, "Hooks: %d\n", len(graph.Hooks))
    fmt.Fprintf(w, "Policies: %d\n", len(graph.Policies))
}
