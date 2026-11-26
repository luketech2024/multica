package handler

import "net/http"

func (h *Handler) ProvisionOneSpecTeam(w http.ResponseWriter, r *http.Request) {
	h.SaveOneSpecProject(w, r)
}

func (h *Handler) ProvisionOneSpecWorkspace(w http.ResponseWriter, r *http.Request) {
	h.SaveOneSpecWorkspace(w, r)
}
