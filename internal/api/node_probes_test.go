package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nayaccr/nyasub/internal/auth"
	appcrypto "github.com/nayaccr/nyasub/internal/crypto"
	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/nodes/probe"
	"github.com/nayaccr/nyasub/internal/source/normalize"
)

type apiProbeMeasurer func(context.Context, normalize.Node, probe.Mode, probe.Options) probe.Measurement

func (f apiProbeMeasurer) Measure(ctx context.Context, node normalize.Node, mode probe.Mode, options probe.Options) probe.Measurement {
	return f(ctx, node, mode, options)
}

func newProbeTestServer(t *testing.T, measurer apiProbeMeasurer) *Server {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "probes.db"), 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`INSERT INTO users(id,username,password_hash,role) VALUES('owner','owner','hash','admin'),('peer','peer','hash','admin'),('foreign','foreign','hash','admin')`,
		`INSERT INTO organizations(id,name) VALUES('org','Org'),('other','Other')`,
		`INSERT INTO organization_members(organization_id,user_id,role) VALUES('org','owner','admin'),('org','peer','admin'),('other','foreign','admin')`,
	} {
		if _, err := db.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	service := probe.NewService(func(_ context.Context, org, id string) (normalize.Node, error) {
		if org != "org" || (id != "first" && id != "second") {
			return normalize.Node{}, errors.New("private-node-credential: unavailable or outside organization")
		}
		return normalize.Node{Name: "Node " + id, Protocol: "vless", Server: "private-node.example", Port: 443, Options: map[string]any{"uuid": "private-node-credential"}}, nil
	}, measurer)
	t.Cleanup(service.Close)
	return &Server{DB: db, NodeProbes: service}
}

func callProbeHandler(t *testing.T, handler http.HandlerFunc, method, user, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, "/api/v1/admin/node-probes", strings.NewReader(body))
	r.SetPathValue("id", id)
	r = r.WithContext(context.WithValue(r.Context(), userKey, auth.User{ID: user, Role: "admin"}))
	w := httptest.NewRecorder()
	handler(w, r)
	return w
}

