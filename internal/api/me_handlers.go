package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/nayaccr/nyasub/internal/jobs"
	"github.com/nayaccr/nyasub/internal/source"
	"github.com/nayaccr/nyasub/internal/subscription"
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
	sources, err := source.ListForUser(r.Context(), s.DB, user.ID)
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
	var expiring, syncErrors int
	now := time.Now().UTC()
	for _, item := range sources {
		if item.ExpireAt != nil && !item.ExpireAt.Before(now) && !item.ExpireAt.After(now.AddDate(0, 0, 7)) {
			expiring++
		}
		if item.SyncFailed() {
			syncErrors++
		}
	}
	traffic := source.AggregateTraffic(sources)
	writeJSON(w, http.StatusOK, map[string]any{
		"source_count": len(sources), "expiring_count": expiring, "sync_errors": syncErrors,
		"remaining_bytes": traffic.Remaining, "known_traffic_source_count": traffic.Known,
		"unknown_traffic_source_count": traffic.Unknown, "traffic_complete": traffic.Complete,
		"traffic_stale": traffic.Stale, "profiles": profiles, "sources": sources,
	})
}
