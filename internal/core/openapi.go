package core

import (
    "encoding/json"
    "net/http"
)

type OpenAPIHandler struct {
    cache *MetadataCache
}

func NewOpenAPIHandler(cache *MetadataCache) *OpenAPIHandler {
    return &OpenAPIHandler{cache: cache}
}

func (h *OpenAPIHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    graph := h.cache.Get()
    if graph == nil {
        http.Error(w, `{"error":"metadata not loaded"}`, http.StatusServiceUnavailable)
        return
    }
    paths := make(map[string]interface{})
    for _, entity := range graph.Entities {
        paths["/"+entity.Name] = map[string]interface{}{
            "get": map[string]interface{}{
                "summary":     "List " + entity.Name,
                "operationId": entity.Name + "_list",
                "parameters": []map[string]interface{}{
                    {"name": "limit", "in": "query", "schema": map[string]string{"type": "integer"}},
                    {"name": "offset", "in": "query", "schema": map[string]string{"type": "integer"}},
                },
            },
        }
    }
    spec := map[string]interface{}{
        "openapi": "3.0.3",
        "info": map[string]string{
            "title":   "InnoWebix Business Suite API",
            "version": "1.0.0",
        },
        "servers": []map[string]string{{"url": "http://localhost:8080"}},
        "paths":   paths,
    }
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(spec)
}
