package core

import (
	"encoding/json"
	"net/http"
)

func (c *MetadataCache) ServeIntrospect(w http.ResponseWriter, r *http.Request) {
	graph := c.Get()
	if graph == nil {
		http.Error(w, `{"error":"metadata not loaded"}`, http.StatusServiceUnavailable)
		return
	}
	resp := make(map[string]interface{})
	entities := []map[string]interface{}{}
	for _, entity := range graph.Entities {
		e := map[string]interface{}{
			"name":             entity.Name,
			"table_name":       entity.TableName,
			"fields":           []map[string]interface{}{},
			"is_tenant_scoped": entity.IsTenantScoped,
		}
		for _, field := range entity.Fields {
			e["fields"] = append(e["fields"].([]map[string]interface{}), map[string]interface{}{
				"name":        field.Name,
				"data_type":   field.DataType,
				"is_required": field.IsRequired,
			})
		}
		entities = append(entities, e)
	}
	resp["entities"] = entities
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}
