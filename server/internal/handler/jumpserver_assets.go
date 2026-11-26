package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/multica-ai/multica/server/internal/jumpserver"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

func (h *Handler) GetJumpserverAssets(w http.ResponseWriter, r *http.Request) {
	member, ok := h.workbenchAdmin(w, r)
	if !ok {
		return
	}
	id, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "connectionId"), "connection id")
	if !ok {
		return
	}
	connection, err := h.Queries.GetJumpserverConnection(r.Context(), db.GetJumpserverConnectionParams{WorkspaceID: member.WorkspaceID, ID: id})
	if err != nil {
		writeError(w, 404, "connection not found")
		return
	}
	credentials, err := h.jumpserverCredentials(connection)
	if err != nil {
		writeError(w, 503, err.Error())
		return
	}
	client := jumpserver.Client{BaseURL: connection.BaseUrl, OrgID: connection.OrgID, Key: credentials.Ops, ReadOnly: true}
	assetID := chi.URLParam(r, "assetId")
	if assetID != "" {
		if _, ok := parseUUIDOrBadRequest(w, assetID, "asset id"); !ok {
			return
		}
		asset, err := client.Asset(r.Context(), assetID)
		if err != nil {
			writeError(w, 502, err.Error())
			return
		}
		writeJSON(w, 200, asset)
		return
	}
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	offset := 0
	if value := r.URL.Query().Get("offset"); value != "" {
		offset, err = strconv.Atoi(value)
	}
	if err != nil || offset < 0 || len(search) > 200 {
		writeError(w, 400, "invalid asset search or offset")
		return
	}
	page, err := client.Assets(r.Context(), search, offset)
	if err != nil {
		writeError(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, page)
}
