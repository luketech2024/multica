CREATE INDEX CONCURRENTLY IF NOT EXISTS jumpserver_operation_project_idx ON jumpserver_operation (workspace_id, project_id, created_at DESC);
