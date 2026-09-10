package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/nodes/explorer"
	"github.com/nayaccr/nyasub/internal/nodes/history"
	"github.com/nayaccr/nyasub/internal/nodes/tags"
)

type nodeTagInput struct {
	Tags []tags.Input `json:"tags"`
}

func (s *Server) nodesList(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "subscription_view") {
		return
	}
	user := currentUser(r)
	org, err := s.organizationID(r.Context(), user.ID)
	if err != nil {
		problem(w, http.StatusInternalServerError, "could not resolve organization")
		return
	}
	page, err := (&explorer.Service{DB: s.DB, Box: s.Box}).List(r.Context(), explorer.Scope{UserID: user.ID, OrganizationID: org}, parseNodeQuery(r))
	if err != nil {
		problem(w, http.StatusInternalServerError, "could not load nodes")
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) adminNodesList(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "subscription_manage") {
		return
	}
	org, err := s.organizationID(r.Context(), currentUser(r).ID)
	if err != nil {
		problem(w, http.StatusInternalServerError, "could not resolve organization")
		return
	}
	page, err := (&explorer.Service{DB: s.DB, Box: s.Box}).List(r.Context(), explorer.Scope{OrganizationID: org, Admin: true}, parseNodeQuery(r))
	if err != nil {
		problem(w, http.StatusInternalServerError, "could not load nodes")
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) adminNodeTagsList(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "subscription_manage") {
		return
	}
	org, err := s.organizationID(r.Context(), currentUser(r).ID)
	if err != nil {
		problem(w, http.StatusInternalServerError, "could not resolve organization")
		return
	}
	rows, err := s.DB.Query(r.Context(), `SELECT id,tag_key,tag_value,color FROM node_tags WHERE organization_id=$1 ORDER BY tag_key,tag_value`, org)
	if err != nil {
		problem(w, http.StatusInternalServerError, "could not load node tags")
		return
	}
	defer rows.Close()
	items := []map[string]string{}
	for rows.Next() {
		var item tags.Input
		var id string
		if err := rows.Scan(&id, &item.Key, &item.Value, &item.Color); err != nil {
			problem(w, http.StatusInternalServerError, "could not load node tags")
			return
		}
		items = append(items, map[string]string{"id": id, "key": item.Key, "value": item.Value, "color": item.Color})
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) adminNodeTagsReplace(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "subscription_manage") {
		return
	}
	var input nodeTagInput
	if !decodeJSON(w, r, &input) {
		return
	}
	org, err := s.organizationID(r.Context(), currentUser(r).ID)
	if err != nil {
		problem(w, http.StatusInternalServerError, "could not resolve organization")
		return
	}
	if err := (&tags.Service{DB: s.DB}).Replace(r.Context(), org, r.PathValue("id"), input.Tags); err != nil {
		if err == database.ErrNoRows {
			problem(w, http.StatusNotFound, "node not found")
			return
		}
		problem(w, http.StatusBadRequest, err.Error())
		return
	}
	s.audit(r, "node.tags.replace", "source_node", r.PathValue("id"), map[string]any{"count": len(input.Tags)})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) adminNodeHistory(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "subscription_manage") {
		return
	}
	org, err := s.organizationID(r.Context(), currentUser(r).ID)
	if err != nil {
		problem(w, http.StatusInternalServerError, "could not resolve organization")
		return
	}
	items, err := history.List(r.Context(), s.DB, org, r.URL.Query().Get("source_id"), 200)
	if err != nil {
		problem(w, http.StatusInternalServerError, "could not load node history")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func parseNodeQuery(r *http.Request) explorer.Query {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	return explorer.Query{
		Search: strings.TrimSpace(r.URL.Query().Get("search")), SourceID: r.URL.Query().Get("source_id"),
		Group:    r.URL.Query().Get("group"),
		Protocol: strings.ToLower(strings.TrimSpace(r.URL.Query().Get("protocol"))), Region: strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("region"))), Tag: r.URL.Query().Get("tag"),
		Limit: limit, Offset: offset,
	}
}
