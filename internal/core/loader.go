package core

import (
    "context"
    "encoding/json"
    "fmt"
    "time"

    "github.com/jackc/pgx/v5/pgxpool"
)

type Loader struct {
    pool *pgxpool.Pool
}

func NewLoader(pool *pgxpool.Pool) *Loader {
    return &Loader{pool: pool}
}

func (l *Loader) LoadMetadataGraph(ctx context.Context) (*MetadataGraph, error) {
    graph := &MetadataGraph{
        Entities: make(map[string]*Entity),
        LoadedAt: time.Now(),
    }

    // Load entities
    entityRows, err := l.pool.Query(ctx, `
        SELECT id, module_id, name, table_name, auditable, COALESCE(is_tenant_scoped, false)
        FROM core.entity_definition
        WHERE scope = 'system'
    `)
    if err != nil {
        return nil, fmt.Errorf("loading entities: %w", err)
    }
    defer entityRows.Close()

    entityMap := make(map[int]*Entity)
    for entityRows.Next() {
        var e Entity
        if err := entityRows.Scan(&e.ID, &e.ModuleID, &e.Name, &e.TableName,
            &e.Auditable, &e.IsTenantScoped); err != nil {
            return nil, err
        }
        e.Fields = []Field{}
        entityMap[e.ID] = &e
        graph.Entities[e.Name] = &e
    }

    // Load fields (includes is_sensitive column)
    fieldRows, err := l.pool.Query(ctx, `
        SELECT id, entity_id, name, data_type, is_required, is_unique,
               COALESCE(default_value,''), COALESCE(reference_entity,''),
               COALESCE(is_sensitive,false), COALESCE(is_encrypted,false), validation_rules
        FROM core.entity_field
        WHERE scope = 'system'
    `)
    if err != nil {
        return nil, fmt.Errorf("loading fields: %w", err)
    }
    defer fieldRows.Close()
    for fieldRows.Next() {
        var f Field
        var rules []byte
        if err := fieldRows.Scan(&f.ID, &f.EntityID, &f.Name, &f.DataType,
            &f.IsRequired, &f.IsUnique, &f.DefaultValue, &f.ReferenceEntity,
            &f.IsSensitive, &f.IsEncrypted, &rules); err != nil {
            return nil, err
        }
        if len(rules) > 0 {
            json.Unmarshal(rules, &f.ValidationRules)
        }
        if entity, ok := entityMap[f.EntityID]; ok {
            entity.Fields = append(entity.Fields, f)
        }
    }

    // Load hooks
    hookRows, err := l.pool.Query(ctx, `
        SELECT id, name, module_id, event_type, trigger_entity, hook_type, script_body, COALESCE(signature,''), version
        FROM core.hook_script
        WHERE scope = 'system'
    `)
    if err != nil {
        return nil, fmt.Errorf("loading hooks: %w", err)
    }
    defer hookRows.Close()
    for hookRows.Next() {
        var h Hook
        if err := hookRows.Scan(&h.ID, &h.Name, &h.ModuleID, &h.EventType,
            &h.TriggerEntity, &h.HookType, &h.ScriptBody, &h.Signature, &h.Version); err != nil {
            return nil, err
        }
        graph.Hooks = append(graph.Hooks, &h)
    }

    // Load policies
    policyRows, err := l.pool.Query(ctx, `
        SELECT id, name, module_id, definition
        FROM core.policy
        WHERE scope = 'system'
    `)
    if err != nil {
        return nil, fmt.Errorf("loading policies: %w", err)
    }
    defer policyRows.Close()
    for policyRows.Next() {
        var p Policy
        var def []byte
        if err := policyRows.Scan(&p.ID, &p.Name, &p.ModuleID, &def); err != nil {
            return nil, err
        }
        json.Unmarshal(def, &p.Definition)
        graph.Policies = append(graph.Policies, &p)
    }

    return graph, nil
}
