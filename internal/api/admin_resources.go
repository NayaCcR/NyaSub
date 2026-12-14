package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/nayaccr/nyasub/internal/auth"
	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/source"
	"github.com/nayaccr/nyasub/internal/textutil"
)

type sourceInput struct {
	Name    string `json:"name"`
	Remark  string `json:"remark"`
	URL     string `json:"url,omitempty"`
	Type    string `json:"type"`
	Enabled *bool  `json:"enabled,omitempty"`
}
type userInput struct {
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
	Role     string `json:"role"`
	Status   string `json:"status"`
}
type assignmentInput struct {
	IDs []string `json:"ids"`
}
type shortlinkInput struct {
	Name     string `json:"name"`
	Endpoint string `json:"endpoint"`
	APIKey   string `json:"api_key"`
	Enabled  *bool  `json:"enabled,omitempty"`
}

func (s *Server) adminSourcesList(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "subscription_manage") {
		return
	}
	org, err := s.organizationID(r.Context(), currentUser(r).ID)
	if err != nil {
		problem(w, 500, "organization not found")
		return
	}
	items, err := source.ListForOrganization(r.Context(), s.DB, org)
	if err != nil {
		problem(w, 500, "could not load sources")
		return
	}
	writeJSON(w, 200, items)
}
func (s *Server) adminSourcesCreate(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "subscription_manage") {
		return
	}
	var in sourceInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Type == "manual" {
		problem(w, 400, "use the independent node editor to create a manual source")
		return
	}
	in.Name, in.Remark = textutil.Clean(in.Name), textutil.Clean(in.Remark)
	org, _ := s.organizationID(r.Context(), currentUser(r).ID)
	id, err := s.Sources.Create(r.Context(), source.CreateInput{OrganizationID: org, CreatorID: currentUser(r).ID, Name: in.Name, Remark: in.Remark, URL: in.URL, Type: in.Type})
	if err != nil {
		problem(w, 400, err.Error())
		return
	}
	s.audit(r, "source.create", "subscription_source", id, map[string]string{"name": in.Name})
	result := map[string]string{"id": id, "sync_status": "disabled"}
	if in.Enabled != nil && !*in.Enabled {
		if _, err := s.DB.Exec(r.Context(), `UPDATE subscription_sources SET enabled=false WHERE id=$1`, id); err != nil {
			problem(w, 500, "source created but could not be disabled")
			return
		}
	} else {
		user := currentUser(r)
		job, err := s.Jobs.Enqueue(r.Context(), user.ID, user.Role, id, clientIP(r))
		if err != nil {
			result["sync_status"], result["sync_error"] = "failed", "订阅源已保存，但自动同步未能排队，请重试同步。"
		} else {
			result["sync_status"], result["job_id"] = "pending", job
		}
	}
	writeJSON(w, 201, result)
}
func (s *Server) adminSourcesUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "subscription_manage") {
		return
	}
	var in sourceInput
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Name, in.Remark = textutil.Clean(in.Name), textutil.Clean(in.Remark)
	org, _ := s.organizationID(r.Context(), currentUser(r).ID)
	var existingType string
	if err := s.DB.QueryRow(r.Context(), `SELECT source_type FROM subscription_sources WHERE id=$1 AND organization_id=$2 AND deleted_at IS NULL`, r.PathValue("id"), org).Scan(&existingType); err != nil {
		problem(w, 404, "source not found")
		return
	}
	if (existingType == "manual" && (in.URL != "" || (in.Type != "" && in.Type != "manual"))) || (existingType != "manual" && in.Type == "manual") {
		problem(w, 400, "manual sources cannot be converted to or from remote subscriptions")
		return
	}
	tag, err := s.DB.Exec(r.Context(), `UPDATE subscription_sources SET name=COALESCE(NULLIF($3,''),name),remark=$4,source_type=COALESCE(NULLIF($5,''),source_type),enabled=COALESCE($6,enabled),updated_at=now() WHERE id=$1 AND organization_id=$2 AND deleted_at IS NULL`, r.PathValue("id"), org, in.Name, in.Remark, in.Type, in.Enabled)
	if err != nil || database.RowsAffected(tag) == 0 {
		problem(w, 404, "source not found")
		return
	}
	if in.URL != "" {
		if err := s.Sources.UpdateURL(r.Context(), r.PathValue("id"), in.URL); err != nil {
			problem(w, 400, err.Error())
			return
		}
	}
	s.audit(r, "source.update", "subscription_source", r.PathValue("id"), nil)
	w.WriteHeader(204)
}
func (s *Server) adminSourcesDelete(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "subscription_manage") {
		return
	}
	org, _ := s.organizationID(r.Context(), currentUser(r).ID)
	tag, err := s.DB.Exec(r.Context(), `UPDATE subscription_sources SET enabled=false,deleted_at=now(),updated_at=now() WHERE id=$1 AND organization_id=$2 AND deleted_at IS NULL`, r.PathValue("id"), org)
	if err != nil || database.RowsAffected(tag) == 0 {
		problem(w, 404, "source not found")
		return
	}
	s.audit(r, "source.delete", "subscription_source", r.PathValue("id"), nil)
	w.WriteHeader(204)
}
func (s *Server) adminSourcesSync(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "sync_execute") {
		return
	}
	user := currentUser(r)
	job, err := s.Jobs.Enqueue(r.Context(), user.ID, user.Role, r.PathValue("id"), clientIP(r))
	if err != nil {
		problem(w, 400, err.Error())
		return
	}
	writeJSON(w, 202, map[string]string{"job_id": job, "status": "pending"})
}

