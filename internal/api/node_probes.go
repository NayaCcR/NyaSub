package api

import (
	"errors"
	"net/http"

	"github.com/nayaccr/nyasub/internal/nodes/probe"
)

func (s *Server) adminProbeCapabilities(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.nodeManagementScope(w, r); !ok {
		return
	}
	if s.ProbeEngine == nil {
		problem(w, http.StatusServiceUnavailable, "node diagnostics service is not initialized")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, s.ProbeEngine.Capabilities())
}

func (s *Server) adminProbeStart(w http.ResponseWriter, r *http.Request) {
	org, ok := s.nodeManagementScope(w, r)
	if !ok {
		return
	}
	if s.NodeProbes == nil {
		problem(w, http.StatusServiceUnavailable, "node diagnostics service is not initialized")
		return
	}
	var input probe.Request
	if !decodeJSON(w, r, &input) {
		return
	}
	job, err := s.NodeProbes.Start(r.Context(), org, currentUser(r).ID, input)
	if err != nil {
		nodeProbeProblem(w, err)
		return
	}
	s.audit(r, "node.probe.start", "node_probe", "", map[string]any{"job_id": job.ID, "node_count": job.Total, "modes": job.Options.Modes, "max_bytes": job.Options.MaxBytes})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) adminProbeGet(w http.ResponseWriter, r *http.Request) {
	org, ok := s.nodeManagementScope(w, r)
	if !ok {
		return
	}
	if s.NodeProbes == nil {
		problem(w, http.StatusServiceUnavailable, "node diagnostics service is not initialized")
		return
	}
	job, err := s.NodeProbes.Get(org, currentUser(r).ID, r.PathValue("id"))
	if err != nil {
		nodeProbeProblem(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) adminProbeCancel(w http.ResponseWriter, r *http.Request) {
	org, ok := s.nodeManagementScope(w, r)
	if !ok {
		return
	}
	if s.NodeProbes == nil {
		problem(w, http.StatusServiceUnavailable, "node diagnostics service is not initialized")
		return
	}
	job, err := s.NodeProbes.Cancel(org, currentUser(r).ID, r.PathValue("id"))
	if err != nil {
		nodeProbeProblem(w, err)
		return
	}
	s.audit(r, "node.probe.cancel", "node_probe", "", map[string]any{"job_id": job.ID})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, job)
}

func nodeProbeProblem(w http.ResponseWriter, err error) {
	var invalid *probe.ValidationError
	switch {
	case errors.Is(err, probe.ErrNotFound):
		problem(w, http.StatusNotFound, "检测任务不存在或已过期。服务重启后需要重新检测。")
	case errors.Is(err, probe.ErrBusy):
		problem(w, http.StatusTooManyRequests, "已有检测任务正在运行，请等待完成或取消后重试。")
	case errors.As(err, &invalid):
		problem(w, http.StatusBadRequest, invalid.Error())
	default:
		problem(w, http.StatusInternalServerError, "无法创建节点检测任务。")
	}
}
