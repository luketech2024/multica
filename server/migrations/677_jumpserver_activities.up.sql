CREATE TABLE jumpserver_activity (
    id UUID PRIMARY KEY,
    workspace_id UUID NOT NULL,
    project_id UUID NOT NULL,
    requester_id UUID NOT NULL,
    chat_session_id UUID,
    title TEXT NOT NULL,
    summary TEXT NOT NULL DEFAULT '',
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE jumpserver_operation ADD COLUMN activity_id UUID;
ALTER TABLE jumpserver_operation ADD COLUMN review_task_id UUID;
ALTER TABLE jumpserver_operation ADD COLUMN request_key TEXT;
