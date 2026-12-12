-- Atom Studio v1.0 initial schema for an empty UTF8 PostgreSQL database.
-- Apply via the versioned migration on startup. UUIDs are supplied by server or client.
BEGIN;

CREATE TABLE visitors (
    id          uuid PRIMARY KEY,
    token_hash  text NOT NULL UNIQUE CHECK (token_hash ~ '^[0-9a-f]{64}$'),
    created_at  timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz NOT NULL,
    CONSTRAINT visitors_expiry CHECK (expires_at > created_at)
);

CREATE TABLE projects (
    id                uuid PRIMARY KEY,
    visitor_id        uuid NOT NULL REFERENCES visitors(id) ON DELETE CASCADE,
    create_request_id uuid NOT NULL,
    name              varchar(60) NOT NULL CHECK (name ~ '[^[:space:]]'),
    current_version   integer CHECK (current_version >= 1),
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT projects_create_once UNIQUE (visitor_id, create_request_id),
    CONSTRAINT projects_time_order CHECK (updated_at >= created_at)
);

CREATE INDEX projects_recent ON projects (visitor_id, updated_at DESC, id DESC);

CREATE TABLE versions (
    project_id    uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    number        integer NOT NULL CHECK (number >= 1),
    request_id    uuid NOT NULL,
    parent_number integer,
    restored_from integer,
    summary       varchar(240) NOT NULL CHECK (summary ~ '[^[:space:]]'),
    html          text NOT NULL CHECK (
        octet_length(html) BETWEEN 1 AND 49152 AND html ~ '[^[:space:]]'
    ),
    content_hash  text NOT NULL CHECK (
        content_hash = encode(sha256(convert_to(html, 'UTF8')), 'hex')
    ),
    created_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, number),
    CONSTRAINT versions_write_once UNIQUE (project_id, request_id),
    -- 为 runs 复合外键显式声明目标键，消除版本号与写请求 ID 错配。
    CONSTRAINT versions_result_key UNIQUE (project_id, number, request_id),
    CONSTRAINT versions_parent_shape CHECK (
        (number = 1 AND parent_number IS NULL)
        OR (number > 1 AND parent_number IS NOT NULL AND parent_number = number - 1)
    ),
    CONSTRAINT versions_restore_shape CHECK (
        restored_from IS NULL
        OR (number >= 3 AND restored_from BETWEEN 1 AND number - 2)
    ),
    FOREIGN KEY (project_id, parent_number) REFERENCES versions(project_id, number),
    FOREIGN KEY (project_id, restored_from) REFERENCES versions(project_id, number)
);

-- 首版前使用 NULL，避免引用一个并不存在的第 0 版。
ALTER TABLE projects ADD CONSTRAINT projects_head_fk
    FOREIGN KEY (id, current_version) REFERENCES versions(project_id, number);

CREATE TABLE runs (
    id             uuid PRIMARY KEY,
    project_id     uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    request_id     uuid NOT NULL,
    base_version   integer CHECK (base_version >= 1),
    prompt         varchar(2000) NOT NULL CHECK (prompt ~ '[^[:space:]]'),
    status         text NOT NULL DEFAULT 'accepted' CHECK (status IN (
        'accepted', 'planning', 'generating', 'checking', 'saved',
        'needs_input', 'unsupported', 'failed', 'interrupted'
    )),
    brief          jsonb,
    error_code     text CHECK (error_code IN (
        'MODEL_AUTH', 'MODEL_BALANCE', 'MODEL_RATE_LIMIT', 'MODEL_TIMEOUT',
        'MODEL_UNAVAILABLE', 'MODEL_EMPTY', 'MODEL_TRUNCATED', 'MODEL_INVALID',
        'INVALID_ARTIFACT', 'SAVE_FAILED', 'STALE_BASE', 'RUN_EXPIRED', 'INTERNAL'
    )),
    result_version integer,
    model          text NOT NULL DEFAULT 'deepseek-flash' CHECK (model = 'deepseek-flash'),
    model_calls    smallint NOT NULL DEFAULT 0 CHECK (model_calls BETWEEN 0 AND 2),
    input_tokens   integer CHECK (input_tokens >= 0),
    output_tokens  integer CHECK (output_tokens >= 0),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    finished_at    timestamptz,
    CONSTRAINT runs_submit_once UNIQUE (project_id, request_id),
    FOREIGN KEY (project_id, base_version) REFERENCES versions(project_id, number),
    FOREIGN KEY (project_id, result_version, request_id)
        REFERENCES versions(project_id, number, request_id),
    CONSTRAINT runs_clock CHECK (
        updated_at >= created_at AND (finished_at IS NULL OR finished_at = updated_at)
    ),
    CONSTRAINT runs_terminal CHECK (
        (finished_at IS NOT NULL) =
        (status IN ('saved', 'needs_input', 'unsupported', 'failed', 'interrupted'))
    ),
    CONSTRAINT runs_result CHECK (
        ((result_version IS NOT NULL) = (status = 'saved'))
        AND (result_version IS NULL OR result_version = coalesce(base_version, 0) + 1)
    ),
    CONSTRAINT runs_error CHECK (
        ((error_code IS NOT NULL) = (status IN ('failed', 'interrupted')))
        AND ((status = 'interrupted') = (error_code IS NOT DISTINCT FROM 'RUN_EXPIRED'))
    ),
    CONSTRAINT runs_brief_shape CHECK (
        brief IS NULL OR (
            jsonb_typeof(brief) = 'object'
            AND brief ?& ARRAY['action','title','steps','preserve','message']
            AND jsonb_typeof(brief->'action') = 'string'
            AND brief->>'action' IN ('build','clarify','unsupported')
            AND jsonb_typeof(brief->'title') = 'string'
            AND jsonb_typeof(brief->'message') = 'string'
            AND jsonb_typeof(brief->'steps') = 'array'
            AND jsonb_typeof(brief->'preserve') = 'array'
        )
    ),
    CONSTRAINT runs_stage CHECK (
        (status NOT IN ('accepted','planning') OR brief IS NULL)
        AND (status NOT IN ('generating','checking','saved')
            OR (brief IS NOT NULL AND brief->>'action' = 'build'))
        AND (status <> 'needs_input' OR (brief IS NOT NULL AND brief->>'action' = 'clarify'))
        AND (status <> 'unsupported' OR (brief IS NOT NULL AND brief->>'action' = 'unsupported'))
        AND (status <> 'accepted' OR model_calls = 0)
        AND (status NOT IN ('needs_input','unsupported') OR model_calls = 1)
        AND (status NOT IN ('checking','saved') OR model_calls = 2)
    )
);

CREATE UNIQUE INDEX runs_active_per_project ON runs (project_id)
    WHERE status IN ('accepted','planning','generating','checking');
CREATE INDEX runs_timeline ON runs (project_id, created_at, id);

CREATE TABLE usage (
    scope        text NOT NULL CHECK (scope IN ('visitor_day','ip_day','global_day','global_total')),
    subject_hash text NOT NULL,
    period       date NOT NULL,
    count        integer NOT NULL DEFAULT 0 CHECK (count >= 0),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (scope, subject_hash, period),
    CONSTRAINT usage_subject CHECK (
        (scope IN ('visitor_day','ip_day') AND subject_hash ~ '^[0-9a-f]{64}$')
        OR (scope IN ('global_day','global_total') AND subject_hash = 'all')
    ),
    CONSTRAINT usage_period CHECK (
        (scope = 'global_total' AND period = DATE '1970-01-01')
        OR (scope <> 'global_total' AND period > DATE '1970-01-01')
    )
);

COMMIT;
