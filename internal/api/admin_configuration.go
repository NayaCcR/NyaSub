package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/provider"
)

type ruleInput struct {
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	NodeFilter    json.RawMessage `json:"node_filter"`
	NodeTransform json.RawMessage `json:"node_transform"`
	RulePayload   json.RawMessage `json:"rule_payload"`
	Priority      int             `json:"priority"`
	Enabled       *bool           `json:"enabled,omitempty"`
}
type profileInput struct {
	Name             string          `json:"name"`
	ProviderID       string          `json:"provider_id"`
	RuleTemplateID   string          `json:"rule_template_id"`
	TargetFormat     string          `json:"target_format"`
	Parameters       json.RawMessage `json:"parameters"`
	ShortLinkEnabled bool            `json:"short_link_enabled"`
	Enabled          *bool           `json:"enabled,omitempty"`
}
type providerInput struct {
	Name           string `json:"name"`
	Type           string `json:"type"`
	Endpoint       string `json:"endpoint"`
	APIKey         string `json:"api_key,omitempty"`
	PrivacyLevel   string `json:"privacy_level"`
	Visibility     string `json:"visibility"`
	TimeoutSeconds int    `json:"timeout_seconds"`
	Enabled        *bool  `json:"enabled,omitempty"`
}

func (s *Server) adminRulesList(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "rule_manage") {
		return
	}
	org, err := s.organizationID(r.Context(), currentUser(r).ID)
	if err != nil {
		problem(w, 500, "organization not found")
		return
	}
	rows, err := s.DB.Query(r.Context(), `SELECT id,name,description,node_filter,node_transform,rule_payload,priority,enabled,schema_version,revision,created_at,updated_at FROM rule_templates WHERE organization_id=$1 ORDER BY priority DESC,name`, org)
	if err != nil {
		problem(w, 500, "could not load rules")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, name, description string
		var filters, transforms, payload []byte
		var priority, schema int
		var enabled bool
		var revision int64
		var created, updated time.Time
		if err := rows.Scan(&id, &name, &description, &filters, &transforms, &payload, &priority, &enabled, &schema, &revision, &created, &updated); err != nil {
			problem(w, 500, "could not load rules")
			return
		}
		items = append(items, map[string]any{"id": id, "name": name, "description": description, "node_filter": json.RawMessage(filters), "node_transform": json.RawMessage(transforms), "rule_payload": json.RawMessage(payload), "priority": priority, "enabled": enabled, "schema_version": schema, "revision": revision, "created_at": created, "updated_at": updated})
	}
	writeJSON(w, 200, items)
}
func (s *Server) adminRulesCreate(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "rule_manage") {
		return
	}
	var in ruleInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Name == "" || !validJSONDefault(&in.NodeFilter, `[]`) || !validJSONDefault(&in.NodeTransform, `[]`) || !validJSONDefault(&in.RulePayload, `{}`) {
		problem(w, 400, "name and valid rule JSON are required")
		return
	}
	org, _ := s.organizationID(r.Context(), currentUser(r).ID)
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	var id string
	err := s.DB.QueryRow(r.Context(), `INSERT INTO rule_templates(organization_id,name,description,node_filter,node_transform,rule_payload,priority,enabled) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, org, in.Name, in.Description, in.NodeFilter, in.NodeTransform, in.RulePayload, in.Priority, enabled).Scan(&id)
	if err != nil {
		problem(w, 400, "could not create rule")
		return
	}
	s.audit(r, "rule.create", "rule_template", id, map[string]any{"name": in.Name})
	writeJSON(w, 201, map[string]string{"id": id})
}
func (s *Server) adminRulesUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "rule_manage") {
		return
	}
	var in ruleInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if !validJSONDefault(&in.NodeFilter, `[]`) || !validJSONDefault(&in.NodeTransform, `[]`) || !validJSONDefault(&in.RulePayload, `{}`) {
		problem(w, 400, "invalid rule JSON")
		return
	}
	org, _ := s.organizationID(r.Context(), currentUser(r).ID)
	tag, err := s.DB.Exec(r.Context(), `UPDATE rule_templates SET name=COALESCE(NULLIF($3,''),name),description=$4,node_filter=$5,node_transform=$6,rule_payload=$7,priority=$8,enabled=COALESCE($9,enabled),revision=revision+1,updated_at=now() WHERE id=$1 AND organization_id=$2`, r.PathValue("id"), org, in.Name, in.Description, in.NodeFilter, in.NodeTransform, in.RulePayload, in.Priority, in.Enabled)
	if err != nil || database.RowsAffected(tag) == 0 {
		problem(w, 404, "rule not found")
		return
	}
	s.audit(r, "rule.update", "rule_template", r.PathValue("id"), nil)
	w.WriteHeader(204)
}
func (s *Server) adminRulesDelete(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "rule_manage") {
		return
	}
	org, _ := s.organizationID(r.Context(), currentUser(r).ID)
	tag, err := s.DB.Exec(r.Context(), `UPDATE rule_templates SET enabled=false,revision=revision+1,updated_at=now() WHERE id=$1 AND organization_id=$2`, r.PathValue("id"), org)
	if err != nil || database.RowsAffected(tag) == 0 {
		problem(w, 404, "rule not found")
		return
	}
	s.audit(r, "rule.disable", "rule_template", r.PathValue("id"), nil)
	w.WriteHeader(204)
}

func (s *Server) adminProfilesList(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "profile_manage") {
		return
	}
	org, _ := s.organizationID(r.Context(), currentUser(r).ID)
	rows, err := s.DB.Query(r.Context(), `SELECT p.id,p.name,p.provider_id,cp.name,p.rule_template_id,r.name,p.target_format,p.parameters,p.short_link_enabled,p.enabled,p.revision,p.created_at,p.updated_at FROM converter_profiles p JOIN converter_providers cp ON cp.id=p.provider_id JOIN rule_templates r ON r.id=p.rule_template_id WHERE p.organization_id=$1 ORDER BY p.name`, org)
	if err != nil {
		problem(w, 500, "could not load profiles")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, name, providerID, providerName, ruleID, ruleName, target string
		var params []byte
		var short, enabled bool
		var revision int64
		var created, updated time.Time
		if err := rows.Scan(&id, &name, &providerID, &providerName, &ruleID, &ruleName, &target, &params, &short, &enabled, &revision, &created, &updated); err != nil {
			problem(w, 500, "could not load profiles")
			return
		}
		items = append(items, map[string]any{"id": id, "name": name, "provider_id": providerID, "provider_name": providerName, "rule_template_id": ruleID, "rule_name": ruleName, "target_format": target, "parameters": json.RawMessage(params), "short_link_enabled": short, "enabled": enabled, "revision": revision, "created_at": created, "updated_at": updated})
	}
	writeJSON(w, 200, items)
}
func (s *Server) adminProfilesCreate(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "profile_manage") {
		return
	}
	var in profileInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Name == "" || in.ProviderID == "" || in.RuleTemplateID == "" || in.TargetFormat == "" || !validJSONDefault(&in.Parameters, `{}`) {
		problem(w, 400, "profile fields and valid parameters are required")
		return
	}
	user := currentUser(r)
	org, _ := s.organizationID(r.Context(), user.ID)
	if !s.providerUsable(r.Context(), in.ProviderID, org, user.ID) {
		problem(w, 400, "provider is not visible to this organization")
		return
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	tx, err := s.DB.Begin(r.Context())
	if err != nil {
		problem(w, 500, "could not create profile")
		return
	}
	defer tx.Rollback(r.Context())
	var id string
	err = tx.QueryRow(r.Context(), `INSERT INTO converter_profiles(organization_id,name,provider_id,rule_template_id,target_format,parameters,short_link_enabled,enabled) SELECT $1,$2,$3,r.id,$5,$6,$7,$8 FROM rule_templates r WHERE r.id=$4 AND r.organization_id=$1 RETURNING id`, org, in.Name, in.ProviderID, in.RuleTemplateID, in.TargetFormat, in.Parameters, in.ShortLinkEnabled, enabled).Scan(&id)
	if err != nil {
		problem(w, 400, "could not create profile")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO user_profile_assignments(user_id,profile_id) VALUES($1,$2) ON CONFLICT(user_id,profile_id) DO NOTHING`, user.ID, id); err != nil {
		problem(w, 500, "could not assign profile to its creator")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		problem(w, 500, "could not create profile")
		return
	}
	s.audit(r, "profile.create", "converter_profile", id, map[string]any{"name": in.Name})
	writeJSON(w, 201, map[string]string{"id": id})
}
func (s *Server) adminProfilesUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "profile_manage") {
		return
	}
	var in profileInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if !validJSONDefault(&in.Parameters, `{}`) {
		problem(w, 400, "invalid parameters")
		return
	}
	user := currentUser(r)
	org, _ := s.organizationID(r.Context(), user.ID)
	if in.ProviderID != "" && !s.providerUsable(r.Context(), in.ProviderID, org, user.ID) {
		problem(w, 400, "provider is not visible")
		return
	}
	tag, err := s.DB.Exec(r.Context(), `UPDATE converter_profiles SET name=COALESCE(NULLIF($3,''),name),provider_id=COALESCE(NULLIF($4,'')::uuid,provider_id),rule_template_id=COALESCE(NULLIF($5,'')::uuid,rule_template_id),target_format=COALESCE(NULLIF($6,''),target_format),parameters=$7,short_link_enabled=$8,enabled=COALESCE($9,enabled),revision=revision+1,updated_at=now() WHERE id=$1 AND organization_id=$2`, r.PathValue("id"), org, in.Name, in.ProviderID, in.RuleTemplateID, in.TargetFormat, in.Parameters, in.ShortLinkEnabled, in.Enabled)
	if err != nil || database.RowsAffected(tag) == 0 {
		problem(w, 404, "profile not found")
		return
	}
	s.audit(r, "profile.update", "converter_profile", r.PathValue("id"), nil)
	w.WriteHeader(204)
}
func (s *Server) adminProfilesDelete(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "profile_manage") {
		return
	}
	org, _ := s.organizationID(r.Context(), currentUser(r).ID)
	tag, err := s.DB.Exec(r.Context(), `UPDATE converter_profiles SET enabled=false,revision=revision+1,updated_at=now() WHERE id=$1 AND organization_id=$2`, r.PathValue("id"), org)
	if err != nil || database.RowsAffected(tag) == 0 {
		problem(w, 404, "profile not found")
		return
	}
	s.audit(r, "profile.disable", "converter_profile", r.PathValue("id"), nil)
	w.WriteHeader(204)
}

