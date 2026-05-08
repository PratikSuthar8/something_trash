-- InnoWebix Core Metadata Schema v1.0

CREATE SCHEMA IF NOT EXISTS core;

-- Modules registered in the system
CREATE TABLE IF NOT EXISTS core.module (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    version TEXT NOT NULL DEFAULT '0.1.0',
    enabled BOOLEAN NOT NULL DEFAULT true,
    dependencies TEXT[] NOT NULL DEFAULT '{}',
    features TEXT[] NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Entity definitions (business objects)
CREATE TABLE IF NOT EXISTS core.entity_definition (
    id SERIAL PRIMARY KEY,
    module_id INTEGER NOT NULL REFERENCES core.module(id),
    name TEXT NOT NULL UNIQUE,
    table_name TEXT NOT NULL UNIQUE,
    auditable BOOLEAN NOT NULL DEFAULT true,
    scope TEXT NOT NULL DEFAULT 'system' CHECK (scope IN ('system','tenant')),
    tenant_id INTEGER,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Fields belonging to an entity
DROP TABLE IF EXISTS core.entity_field;
CREATE TABLE core.entity_field (
    id SERIAL PRIMARY KEY,
    entity_id INTEGER NOT NULL REFERENCES core.entity_definition(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    data_type TEXT NOT NULL DEFAULT 'text',
    is_required BOOLEAN NOT NULL DEFAULT false,
    is_unique BOOLEAN NOT NULL DEFAULT false,
    default_value TEXT,
    reference_entity TEXT,
    validation_rules JSONB DEFAULT '{}',
    scope TEXT NOT NULL DEFAULT 'system' CHECK (scope IN ('system','tenant')),
    tenant_id INTEGER,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Enforce uniqueness: only one system field per entity name, and one tenant field per entity name/tenant
CREATE UNIQUE INDEX idx_entity_field_system
    ON core.entity_field (entity_id, name) WHERE scope = 'system' AND tenant_id IS NULL;
CREATE UNIQUE INDEX idx_entity_field_tenant
    ON core.entity_field (entity_id, name, tenant_id) WHERE scope = 'tenant';

-- Hook scripts (Python code)
CREATE TABLE IF NOT EXISTS core.hook_script (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    module_id INTEGER NOT NULL REFERENCES core.module(id),
    event_type TEXT NOT NULL,
    trigger_entity TEXT NOT NULL,
    hook_type TEXT NOT NULL DEFAULT 'sync' CHECK (hook_type IN ('sync','async')),
    script_body TEXT NOT NULL,
    signature TEXT,
    scope TEXT NOT NULL DEFAULT 'system' CHECK (scope IN ('system','tenant')),
    tenant_id INTEGER,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ABAC policies
CREATE TABLE IF NOT EXISTS core.policy (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    module_id INTEGER NOT NULL REFERENCES core.module(id),
    definition JSONB NOT NULL,
    scope TEXT NOT NULL DEFAULT 'system' CHECK (scope IN ('system','tenant')),
    tenant_id INTEGER,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Views (form/list definitions)
CREATE TABLE IF NOT EXISTS core.view_definition (
    id SERIAL PRIMARY KEY,
    entity_id INTEGER NOT NULL REFERENCES core.entity_definition(id) ON DELETE CASCADE,
    type TEXT NOT NULL DEFAULT 'form' CHECK (type IN ('form','list','kanban')),
    layout JSONB NOT NULL DEFAULT '{}',
    scope TEXT NOT NULL DEFAULT 'system' CHECK (scope IN ('system','tenant')),
    tenant_id INTEGER,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Performance indexes
CREATE INDEX IF NOT EXISTS idx_entity_field_entity ON core.entity_field(entity_id);
CREATE INDEX IF NOT EXISTS idx_hook_script_module ON core.hook_script(module_id);
CREATE INDEX IF NOT EXISTS idx_policy_module ON core.policy(module_id);
