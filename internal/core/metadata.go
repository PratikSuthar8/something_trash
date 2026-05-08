package core

import "time"

type Entity struct {
    ID              int
    ModuleID        int
    Name            string
    TableName       string
    Auditable       bool
    IsTenantScoped  bool
    Fields          []Field
}

type Field struct {
    IsSensitive bool
    IsEncrypted bool
    ID               int
    EntityID         int
    Name             string
    DataType         string
    IsRequired       bool
    IsUnique         bool
    DefaultValue     string
    ReferenceEntity  string
    ValidationRules  map[string]interface{}
}

type Hook struct {
    ID            int
    Name          string
    ModuleID      int
    EventType     string
    TriggerEntity string
    HookType      string
    ScriptBody    string
    Signature     string
    Version       int
}

type Policy struct {
    ID         int
    Name       string
    ModuleID   int
    Definition map[string]interface{}
}

type MetadataGraph struct {
    Entities map[string]*Entity
    Hooks    []*Hook
    Policies []*Policy
    LoadedAt time.Time
}
