package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/service"
	"github.com/multica-ai/multica/server/internal/workbench"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

type oneSpecConfiguration struct {
	Enabled              bool                      `json:"enabled"`
	DefaultRuntimeID     *string                   `json:"default_runtime_id"`
	RuntimeID            *string                   `json:"runtime_id"`
	EffectiveRuntimeID   *string                   `json:"effective_runtime_id"`
	OverviewRepositoryID *string                   `json:"overview_repository_id"`
	Revision             int64                     `json:"revision"`
	ExpectedRevision     int64                     `json:"expected_revision,omitempty"`
	Setup                *service.OneSpecTeamSetup `json:"setup,omitempty"`
	RuntimeSource        string                    `json:"runtime_source"`
}

func oneSpecID(id pgtype.UUID) *string {
	if !id.Valid {
		return nil
	}
	value := uuidToString(id)
	return &value
}

func (h *Handler) GetOneSpecWorkspace(w http.ResponseWriter, r *http.Request) {
	id := workspaceIDFromURL(r, "id")
	if _, ok := h.requireWorkspaceRole(w, r, id, "workspace not found", "owner", "admin", "member"); !ok {
		return
	}
	ws, ok := parseUUIDOrBadRequest(w, id, "workspace id")
	if !ok {
		return
	}
	row, err := h.Queries.GetOneSpecWorkspace(r.Context(), ws)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 500, "failed to read OneSpec settings")
		return
	}
	setup, err := service.ResolveOneSpecTeam(r.Context(), h.Queries, ws, parseUUID(r.Header.Get("X-User-ID")), nil)
	if err != nil {
		writeError(w, 500, "failed to read OneSpec team")
		return
	}
	writeJSON(w, 200, oneSpecConfiguration{DefaultRuntimeID: oneSpecID(row.DefaultRuntimeID), EffectiveRuntimeID: oneSpecID(row.DefaultRuntimeID), Revision: row.Revision, Setup: &setup, RuntimeSource: "workspace"})
}

func (h *Handler) SaveOneSpecWorkspace(w http.ResponseWriter, r *http.Request) {
	id := workspaceIDFromURL(r, "id")
	if _, ok := h.requireWorkspaceRole(w, r, id, "workspace not found", "owner", "admin"); !ok {
		return
	}
	writeError(w, http.StatusGone, "OneSpec role workflows are retired; assign tasks to an agent with the OneSpec skill")
}

func (h *Handler) GetOneSpecProject(w http.ResponseWriter, r *http.Request) {
	project, ok := h.loadProjectForResource(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	row, err := h.Queries.GetOneSpecProject(r.Context(), db.GetOneSpecProjectParams{WorkspaceID: project.WorkspaceID, ProjectID: project.ID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 500, "failed to read OneSpec project")
		return
	}
	defaults, err := h.Queries.GetOneSpecWorkspace(r.Context(), project.WorkspaceID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 500, "failed to read OneSpec defaults")
		return
	}
	effective := row.RuntimeID
	if !effective.Valid {
		effective = defaults.DefaultRuntimeID
	}
	setup, err := service.ResolveOneSpecTeam(r.Context(), h.Queries, project.WorkspaceID, parseUUID(r.Header.Get("X-User-ID")), &project)
	if err != nil {
		writeError(w, 500, "failed to read OneSpec team")
		return
	}
	source := "workspace"
	if row.RuntimeID.Valid {
		source = "project"
	}
	writeJSON(w, 200, oneSpecConfiguration{Enabled: false, RuntimeID: oneSpecID(row.RuntimeID), EffectiveRuntimeID: oneSpecID(effective), OverviewRepositoryID: oneSpecID(row.OverviewRepositoryID), Revision: row.Revision, Setup: &setup, RuntimeSource: source})
}

func (h *Handler) SaveOneSpecProject(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.loadProjectForResource(w, r, chi.URLParam(r, "id")); !ok {
		return
	}
	writeError(w, http.StatusGone, "OneSpec role workflows are retired; assign tasks to an agent with the OneSpec skill")
}

func parseOneSpecFlow(row db.OnespecFlow) (workbench.OneSpecFlow, error) {
	var flow workbench.OneSpecFlow
	err := json.Unmarshal(row.State, &flow)
	return flow, err
}
