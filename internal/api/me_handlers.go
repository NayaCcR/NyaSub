package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/nayaccr/nyasub/internal/jobs"
	"github.com/nayaccr/nyasub/internal/subscription"
	"github.com/nayaccr/nyasub/internal/textutil"
)

func (s *Server) meProfiles(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "subscription_view") {
		return
	}
	items, err := s.Subscriptions.List(r.Context(), currentUser(r).ID)
	if err != nil {
		problem(w, http.StatusInternalServerError, "could not load profiles")
		return
	}
	writeJSON(w, http.StatusOK, items)
}
func (s *Server) meSubscriptions(w http.ResponseWriter, r *http.Request) { s.meProfiles(w, r) }

func (s *Server) ensureSubscription(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "subscription_view") {
		return
	}
	raw, err := s.Subscriptions.EnsureToken(r.Context(), currentUser(r).ID, r.PathValue("id"))
	if errors.Is(err, subscription.ErrNotAssigned) {
		problem(w, http.StatusNotFound, "profile not found")
		return
	}
	if err != nil {
		problem(w, http.StatusInternalServerError, "could not create subscription")
		return
	}
	longURL := s.PublicBaseURL + "/s/" + raw
	shortURL, _ := s.ensureShortLink(r.Context(), currentUser(r).ID, r.PathValue("id"), longURL)
	s.audit(r, "subscription.token.ensure", "profile", r.PathValue("id"), nil)
	writeJSON(w, http.StatusOK, map[string]string{"url": longURL, "short_url": shortURL})
}
func (s *Server) rotateSubscription(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "subscription_view") {
		return
	}
	raw, err := s.Subscriptions.RotateToken(r.Context(), currentUser(r).ID, r.PathValue("id"))
	if errors.Is(err, subscription.ErrNotAssigned) {
		problem(w, http.StatusNotFound, "profile not found")
		return
	}
	if err != nil {
		problem(w, http.StatusInternalServerError, "could not rotate subscription token")
		return
	}
	longURL := s.PublicBaseURL + "/s/" + raw
	shortURL, _ := s.ensureShortLink(r.Context(), currentUser(r).ID, r.PathValue("id"), longURL)
	s.audit(r, "subscription.token.rotate", "profile", r.PathValue("id"), nil)
	writeJSON(w, http.StatusOK, map[string]string{"url": longURL, "short_url": shortURL})
}

func (s *Server) refreshSource(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "sync_execute") {
		return
	}
	user := currentUser(r)
	jobID, err := s.Jobs.Enqueue(r.Context(), user.ID, user.Role, r.PathValue("id"), clientIP(r))
	if errors.Is(err, jobs.ErrRateLimited) {
		w.Header().Set("Retry-After", "600")
		problem(w, http.StatusTooManyRequests, err.Error())
		return
	}
	if err != nil {
		problem(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"job_id": jobID, "status": "pending"})
}

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "subscription_view") {
		return
	}
	user := currentUser(r)
	var sourceCount, expiring, syncErrors int
	var remaining *int64
	err := s.DB.QueryRow(r.Context(), `SELECT count(*),COALESCE(SUM(CASE WHEN st.expire_at BETWEEN now() AND now()+interval '7 days' THEN 1 ELSE 0 END),0),COALESCE(SUM(CASE WHEN ss.last_attempt_at>ss.last_sync_at THEN 1 ELSE 0 END),0),sum(GREATEST(st.total-st.upload-st.download,0)) FROM user_source_assignments a JOIN subscription_sources ss ON ss.id=a.source_id AND ss.enabled AND ss.deleted_at IS NULL LEFT JOIN subscription_stats st ON st.source_id=ss.id WHERE a.user_id=$1`, user.ID).Scan(&sourceCount, &expiring, &syncErrors, &remaining)
	if err != nil {
		problem(w, http.StatusInternalServerError, "could not load dashboard")
		return
	}
	profiles, err := s.Subscriptions.List(r.Context(), user.ID)
	if err != nil {
		problem(w, http.StatusInternalServerError, "could not load dashboard profiles")
		return
	}
	if profiles == nil {
		profiles = make([]subscription.Subscription, 0)
	}
	rows, err := s.DB.Query(r.Context(), `SELECT ss.id,ss.name,count(sn.id),st.total,CASE WHEN st.total IS NULL OR st.upload IS NULL OR st.download IS NULL THEN NULL ELSE GREATEST(st.total-st.upload-st.download,0) END,st.expire_at,ss.last_sync_at,CASE WHEN ss.last_attempt_at>ss.last_sync_at THEN 'error' WHEN st.expire_at<=now() OR st.total-st.upload-st.download<=0 THEN 'error' WHEN st.expire_at<=now()+interval '7 days' OR st.total-st.upload-st.download<=st.total/10 THEN 'warning' WHEN ss.last_sync_at IS NULL THEN 'unknown' ELSE 'healthy' END FROM user_source_assignments a JOIN subscription_sources ss ON ss.id=a.source_id AND ss.enabled AND ss.deleted_at IS NULL LEFT JOIN source_nodes sn ON sn.source_id=ss.id LEFT JOIN subscription_stats st ON st.source_id=ss.id WHERE a.user_id=$1 GROUP BY ss.id,st.source_id ORDER BY ss.name`, user.ID)
	if err != nil {
		problem(w, http.StatusInternalServerError, "could not load dashboard sources")
		return
	}
	defer rows.Close()
	sources := []map[string]any{}
	for rows.Next() {
		var id, name, status string
		var nodes int
		var total, remainingValue *int64
		var expire, lastSync *time.Time
		if err := rows.Scan(&id, &name, &nodes, &total, &remainingValue, &expire, &lastSync, &status); err != nil {
			problem(w, 500, "could not load dashboard sources")
			return
		}
		name = textutil.Clean(name)
		sources = append(sources, map[string]any{"id": id, "name": name, "node_count": nodes, "total": total, "remaining": remainingValue, "expire_at": expire, "last_sync_at": lastSync, "status": status})
	}
	writeJSON(w, http.StatusOK, map[string]any{"source_count": sourceCount, "expiring_count": expiring, "sync_errors": syncErrors, "remaining_bytes": remaining, "profiles": profiles, "sources": sources})
}
