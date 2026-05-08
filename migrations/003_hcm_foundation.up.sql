-- Module registration
INSERT INTO core.module (name, version, dependencies, features)
VALUES ('hcm', '0.1.0', '{}', '{}')
ON CONFLICT (name) DO NOTHING;

-- Employee table
CREATE TABLE IF NOT EXISTS hcm.employee (
    id SERIAL PRIMARY KEY,
    tenant_id INTEGER NOT NULL,
    first_name TEXT NOT NULL,
    last_name TEXT NOT NULL,
    email TEXT NOT NULL,
    phone TEXT,
    date_of_birth DATE,
    gender TEXT DEFAULT 'other',
    marital_status TEXT DEFAULT 'single',
    nationality TEXT,
    identification_number TEXT,
    address_line1 TEXT,
    address_line2 TEXT,
    city TEXT,
    state TEXT,
    postal_code TEXT,
    country TEXT,
    avatar_url TEXT,
    user_id INTEGER REFERENCES core._user(id),
    manager_id INTEGER REFERENCES hcm.employee(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Department
CREATE TABLE IF NOT EXISTS hcm.department (
    id SERIAL PRIMARY KEY,
    tenant_id INTEGER NOT NULL,
    name TEXT NOT NULL,
    code TEXT,
    parent_id INTEGER REFERENCES hcm.department(id),
    manager_id INTEGER REFERENCES hcm.employee(id),
    description TEXT,
    active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Job
CREATE TABLE IF NOT EXISTS hcm.job (
    id SERIAL PRIMARY KEY,
    tenant_id INTEGER NOT NULL,
    name TEXT NOT NULL,
    code TEXT,
    department_id INTEGER REFERENCES hcm.department(id),
    description TEXT,
    active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Position
CREATE TABLE IF NOT EXISTS hcm.position (
    id SERIAL PRIMARY KEY,
    tenant_id INTEGER NOT NULL,
    name TEXT NOT NULL,
    job_id INTEGER REFERENCES hcm.job(id),
    department_id INTEGER REFERENCES hcm.department(id),
    parent_id INTEGER REFERENCES hcm.position(id),
    active BOOLEAN NOT NULL DEFAULT true,
    planned_headcount INTEGER DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Employment contract (versioned)
CREATE TABLE IF NOT EXISTS hcm.contract (
    id SERIAL PRIMARY KEY,
    tenant_id INTEGER NOT NULL,
    employee_id INTEGER NOT NULL REFERENCES hcm.employee(id),
    position_id INTEGER REFERENCES hcm.position(id),
    department_id INTEGER REFERENCES hcm.department(id),
    job_id INTEGER REFERENCES hcm.job(id),
    contract_type TEXT NOT NULL DEFAULT 'permanent',
    start_date DATE NOT NULL,
    end_date DATE,
    probation_end_date DATE,
    salary NUMERIC(12,2),
    salary_currency TEXT DEFAULT 'USD',
    working_hours_per_week NUMERIC(4,1) DEFAULT 40,
    status TEXT NOT NULL DEFAULT 'draft',
    termination_date DATE,
    termination_reason TEXT,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Unique index for active contract per employee
CREATE UNIQUE INDEX IF NOT EXISTS idx_active_contract_per_employee
    ON hcm.contract (employee_id)
    WHERE status = 'active';
