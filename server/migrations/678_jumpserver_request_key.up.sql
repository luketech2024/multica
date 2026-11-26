CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS jumpserver_request_key_idx ON jumpserver_operation (workspace_id, project_id, request_key) WHERE request_key IS NOT NULL;
