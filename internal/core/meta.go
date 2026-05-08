package core

import (
	"encoding/json"
	"net/http"
	"strings"
)

func (c *MetadataCache) ServeMeta(w http.ResponseWriter, r *http.Request) {
	entityName := strings.TrimPrefix(r.URL.Path, "/api/meta/")
	if entityName == "" {
		http.Error(w, "entity name required", http.StatusBadRequest)
		return
	}
	graph := c.Get()
	if graph == nil {
		http.Error(w, `{"error":"metadata not loaded"}`, http.StatusServiceUnavailable)
		return
	}
	entity, ok := graph.Entities[entityName]
	if !ok {
		http.Error(w, `{"error":"entity not found"}`, http.StatusNotFound)
		return
	}
	fields := []map[string]interface{}{}
	for _, f := range entity.Fields {
		fields = append(fields, map[string]interface{}{
			"name":        f.Name,
			"data_type":   f.DataType,
			"is_required": f.IsRequired,
		})
	}
	resp := map[string]interface{}{
		"name":   entity.Name,
		"fields": fields,
		"is_tenant_scoped": entity.IsTenantScoped,
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}