func (s *Server) adminProvidersList(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "provider_manage") {
		return
	}
	user := currentUser(r)
	org, _ := s.organizationID(r.Context(), user.ID)
	rows, err := s.DB.Query(r.Context(), `SELECT id,name,type,endpoint,status,privacy_level,visibility,capabilities,timeout_seconds,revision,enabled,last_tested_at,created_at,updated_at FROM converter_providers WHERE organization_id=$1 OR visibility='public' OR (visibility='private' AND owner_user_id=$2) ORDER BY name`, org, user.ID)
	if err != nil {
		problem(w, 500, "could not load providers")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, name, kind, endpoint, status, privacy, visibility string
		var capabilities []byte
		var timeout int
		var revision int64
		var enabled bool
		var last sql.NullTime
		var created, updated time.Time
		if err := rows.Scan(&id, &name, &kind, &endpoint, &status, &privacy, &visibility, &capabilities, &timeout, &revision, &enabled, &last, &created, &updated); err != nil {
			problem(w, 500, "could not load providers")
			return
		}
		items = append(items, map[string]any{"id": id, "name": name, "type": kind, "endpoint": endpoint, "status": status, "privacy_level": privacy, "visibility": visibility, "capabilities": json.RawMessage(capabilities), "timeout_seconds": timeout, "revision": revision, "enabled": enabled, "last_tested_at": lastTime(last), "created_at": created, "updated_at": updated, "api_key_configured": true})
	}
	writeJSON(w, 200, items)
}
func (s *Server) adminProvidersCreate(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "provider_manage") {
		return
	}
	var in providerInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Name == "" || in.Endpoint == "" || !validProviderEnums(in) {
		problem(w, 400, "invalid provider configuration")
		return
	}
	user := currentUser(r)
	org, _ := s.organizationID(r.Context(), user.ID)
	if in.TimeoutSeconds <= 0 {
		in.TimeoutSeconds = 30
	}
	var id string
	if err := s.DB.QueryRow(r.Context(), `SELECT gen_random_uuid()::text`).Scan(&id); err != nil {
		problem(w, 500, "could not allocate provider")
		return
	}
	var cipher, nonce []byte
	var err error
	if in.APIKey != "" {
		cipher, nonce, err = s.Box.Encrypt([]byte(in.APIKey), []byte("provider-api-key:"+id))
		if err != nil {
			problem(w, 500, "could not encrypt API key")
			return
		}
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	_, err = s.DB.Exec(r.Context(), `INSERT INTO converter_providers(id,organization_id,owner_user_id,name,type,endpoint,api_key_ciphertext,api_key_nonce,privacy_level,visibility,timeout_seconds,enabled) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, id, org, user.ID, in.Name, in.Type, in.Endpoint, cipher, nonce, in.PrivacyLevel, in.Visibility, in.TimeoutSeconds, enabled)
	if err != nil {
		problem(w, 400, "could not create provider")
		return
	}
	s.audit(r, "provider.create", "converter_provider", id, map[string]any{"name": in.Name, "type": in.Type})
	writeJSON(w, 201, map[string]string{"id": id})
}
func (s *Server) adminProvidersUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "provider_manage") {
		return
	}
	var in providerInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if !validProviderEnums(in) {
		problem(w, 400, "invalid provider configuration")
		return
	}
	user := currentUser(r)
	org, _ := s.organizationID(r.Context(), user.ID)
	tag, err := s.DB.Exec(r.Context(), `UPDATE converter_providers SET name=COALESCE(NULLIF($4,''),name),type=COALESCE(NULLIF($5,'')::provider_type,type),endpoint=COALESCE(NULLIF($6,''),endpoint),privacy_level=COALESCE(NULLIF($7,'')::privacy_level,privacy_level),visibility=COALESCE(NULLIF($8,'')::provider_visibility,visibility),timeout_seconds=CASE WHEN $9>0 THEN $9 ELSE timeout_seconds END,enabled=COALESCE($10,enabled),revision=revision+1,updated_at=now() WHERE id=$1 AND (organization_id=$2 OR owner_user_id=$3)`, r.PathValue("id"), org, user.ID, in.Name, in.Type, in.Endpoint, in.PrivacyLevel, in.Visibility, in.TimeoutSeconds, in.Enabled)
	if err != nil || database.RowsAffected(tag) == 0 {
		problem(w, 404, "provider not found")
		return
	}
	if in.APIKey != "" {
		cipher, nonce, encryptErr := s.Box.Encrypt([]byte(in.APIKey), []byte("provider-api-key:"+r.PathValue("id")))
		if encryptErr != nil {
			problem(w, 500, "could not encrypt API key")
			return
		}
		_, err = s.DB.Exec(r.Context(), `UPDATE converter_providers SET api_key_ciphertext=$2,api_key_nonce=$3 WHERE id=$1`, r.PathValue("id"), cipher, nonce)
		if err != nil {
			problem(w, 500, "could not update API key")
			return
		}
	}
	s.audit(r, "provider.update", "converter_provider", r.PathValue("id"), nil)
	w.WriteHeader(204)
}
func (s *Server) adminProvidersTest(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "provider_manage") {
		return
	}
	configured, err := s.loadProvider(r.Context(), r.PathValue("id"))
	if err != nil {
		problem(w, 404, "provider not found")
		return
	}
	converter, err := s.Providers.Converter(configured.Type)
	if err != nil {
		problem(w, 400, err.Error())
		return
	}
	capabilities, err := converter.Test(r.Context(), configured)
	status := "healthy"
	if err != nil {
		status = "unavailable"
		_, _ = s.DB.Exec(r.Context(), `UPDATE converter_providers SET status=$2,last_tested_at=now() WHERE id=$1`, configured.ID, status)
		problem(w, 502, "provider test failed")
		return
	}
	_, _ = s.DB.Exec(r.Context(), `UPDATE converter_providers SET status=$2,capabilities=$3,last_tested_at=now() WHERE id=$1`, configured.ID, status, capabilities)
	s.audit(r, "provider.test", "converter_provider", configured.ID, map[string]string{"status": status})
	writeJSON(w, 200, map[string]any{"status": status, "capabilities": json.RawMessage(capabilities)})
}

func (s *Server) loadProvider(ctx context.Context, id string) (provider.Provider, error) {
	var item provider.Provider
	var kind string
	var owner sql.NullString
	var cipher, nonce []byte
	var timeout int
	err := s.DB.QueryRow(ctx, `SELECT id,organization_id,owner_user_id,name,type,endpoint,api_key_ciphertext,api_key_nonce,status,privacy_level,visibility,capabilities,timeout_seconds,revision,enabled FROM converter_providers WHERE id=$1`, id).Scan(&item.ID, &item.OrganizationID, &owner, &item.Name, &kind, &item.Endpoint, &cipher, &nonce, &item.Status, &item.PrivacyLevel, &item.Visibility, &item.Capabilities, &timeout, &item.Revision, &item.Enabled)
	if err != nil {
		return item, err
	}
	item.Type = provider.Type(kind)
	item.Timeout = time.Duration(timeout) * time.Second
	if owner.Valid {
		item.OwnerUserID = owner.String
	}
	if len(cipher) > 0 {
		plain, err := s.Box.Decrypt(cipher, nonce, []byte("provider-api-key:"+id))
		if err != nil {
			return item, err
		}
		item.APIKey = string(plain)
	}
	return item, nil
}
func (s *Server) providerUsable(ctx context.Context, id, org, user string) bool {
	var ok bool
	err := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM converter_providers WHERE id=$1 AND enabled AND (organization_id=$2 OR visibility='public' OR (visibility='private' AND owner_user_id=$3)))`, id, org, user).Scan(&ok)
	return err == nil && ok
}
func validJSONDefault(raw *json.RawMessage, fallback string) bool {
	if len(*raw) == 0 {
		*raw = json.RawMessage(fallback)
	}
	return json.Valid(*raw)
}
func validProviderEnums(in providerInput) bool {
	kindOK := in.Type == "" || in.Type == "nyasub_converter" || in.Type == "subconverter" || in.Type == "custom_http"
	privacyOK := in.PrivacyLevel == "" || in.PrivacyLevel == "local" || in.PrivacyLevel == "trusted" || in.PrivacyLevel == "external"
	visibilityOK := in.Visibility == "" || in.Visibility == "private" || in.Visibility == "organization" || in.Visibility == "public"
	return kindOK && privacyOK && visibilityOK
}
func lastTime(value sql.NullTime) any {
	if value.Valid {
		return value.Time
	}
	return nil
}
func isNoRows(err error) bool { return errors.Is(err, database.ErrNoRows) }
