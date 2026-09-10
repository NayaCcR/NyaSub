package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/rules"
)

type ruleImportInput struct {
	Content     string `json:"content"`
	Name        string `json:"name"`
	Description string `json:"description"`
	MakeDefault bool   `json:"make_default"`
}

func decodeRuleImport(w http.ResponseWriter, r *http.Request, input *ruleImportInput) bool {
	// Leave room for JSON escaping around a YAML document of up to 4 MiB.
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(input); err != nil {
		problem(w, 400, "invalid import request (maximum 4 MiB)")
		return false
	}
	return true
}

func (s *Server) adminRulesImportPreview(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "rule_manage") {
		return
	}
	var input ruleImportInput
	if !decodeRuleImport(w, r, &input) {
		return
	}
	result, err := rules.ImportClash([]byte(input.Content))
	if err != nil {
		problem(w, 400, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, result)
}

func (s *Server) adminRulesImport(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "rule_manage") {
		return
	}
	var input ruleImportInput
	if !decodeRuleImport(w, r, &input) {
		return
	}
	org, err := s.organizationID(r.Context(), currentUser(r).ID)
	if err != nil {
		problem(w, 500, "organization not found")
		return
	}
	result, err := rules.ImportClash([]byte(input.Content))
	if err != nil {
		problem(w, 400, err.Error())
		return
	}
	id, err := (&rules.Store{DB: s.DB}).SaveImport(r.Context(), org, input.Name, input.Description, result, input.MakeDefault)
	if err != nil {
		problem(w, 400, "could not save imported template; check the name and priority")
		return
	}
	s.audit(r, "rule.import", "rule_template", id, map[string]any{"make_default": input.MakeDefault, "summary": result.Summary})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 201, struct {
		ID string `json:"id"`
		rules.ImportResult
	}{ID: id, ImportResult: result})
}

func (s *Server) adminRulesSetDefault(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "rule_manage") {
		return
	}
	org, err := s.organizationID(r.Context(), currentUser(r).ID)
	if err != nil {
		problem(w, 500, "organization not found")
		return
	}
	err = (&rules.Store{DB: s.DB}).SetDefault(r.Context(), org, r.PathValue("id"))
	if errors.Is(err, database.ErrNoRows) {
		problem(w, 404, "rule not found")
		return
	}
	if err != nil {
		problem(w, 500, "could not set default rule")
		return
	}
	s.audit(r, "rule.default", "rule_template", r.PathValue("id"), nil)
	w.WriteHeader(204)
}