func (s *Server) adminUsersList(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "user_manage") {
		return
	}
	org, _ := s.organizationID(r.Context(), currentUser(r).ID)
	rows, err := s.DB.Query(r.Context(), `SELECT u.id,u.username,u.role,u.status,u.created_at,count(DISTINCT usa.source_id),count(DISTINCT upa.profile_id) FROM organization_members om JOIN users u ON u.id=om.user_id LEFT JOIN user_source_assignments usa ON usa.user_id=u.id LEFT JOIN user_profile_assignments upa ON upa.user_id=u.id WHERE om.organization_id=$1 GROUP BY u.id,u.username,u.role,u.status,u.created_at ORDER BY u.username`, org)
	if err != nil {
		problem(w, 500, "could not load users")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, username, role, status string
		var created time.Time
		var sources, profiles int
		if err := rows.Scan(&id, &username, &role, &status, &created, &sources, &profiles); err != nil {
			problem(w, 500, "could not load users")
			return
		}
		items = append(items, map[string]any{"id": id, "username": username, "role": role, "status": status, "created_at": created, "source_count": sources, "profile_count": profiles})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		problem(w, 500, "could not load users")
		return
	}
	rows.Close()
	for _, item := range items {
		id := item["id"].(string)
		item["source_ids"] = assignmentIDs(r.Context(), s.DB, "user_source_assignments", "source_id", id)
		item["profile_ids"] = assignmentIDs(r.Context(), s.DB, "user_profile_assignments", "profile_id", id)
	}
	writeJSON(w, 200, items)
}

