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
    is_tenant_scoped BOOLEAN NOT NULL DEFAULT false,
    scope TEXT NOT NULL DEFAULT 'system' CHECK (scope IN ('system','tenant')),
    tenant_id INTEGER,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Fields belonging to an entity
CREATE TABLE IF NOT EXISTS core.entity_field (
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
CREATE UNIQUE INDEX IF NOT EXISTS idx_entity_field_system ON core.entity_field (entity_id, name) WHERE scope = 'system' AND tenant_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_entity_field_tenant ON core.entity_field (entity_id, name, tenant_id) WHERE scope = 'tenant';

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

-- Metadata versioning
CREATE TABLE IF NOT EXISTS core.metadata_version (
    id INTEGER PRIMARY KEY DEFAULT 1,
    epoch BIGINT NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO core.metadata_version (id, epoch) VALUES (1, 1) ON CONFLICT DO NOTHING;

-- Auth tables
CREATE TABLE IF NOT EXISTS core._user (
    id SERIAL PRIMARY KEY,
    tenant_id INTEGER NOT NULL,
    name TEXT NOT NULL,
    department TEXT,
    password_hash TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS core.role (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    tenant_id INTEGER
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_role_name_system ON core.role (name) WHERE tenant_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_role_name_tenant ON core.role (name, tenant_id) WHERE tenant_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS core.user_role (
    user_id INTEGER NOT NULL REFERENCES core._user(id) ON DELETE CASCADE,
    role_id INTEGER NOT NULL REFERENCES core.role(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, role_id)
);

CREATE TABLE IF NOT EXISTS core.role_policy (
    role_id INTEGER NOT NULL REFERENCES core.role(id) ON DELETE CASCADE,
    policy_id INTEGER NOT NULL REFERENCES core.policy(id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, policy_id)
);

-- Seed data
INSERT INTO core.module (name, version) VALUES ('core', '0.1.0') ON CONFLICT (name) DO NOTHING;

INSERT INTO core.entity_definition (module_id, name, table_name, auditable, is_tenant_scoped)
SELECT id, 'module', 'core.module', true, false FROM core.module WHERE name = 'core'
ON CONFLICT (name) DO NOTHING;
-- (Seed other entities and fields as previously done, truncated for brevity)