func decodeProbeJob(t *testing.T, w *httptest.ResponseRecorder) probe.Job {
	t.Helper()
	var envelope struct {
		Data probe.Job `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	return envelope.Data
}

func awaitProbeAPIJob(t *testing.T, s *Server, id string) probe.Job {
	t.Helper()
	deadline := time.After(3 * time.Second)
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for {
		w := callProbeHandler(t, s.adminProbeGet, http.MethodGet, "owner", id, "")
		if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("get probe: %d %s", w.Code, w.Body.String())
		}
		job := decodeProbeJob(t, w)
		if job.Status == "completed" || job.Status == "cancelled" {
			return job
		}
		select {
		case <-deadline:
			t.Fatal("probe API job did not finish")
		case <-ticker.C:
		}
	}
}

func TestNodeProbeAPIDefaultsAllModesAndPrivateAudit(t *testing.T) {
	var calls atomic.Int32
	s := newProbeTestServer(t, apiProbeMeasurer(func(_ context.Context, _ normalize.Node, mode probe.Mode, _ probe.Options) probe.Measurement {
		calls.Add(1)
		latency, speed := 8.0, 1024.0
		return probe.Measurement{Mode: mode, Status: "success", LatencyMS: &latency, Bytes: 4096, DurationMS: 4, BytesPerSecond: &speed}
	}))
	w := callProbeHandler(t, s.adminProbeStart, http.MethodPost, "owner", "", `{"node_ids":["first","first","second"]}`)
	if w.Code != http.StatusAccepted || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("start defaults: %d %s", w.Code, w.Body.String())
	}
	for _, private := range []string{"private-node", "uuid", "server"} {
		if strings.Contains(w.Body.String(), private) {
			t.Fatal("probe response exposed node configuration")
		}
	}
	job := awaitProbeAPIJob(t, s, decodeProbeJob(t, w).ID)
	if job.Total != 2 || job.Completed != 2 || len(job.Options.Modes) != 2 || job.Options.TimeoutMS != 5000 || job.Options.DurationSeconds != 10 || job.Options.MaxBytes != 64<<20 || calls.Load() != 4 {
		t.Fatalf("defaults/deduplication were not applied: %+v calls=%d", job, calls.Load())
	}
	const signedURL = "https://speed.example/file?signature=private-signed-download"
	request := probe.Request{NodeIDs: []string{"first"}, Options: probe.Options{
		Modes:      []probe.Mode{probe.ModePing, probe.ModeTCPing, probe.ModeLatency, probe.ModeDownload},
		LatencyURL: "https://latency.example/generate_204", DownloadURL: signedURL,
		TimeoutMS: 1000, DurationSeconds: 2, MaxBytes: 2 << 20,
	}}
	encoded, _ := json.Marshal(request)
	w = callProbeHandler(t, s.adminProbeStart, http.MethodPost, "owner", "", string(encoded))
	if w.Code != http.StatusAccepted {
		t.Fatalf("start all modes: %d %s", w.Code, w.Body.String())
	}
	job = awaitProbeAPIJob(t, s, decodeProbeJob(t, w).ID)
	if job.Options.DownloadURL != signedURL || job.Options.TimeoutMS != 1000 || job.Options.DurationSeconds != 2 || job.Options.MaxBytes != 2<<20 || len(job.Results[0].Measurements) != 4 || calls.Load() != 8 {
		t.Fatal("request parameters or all four measurement modes were lost")
	}
	rows, err := s.DB.Query(context.Background(), `SELECT metadata FROM audit_logs WHERE action='node.probe.start' ORDER BY occurred_at`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var metadata map[string]any
		if err := json.Unmarshal(raw, &metadata); err != nil {
			t.Fatal(err)
		}
		if len(metadata) != 4 || metadata["job_id"] == nil || metadata["node_count"] == nil || metadata["modes"] == nil || metadata["max_bytes"] == nil {
			t.Fatal("probe audit has unexpected metadata")
		}
		for _, private := range []string{"signature", "private", "https://", "uuid", "server"} {
			if bytes.Contains(raw, []byte(private)) {
				t.Fatal("probe audit exposed a URL or node credential")
			}
		}
		count++
	}
	if err := rows.Err(); err != nil || count != 2 {
		t.Fatalf("expected two sanitized start audits: %d, %v", count, err)
	}
}

func TestNodeProbeAPIRejectsInvalidInputBeforeMeasurements(t *testing.T) {
	var calls atomic.Int32
	s := newProbeTestServer(t, apiProbeMeasurer(func(context.Context, normalize.Node, probe.Mode, probe.Options) probe.Measurement {
		calls.Add(1)
		return probe.Measurement{Status: "success"}
	}))
	for name, body := range map[string]string{
		"unavailable node": `{"node_ids":["first","unavailable"]}`,
		"unknown field":    `{"node_ids":["first"],"unknown":true}`,
		"malformed JSON":   `{"node_ids":`,
		"invalid URL":      `{"node_ids":["first"],"modes":["download"],"download_url":"http://127.0.0.1/file"}`,
		"unsupported mode": `{"node_ids":["first"],"modes":["raw-command"]}`,
		"bad duration":     `{"node_ids":["first"],"duration_seconds":31}`,
	} {
		t.Run(name, func(t *testing.T) {
			w := callProbeHandler(t, s.adminProbeStart, http.MethodPost, "owner", "", body)
			if w.Code != http.StatusBadRequest || strings.Contains(w.Body.String(), "private-node-credential") {
				t.Fatalf("invalid request: %d %s", w.Code, w.Body.String())
			}
		})
	}
	if calls.Load() != 0 {
		t.Fatal("invalid batch sent measurements before all nodes were validated")
	}
	var count int
	if err := s.DB.QueryRow(context.Background(), `SELECT COUNT(*) FROM audit_logs`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("rejected request wrote success audit: %d %v", count, err)
	}
}

func TestNodeProbeAPIOwnershipRateLimitAndCancel(t *testing.T) {
	started := make(chan struct{}, 2)
	s := newProbeTestServer(t, apiProbeMeasurer(func(ctx context.Context, _ normalize.Node, _ probe.Mode, _ probe.Options) probe.Measurement {
		started <- struct{}{}
		<-ctx.Done()
		return probe.Measurement{Status: "cancelled"}
	}))
	w := callProbeHandler(t, s.adminProbeStart, http.MethodPost, "owner", "", `{"node_ids":["first","second"],"modes":["tcping"]}`)
	if w.Code != http.StatusAccepted {
		t.Fatalf("start: %d %s", w.Code, w.Body.String())
	}
	jobID := decodeProbeJob(t, w).ID
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("probe did not start")
	}
	for _, user := range []string{"peer", "foreign"} {
		for _, operation := range []struct {
			method  string
			handler http.HandlerFunc
		}{{http.MethodGet, s.adminProbeGet}, {http.MethodDelete, s.adminProbeCancel}} {
			w = callProbeHandler(t, operation.handler, operation.method, user, jobID, "")
			if w.Code != http.StatusNotFound {
				t.Fatalf("another admin accessed owner job: user=%s method=%s status=%d", user, operation.method, w.Code)
			}
		}
	}
	w = callProbeHandler(t, s.adminProbeStart, http.MethodPost, "owner", "", `{"node_ids":["first"]}`)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("one-user job limit: %d", w.Code)
	}
	w = callProbeHandler(t, s.adminProbeCancel, http.MethodDelete, "owner", jobID, "")
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("cancel: %d %s", w.Code, w.Body.String())
	}
	job := awaitProbeAPIJob(t, s, jobID)
	if job.Status != "cancelled" || job.Completed != 2 {
		t.Fatalf("cancel did not finish all selected nodes: %+v", job)
	}
	var count int
	if err := s.DB.QueryRow(context.Background(), `SELECT COUNT(*) FROM audit_logs WHERE action='node.probe.cancel'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("unauthorized cancels audited as successful: count=%d err=%v", count, err)
	}
}

func TestNodeProbeAPICapabilitiesHideLocalCorePath(t *testing.T) {
	s := newProbeTestServer(t, apiProbeMeasurer(func(context.Context, normalize.Node, probe.Mode, probe.Options) probe.Measurement {
		return probe.Measurement{Status: "success"}
	}))
	privatePath := filepath.Join(t.TempDir(), "private-installation", "missing-mihomo")
	s.ProbeEngine = probe.NewEngine(probe.EngineConfig{CorePath: privatePath})
	w := callProbeHandler(t, s.adminProbeCapabilities, http.MethodGet, "owner", "", "")
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "private-installation") {
		t.Fatalf("capabilities leaked local configuration: %d %s", w.Code, w.Body.String())
	}
	var result struct {
		Data probe.Capabilities `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if !result.Data.TCPing.Available || result.Data.Latency.Available || result.Data.Download.Available || result.Data.Latency.Reason == "" || result.Data.Download.Reason == "" {
		t.Fatalf("capabilities do not explain unavailable core: %+v", result.Data)
	}
}

func TestNodeProbeRoutesRequireSessionAndCSRF(t *testing.T) {
	s := newProbeTestServer(t, apiProbeMeasurer(func(context.Context, normalize.Node, probe.Mode, probe.Options) probe.Measurement {
		return probe.Measurement{Status: "success"}
	}))
	box, err := appcrypto.NewBox(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{42}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	s.Sessions = &auth.Sessions{DB: s.DB, Box: box}
	s.PublicBaseURL = "https://panel.example"
	const sessionToken, csrfToken = "test-session-token", "test-csrf-token"
	if _, err := s.DB.Exec(context.Background(), `INSERT INTO sessions(user_id,token_hash,csrf_hash,expires_at) VALUES('owner',$1,$2,$3)`, box.Digest([]byte(sessionToken)), box.Digest([]byte(csrfToken)), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	handler := s.Handler()
	call := func(method, path string, session bool, csrf, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://panel.example"+path, strings.NewReader(`{"node_ids":["first"],"modes":["tcping"]}`))
		if session {
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: sessionToken})
		}
		if csrf != "" {
			r.AddCookie(&http.Cookie{Name: csrfCookie, Value: csrf})
			r.Header.Set("X-CSRF-Token", csrf)
		}
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	const path = "/api/v1/admin/node-probes"
	for _, test := range []struct {
		session      bool
		csrf, origin string
		status       int
	}{
		{false, "", "", http.StatusUnauthorized},
		{true, "", "", http.StatusForbidden},
		{true, "wrong-token", "", http.StatusForbidden},
		{true, csrfToken, "https://other.example", http.StatusForbidden},
	} {
		if w := call(http.MethodPost, path, test.session, test.csrf, test.origin); w.Code != test.status {
			t.Fatalf("session/CSRF/origin validation: got %d want %d", w.Code, test.status)
		}
	}
	w := call(http.MethodPost, path, true, csrfToken, "https://panel.example")
	if w.Code != http.StatusAccepted {
		t.Fatalf("authenticated route: %d %s", w.Code, w.Body.String())
	}
	jobPath := path + "/" + decodeProbeJob(t, w).ID
	if w := call(http.MethodGet, jobPath, true, "", ""); w.Code != http.StatusOK {
		t.Fatalf("authenticated GET route: %d", w.Code)
	}
	if w := call(http.MethodDelete, jobPath, true, "", ""); w.Code != http.StatusForbidden {
		t.Fatalf("DELETE bypassed CSRF: %d", w.Code)
	}
}
