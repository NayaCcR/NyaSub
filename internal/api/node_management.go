package api

import (
	"errors"
	"net/http"

	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/nodes/manage"
)

func (s *Server) nodeManagementScope(w http.ResponseWriter, r *http.Request) (string, bool) {
	if !s.require(w, r, "subscription_manage") {
		return "", false
	}
	org, err := s.organizationID(r.Context(), currentUser(r).ID)
	if err != nil {
		problem(w, http.StatusInternalServerError, "could not resolve organization")
		return "", false
	}
	return org, true
}

func (s *Server) nodeManagement() *manage.Service {
	return &manage.Service{DB: s.DB, Box: s.Box}
}

func (s *Server) adminNodeDetail(w http.ResponseWriter, r *http.Request) {
	org, ok := s.nodeManagementScope(w, r)
	if !ok {
		return
	}
	detail, err := s.nodeManagement().Get(r.Context(), org, r.PathValue("id"))
	if err != nil {
		nodeManagementProblem(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) adminNodesCreate(w http.ResponseWriter, r *http.Request) {
	org, ok := s.nodeManagementScope(w, r)
	if !ok {
		return
	}
	var input manage.Input
	if !decodeJSON(w, r, &input) {
		return
	}
	detail, err := s.nodeManagement().Create(r.Context(), org, currentUser(r).ID, input)
	if err != nil {
		nodeManagementProblem(w, err)
		return
	}
	s.audit(r, "node.create", "source_node", detail.ID, map[string]any{"source_id": detail.SourceID, "protocol": detail.Node.Protocol})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, detail)
}

func (s *Server) adminNodesUpdate(w http.ResponseWriter, r *http.Request) {
	org, ok := s.nodeManagementScope(w, r)
	if !ok {
		return
	}
	var input manage.Input
	if !decodeJSON(w, r, &input) {
		return
	}
	detail, err := s.nodeManagement().Update(r.Context(), org, r.PathValue("id"), input)
	if err != nil {
		nodeManagementProblem(w, err)
		return
	}
	s.audit(r, "node.update", "source_node", detail.ID, map[string]any{"source_id": detail.SourceID, "protocol": detail.Node.Protocol, "enabled": detail.Enabled})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) adminNodesDelete(w http.ResponseWriter, r *http.Request) {
	org, ok := s.nodeManagementScope(w, r)
	if !ok {
		return
	}
	if err := s.nodeManagement().Delete(r.Context(), org, r.PathValue("id")); err != nil {
		nodeManagementProblem(w, err)
		return
	}
	s.audit(r, "node.delete", "source_node", r.PathValue("id"), map[string]any{})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) adminNodeOverrideDelete(w http.ResponseWriter, r *http.Request) {
	org, ok := s.nodeManagementScope(w, r)
	if !ok {
		return
	}
	if err := s.nodeManagement().ResetOverride(r.Context(), org, r.PathValue("id")); err != nil {
		nodeManagementProblem(w, err)
		return
	}
	s.audit(r, "node.override.reset", "source_node", r.PathValue("id"), map[string]any{})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) adminNodeGroupsList(w http.ResponseWriter, r *http.Request) {
	org, ok := s.nodeManagementScope(w, r)
	if !ok {
		return
	}
	groups, err := s.nodeManagement().Groups(r.Context(), org)
	if err != nil {
		nodeManagementProblem(w, err)
		return
	}
	writeJSON(w, http.StatusOK, groups)
}

func nodeManagementProblem(w http.ResponseWriter, err error) {
	var validation *manage.ValidationError
	switch {
	case errors.Is(err, database.ErrNoRows):
		problem(w, http.StatusNotFound, "node or manual source not found")
	case errors.As(err, &validation):
		problem(w, http.StatusBadRequest, validation.Error())
	default:
		problem(w, http.StatusInternalServerError, "could not manage node")
	}
}