func assignmentIDs(ctx context.Context, db *database.DB, table, column, userID string) []string {
	rows, err := db.Query(ctx, `SELECT `+column+` FROM `+table+` WHERE user_id=$1`, userID)
	if err != nil {
		return []string{}
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	return ids
}
func (s *Server) adminUsersCreate(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "user_manage") {
		return
	}
	var in userInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if !validRole(in.Role) {
		problem(w, 400, "invalid role")
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		problem(w, 400, err.Error())
		return
	}
	if in.Status == "" {
		in.Status = "active"
	}
	org, _ := s.organizationID(r.Context(), currentUser(r).ID)
	tx, err := s.DB.Begin(r.Context())
	if err != nil {
		problem(w, 500, "could not create user")
		return
	}
	defer tx.Rollback(r.Context())
	var id string
	if err = tx.QueryRow(r.Context(), `INSERT INTO users(username,password_hash,role,status) VALUES($1,$2,$3,$4) RETURNING id`, in.Username, hash, in.Role, in.Status).Scan(&id); err != nil {
		problem(w, 400, "username already exists or input is invalid")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO organization_members(organization_id,user_id,role) VALUES($1,$2,$3)`, org, id, in.Role); err != nil {
		problem(w, 500, "could not add organization member")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		problem(w, 500, "could not create user")
		return
	}
	s.audit(r, "user.create", "user", id, map[string]string{"username": in.Username, "role": in.Role})
	writeJSON(w, 201, map[string]string{"id": id})
}
func (s *Server) adminUsersUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "user_manage") {
		return
	}
	var in userInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Role != "" && !validRole(in.Role) {
		problem(w, 400, "invalid role")
		return
	}
	if in.Status != "" && in.Status != "active" && in.Status != "disabled" {
		problem(w, 400, "invalid status")
		return
	}
	org, _ := s.organizationID(r.Context(), currentUser(r).ID)
	targetID := r.PathValue("id")
	if targetID == currentUser(r).ID && in.Status == "disabled" {
		problem(w, 400, "you cannot disable your own account")
		return
	}
	tag, err := s.DB.Exec(r.Context(), `UPDATE users SET username=COALESCE(NULLIF($3,''),username),role=COALESCE(NULLIF($4,'')::user_role,role),status=COALESCE(NULLIF($5,'')::user_status,status),updated_at=now() WHERE id=$1 AND EXISTS(SELECT 1 FROM organization_members om WHERE om.user_id=users.id AND om.organization_id=$2)`, targetID, org, in.Username, in.Role, in.Status)
	if err != nil {
		problem(w, 400, "could not update user")
		return
	}
	if database.RowsAffected(tag) == 0 {
		problem(w, 404, "user not found")
		return
	}
	if in.Password != "" {
		hash, hashErr := auth.HashPassword(in.Password)
		if hashErr != nil {
			problem(w, 400, hashErr.Error())
			return
		}
		if _, err := s.DB.Exec(r.Context(), `UPDATE users SET password_hash=$2,updated_at=now() WHERE id=$1`, targetID, hash); err != nil {
			problem(w, 500, "could not update password")
			return
		}
	}
	_, _ = s.DB.Exec(r.Context(), `UPDATE organization_members SET role=(SELECT role FROM users WHERE id=$2) WHERE organization_id=$1 AND user_id=$2`, org, targetID)
	if in.Password != "" || in.Status == "disabled" {
		if s.Sessions != nil {
			_ = s.Sessions.RevokeUserSessions(r.Context(), targetID, "")
		} else {
			_, _ = s.DB.Exec(r.Context(), `DELETE FROM sessions WHERE user_id=$1`, targetID)
		}
	}
	s.audit(r, "user.update", "user", targetID, nil)
	w.WriteHeader(204)
}
func (s *Server) adminUsersSources(w http.ResponseWriter, r *http.Request) {
	s.replaceAssignments(w, r, "user_source_assignments", "source_id", "subscription_sources", "subscription_manage")
}
func (s *Server) adminUsersProfiles(w http.ResponseWriter, r *http.Request) {
	s.replaceAssignments(w, r, "user_profile_assignments", "profile_id", "converter_profiles", "profile_manage")
}
func (s *Server) replaceAssignments(w http.ResponseWriter, r *http.Request, table, column, targetTable, permission string) {
	if !s.require(w, r, "user_manage") || !s.require(w, r, permission) {
		return
	}
	var in assignmentInput
	if !decodeJSON(w, r, &in) {
		return
	}
	org, _ := s.organizationID(r.Context(), currentUser(r).ID)
	tx, err := s.DB.Begin(r.Context())
	if err != nil {
		problem(w, 500, "could not update assignments")
		return
	}
	defer tx.Rollback(r.Context())
	if _, err = tx.Exec(r.Context(), `DELETE FROM `+table+` WHERE user_id=$1`, r.PathValue("id")); err != nil {
		problem(w, 500, "could not update assignments")
		return
	}
	for _, id := range in.IDs {
		tag, insertErr := tx.Exec(r.Context(), `INSERT INTO `+table+`(user_id,`+column+`) SELECT $1,id FROM `+targetTable+` WHERE id=$2 AND organization_id=$3`, r.PathValue("id"), id, org)
		if insertErr != nil || database.RowsAffected(tag) == 0 {
			problem(w, 400, "assignment contains an unavailable resource")
			return
		}
	}
	if err = tx.Commit(r.Context()); err != nil {
		problem(w, 500, "could not update assignments")
		return
	}
	s.audit(r, "user.assign", "user", r.PathValue("id"), map[string]any{"resource": column, "count": len(in.IDs)})
	w.WriteHeader(204)
}

func (s *Server) adminSyncLogs(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "log_view") {
		return
	}
	org, _ := s.organizationID(r.Context(), currentUser(r).ID)
	rows, err := s.DB.Query(r.Context(), `SELECT l.id,l.source_id,s.name,l.status,l.http_status,l.duration_ms,l.error_code,l.error_message,l.node_count,l.occurred_at FROM sync_logs l JOIN subscription_sources s ON s.id=l.source_id WHERE s.organization_id=$1 ORDER BY l.occurred_at DESC LIMIT $2`, org, scanLimit(r))
	if err != nil {
		problem(w, 500, "could not load sync logs")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, sourceID, name, status string
		var httpStatus, duration, nodeCount sql.NullInt64
		var code, message sql.NullString
		var at time.Time
		if err := rows.Scan(&id, &sourceID, &name, &status, &httpStatus, &duration, &code, &message, &nodeCount, &at); err != nil {
			problem(w, 500, "could not load sync logs")
			return
		}
		items = append(items, map[string]any{"id": id, "source_id": sourceID, "source_name": name, "status": status, "http_status": nullInt64(httpStatus), "duration_ms": nullInt64(duration), "error_code": nullString(code), "error_message": nullString(message), "node_count": nullInt64(nodeCount), "occurred_at": at})
	}
	writeJSON(w, 200, items)
}
func (s *Server) adminAuditLogs(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "log_view") {
		return
	}
	org, _ := s.organizationID(r.Context(), currentUser(r).ID)
	rows, err := s.DB.Query(r.Context(), `SELECT a.id,COALESCE(u.username,'system'),a.action,a.resource_type,a.resource_id,a.metadata,a.ip,a.occurred_at FROM audit_logs a LEFT JOIN users u ON u.id=a.actor_id WHERE a.organization_id=$1 ORDER BY a.occurred_at DESC LIMIT $2`, org, scanLimit(r))
	if err != nil {
		problem(w, 500, "could not load audit logs")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, actor, action, resourceType string
		var resourceID sql.NullString
		var metadata []byte
		var ip sql.NullString
		var at time.Time
		if err := rows.Scan(&id, &actor, &action, &resourceType, &resourceID, &metadata, &ip, &at); err != nil {
			problem(w, 500, "could not load audit logs")
			return
		}
		items = append(items, map[string]any{"id": id, "actor": actor, "action": action, "resource_type": resourceType, "resource_id": nullString(resourceID), "metadata": json.RawMessage(metadata), "ip": nullString(ip), "occurred_at": at})
	}
	writeJSON(w, 200, items)
}

func (s *Server) adminShortlinksList(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "integration_manage") {
		return
	}
	org, _ := s.organizationID(r.Context(), currentUser(r).ID)
	rows, err := s.DB.Query(r.Context(), `SELECT id,name,endpoint,status,enabled,last_tested_at,created_at,updated_at FROM shortlink_providers WHERE organization_id=$1 ORDER BY name`, org)
	if err != nil {
		problem(w, 500, "could not load integrations")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, name, endpoint, status string
		var enabled bool
		var last sql.NullTime
		var created, updated time.Time
		if err := rows.Scan(&id, &name, &endpoint, &status, &enabled, &last, &created, &updated); err != nil {
			problem(w, 500, "could not load integrations")
			return
		}
		items = append(items, map[string]any{"id": id, "name": name, "endpoint": endpoint, "status": status, "enabled": enabled, "last_tested_at": lastTime(last), "created_at": created, "updated_at": updated, "api_key_configured": true})
	}
	writeJSON(w, 200, items)
}
func (s *Server) adminShortlinksCreate(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "integration_manage") {
		return
	}
	var in shortlinkInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Name == "" || in.Endpoint == "" || in.APIKey == "" {
		problem(w, 400, "name, endpoint and API key are required")
		return
	}
	org, _ := s.organizationID(r.Context(), currentUser(r).ID)
	var id string
	_ = s.DB.QueryRow(r.Context(), `SELECT gen_random_uuid()::text`).Scan(&id)
	cipher, nonce, err := s.Box.Encrypt([]byte(in.APIKey), []byte("shortlink-api-key:"+id))
	if err != nil {
		problem(w, 500, "could not encrypt API key")
		return
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	_, err = s.DB.Exec(r.Context(), `INSERT INTO shortlink_providers(id,organization_id,name,endpoint,api_key_ciphertext,api_key_nonce,enabled) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, org, in.Name, in.Endpoint, cipher, nonce, enabled)
	if err != nil {
		problem(w, 400, "could not create integration")
		return
	}
	s.audit(r, "integration.create", "shortlink_provider", id, map[string]string{"name": in.Name})
	writeJSON(w, 201, map[string]string{"id": id})
}
func (s *Server) adminShortlinksUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "integration_manage") {
		return
	}
	var in shortlinkInput
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Name = textutil.Clean(in.Name)
	org, _ := s.organizationID(r.Context(), currentUser(r).ID)
	id := r.PathValue("id")
	tag, err := s.DB.Exec(r.Context(), `UPDATE shortlink_providers SET name=COALESCE(NULLIF($3,''),name),endpoint=COALESCE(NULLIF($4,''),endpoint),enabled=COALESCE($5,enabled),updated_at=now() WHERE id=$1 AND organization_id=$2`, id, org, in.Name, in.Endpoint, in.Enabled)
	if err != nil || database.RowsAffected(tag) == 0 {
		problem(w, 404, "integration not found")
		return
	}
	if in.APIKey != "" {
		cipher, nonce, encryptErr := s.Box.Encrypt([]byte(in.APIKey), []byte("shortlink-api-key:"+id))
		if encryptErr != nil {
			problem(w, 500, "could not encrypt API key")
			return
		}
		if _, err := s.DB.Exec(r.Context(), `UPDATE shortlink_providers SET api_key_ciphertext=$3,api_key_nonce=$4,updated_at=now() WHERE id=$1 AND organization_id=$2`, id, org, cipher, nonce); err != nil {
			problem(w, 500, "could not update API key")
			return
		}
	}
	s.audit(r, "integration.update", "shortlink_provider", id, nil)
	w.WriteHeader(204)
}
func (s *Server) adminShortlinksDelete(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "integration_manage") {
		return
	}
	org, _ := s.organizationID(r.Context(), currentUser(r).ID)
	id := r.PathValue("id")
	tag, err := s.DB.Exec(r.Context(), `DELETE FROM shortlink_providers WHERE id=$1 AND organization_id=$2`, id, org)
	if err != nil || database.RowsAffected(tag) == 0 {
		problem(w, 404, "integration not found")
		return
	}
	s.audit(r, "integration.delete", "shortlink_provider", id, nil)
	w.WriteHeader(204)
}
func (s *Server) adminShortlinksTest(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "integration_manage") {
		return
	}
	org, _ := s.organizationID(r.Context(), currentUser(r).ID)
	endpoint, key, err := s.loadShortlinkForOrg(r.Context(), r.PathValue("id"), org)
	if err != nil {
		problem(w, 404, "integration not found")
		return
	}
	status := "healthy"
	if err = s.Shlink.Test(r.Context(), endpoint, key); err != nil {
		status = "unavailable"
	}
	_, _ = s.DB.Exec(r.Context(), `UPDATE shortlink_providers SET status=$2,last_tested_at=now() WHERE id=$1 AND organization_id=$3`, r.PathValue("id"), status, org)
	if err != nil {
		problem(w, 502, "Shlink test failed")
		return
	}
	writeJSON(w, 200, map[string]string{"status": status})
}

