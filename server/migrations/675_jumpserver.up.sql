CREATE TABLE jumpserver_connection (
    id UUID PRIMARY KEY,
    workspace_id UUID NOT NULL,
    name TEXT NOT NULL,
    base_url TEXT NOT NULL,
    org_id TEXT NOT NULL,
    ops_user_id TEXT NOT NULL,
    audit_user_id TEXT NOT NULL,
    secret_enc BYTEA NOT NULL,
    wrapped_key BYTEA NOT NULL,
    revision BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE jumpserver_binding (
    project_id UUID PRIMARY KEY,
    workspace_id UUID NOT NULL,
    connection_id UUID NOT NULL,
    config JSONB NOT NULL,
    revision BIGINT NOT NULL DEFAULT 1
);

CREATE TABLE jumpserver_operation (
    id UUID PRIMARY KEY,
    workspace_id UUID NOT NULL,
    project_id UUID NOT NULL,
    connection_id UUID NOT NULL,
    connection_revision BIGINT NOT NULL,
    binding_revision BIGINT NOT NULL,
    reviewer_id UUID NOT NULL,
    requester_id UUID NOT NULL,
    review_issue_id UUID,
    request JSONB NOT NULL,
    command TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending_review',
    review_reason TEXT NOT NULL DEFAULT '',
    execution_id TEXT NOT NULL DEFAULT '',
    output TEXT NOT NULL DEFAULT '',
    truncated BOOLEAN NOT NULL DEFAULT false,
    audit_record JSONB,
    audit_status TEXT NOT NULL DEFAULT 'pending',
    audit_reason TEXT NOT NULL DEFAULT '',
    error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
