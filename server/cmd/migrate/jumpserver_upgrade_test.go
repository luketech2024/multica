package main

import (
	"context"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestJumpserverMigrationsPreserveHistory(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	admin := openTestPool(t)
	schema := createScratchSchema(t, ctx, admin, "jumpserver_upgrade")
	pool := openTestPoolWithSearchPath(t, schema)
	options := runOptions{
		Direction: "up", SchemaMigrationsTable: schema + ".schema_migrations",
		AdvisoryLockKey: int64(rand.Uint64()&0x7fffffffffffffff) | 1,
		Hooks:           hooksForDirection("up"),
	}
	versions := []string{"675_jumpserver", "676_jumpserver_operations_index", "677_jumpserver_activities", "678_jumpserver_request_key", "679_jumpserver_review_history"}
	options.Files = realMigrationFiles(t, versions[:2], "up")
	if err := runMigrations(ctx, pool, options); err != nil {
		t.Fatal(err)
	}
	id, workspace := uuid.NewString(), uuid.NewString()
	if _, err := pool.Exec(ctx, `CREATE TABLE issue (id UUID PRIMARY KEY, workspace_id UUID, metadata JSONB, status TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO issue VALUES ($1,$2,'{"existing":true}','in_progress')`, id, workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO jumpserver_operation
		(id,workspace_id,project_id,connection_id,connection_revision,binding_revision,reviewer_id,requester_id,review_issue_id,request,command)
		VALUES ($1,$2,$1,$1,1,1,$1,$1,$1,'{}','hostname')`, id, workspace); err != nil {
		t.Fatal(err)
	}
	options.Files = realMigrationFiles(t, versions, "up")
	for range 2 {
		if err := runMigrations(ctx, pool, options); err != nil {
			t.Fatal(err)
		}
	}
	var preserved bool
	if err := pool.QueryRow(ctx, `SELECT status='in_progress' AND metadata @> '{"existing":true,"jumpserver_internal_review":true}' FROM issue WHERE id=$1`, id).Scan(&preserved); err != nil || !preserved {
		t.Fatalf("historical issue was not preserved and marked: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT command='hostname' AND activity_id IS NULL AND review_task_id IS NULL AND request_key IS NULL FROM jumpserver_operation WHERE id=$1`, id).Scan(&preserved); err != nil || !preserved {
		t.Fatalf("historical execution changed during upgrade: %v", err)
	}
	assertIndexValidity(t, pool, schema, "jumpserver_operation_project_idx", true)
	assertIndexValidity(t, pool, schema, "jumpserver_request_key_idx", true)
	if _, err := pool.Exec(ctx, `INSERT INTO jumpserver_activity (id,workspace_id,project_id,requester_id,title) VALUES ($1,$2,$1,$1,'Release verification')`, id, workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE jumpserver_operation SET activity_id=$1,review_task_id=$1,request_key='check-host' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	var inserted int
	if err := pool.QueryRow(ctx, `WITH inserted AS (
		INSERT INTO jumpserver_operation (id,workspace_id,project_id,connection_id,connection_revision,binding_revision,reviewer_id,requester_id,request,command,request_key)
		VALUES ($3,$2,$1,$1,1,1,$1,$1,'{}','hostname','check-host')
		ON CONFLICT (workspace_id,project_id,request_key) WHERE request_key IS NOT NULL DO NOTHING RETURNING id
	) SELECT count(*) FROM inserted`, id, workspace, uuid.NewString()).Scan(&inserted); err != nil || inserted != 0 {
		t.Fatalf("request-key deduplication failed: inserted=%d error=%v", inserted, err)
	}
	options.Direction = "down"
	options.Hooks = hooksForDirection("down")
	for i := len(versions) - 1; i >= 0; i-- {
		options.Files = realMigrationFiles(t, versions[i:i+1], "down")
		if err := runMigrations(ctx, pool, options); err != nil {
			t.Fatal(err)
		}
	}
	options.Direction = "up"
	options.Hooks = hooksForDirection("up")
	options.Files = realMigrationFiles(t, versions, "up")
	if err := runMigrations(ctx, pool, options); err != nil {
		t.Fatalf("fresh installation after rollback failed: %v", err)
	}
}