func (s *Server) ensureShortLink(ctx context.Context, userID, profileID, longURL string) (string, error) {
	var enabled bool
	var tokenID string
	err := s.DB.QueryRow(ctx, `SELECT p.short_link_enabled,t.id FROM converter_profiles p JOIN tokens t ON t.profile_id=p.id AND t.user_id=$2 WHERE p.id=$1 AND t.enabled`, profileID, userID).Scan(&enabled, &tokenID)
	if err != nil || !enabled {
		return "", err
	}
	var providerID string
	err = s.DB.QueryRow(ctx, `SELECT sp.id FROM shortlink_providers sp JOIN converter_profiles p ON p.organization_id=sp.organization_id WHERE p.id=$1 AND sp.enabled ORDER BY sp.created_at LIMIT 1`, profileID).Scan(&providerID)
	if err != nil {
		return "", err
	}
	endpoint, key, err := s.loadShortlink(ctx, providerID)
	if err != nil {
		return "", err
	}
	shortURL, err := s.Shlink.Create(ctx, endpoint, key, longURL)
	if err != nil {
		return "", err
	}
	_, err = s.DB.Exec(ctx, `INSERT INTO subscription_short_links(subscription_id,provider_id,shlink_url) VALUES($1,$2,$3) ON CONFLICT(subscription_id) DO UPDATE SET provider_id=EXCLUDED.provider_id,shlink_url=EXCLUDED.shlink_url,updated_at=now()`, tokenID, providerID, shortURL)
	return shortURL, err
}
func (s *Server) loadShortlink(ctx context.Context, id string) (string, string, error) {
	var endpoint string
	var cipher, nonce []byte
	err := s.DB.QueryRow(ctx, `SELECT endpoint,api_key_ciphertext,api_key_nonce FROM shortlink_providers WHERE id=$1 AND enabled`, id).Scan(&endpoint, &cipher, &nonce)
	if err != nil {
		return "", "", err
	}
	plain, err := s.Box.Decrypt(cipher, nonce, []byte("shortlink-api-key:"+id))
	return endpoint, string(plain), err
}
func (s *Server) loadShortlinkForOrg(ctx context.Context, id, org string) (string, string, error) {
	var endpoint string
	var cipher, nonce []byte
	err := s.DB.QueryRow(ctx, `SELECT endpoint,api_key_ciphertext,api_key_nonce FROM shortlink_providers WHERE id=$1 AND organization_id=$2`, id, org).Scan(&endpoint, &cipher, &nonce)
	if err != nil {
		return "", "", err
	}
	plain, err := s.Box.Decrypt(cipher, nonce, []byte("shortlink-api-key:"+id))
	return endpoint, string(plain), err
}
func validRole(value string) bool {
	return value == "super_admin" || value == "admin" || value == "member" || value == "guest"
}
func nullInt64(value sql.NullInt64) any {
	if value.Valid {
		return value.Int64
	}
	return nil
}
func nullString(value sql.NullString) any {
	if value.Valid {
		return value.String
	}
	return nil
}
func isPGNotFound(err error) bool { return errors.Is(err, database.ErrNoRows) }
