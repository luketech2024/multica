UPDATE issue i SET metadata=COALESCE(i.metadata,'{}'::jsonb) || '{"jumpserver_internal_review":true}'::jsonb
FROM jumpserver_operation o WHERE o.review_issue_id=i.id AND o.workspace_id=i.workspace_id;
