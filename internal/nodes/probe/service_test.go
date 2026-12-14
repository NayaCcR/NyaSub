package probe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nayaccr/nyasub/internal/source/normalize"
)

type measureFunc func(context.Context, normalize.Node, Mode, Options) Measurement

func (f measureFunc) Measure(ctx context.Context, node normalize.Node, mode Mode, options Options) Measurement {
	return f(ctx, node, mode, options)
}

func testLoader(_ context.Context, org, id string) (normalize.Node, error) {
	if org != "org" {
		return normalize.Node{}, errors.New("wrong organization")
	}
	return normalize.Node{Name: "node " + id, Protocol: "vless", Server: "private-node.example", Port: 443, Options: map[string]any{"uuid": "private-node-credential"}}, nil
}

func probeRequest(ids ...string) Request {
	return Request{NodeIDs: ids, Options: Options{Modes: []Mode{ModeTCPing}}}
}

func waitFinished(t *testing.T, s *Service, user string, id string) Job {
	t.Helper()
	deadline := time.After(3 * time.Second)
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for {
		job, err := s.Get("org", user, id)
		if err != nil {
			t.Fatal(err)
		}
		if job.Status == "completed" || job.Status == "cancelled" {
			return job
		}
		select {
		case <-deadline:
			t.Fatalf("job did not finish: %+v", job)
		case <-ticker.C:
		}
	}
}

func waitSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(3 * time.Second):
		t.Fatal("measurement did not start")
	}
}

func TestServiceValidatesEveryNodeBeforeProbing(t *testing.T) {
	var calls atomic.Int32
	var loaded []string
	s := NewService(func(ctx context.Context, org, id string) (normalize.Node, error) {
		loaded = append(loaded, id)
		if id == "denied" {
			return normalize.Node{}, errors.New("password=must-not-leak; private address")
		}
		return testLoader(ctx, org, id)
	}, measureFunc(func(context.Context, normalize.Node, Mode, Options) Measurement {
		calls.Add(1)
		return Measurement{Status: "success"}
	}))
	t.Cleanup(s.Close)
	_, err := s.Start(context.Background(), "org", "user", probeRequest("first", "denied", "last"))
	var invalid *ValidationError
	if !errors.As(err, &invalid) || strings.Contains(err.Error(), "must-not-leak") {
		t.Fatalf("expected sanitized validation error, got %v", err)
	}
	if calls.Load() != 0 || len(loaded) != 2 || len(s.jobs) != 0 {
		t.Fatalf("preflight issued probes or retained a failed job: calls=%d loaded=%v jobs=%d", calls.Load(), loaded, len(s.jobs))
	}
}

func TestServiceOwnershipDeduplicationAndPrivateSnapshots(t *testing.T) {
	var calls atomic.Int32
	s := NewService(testLoader, measureFunc(func(context.Context, normalize.Node, Mode, Options) Measurement {
		calls.Add(1)
		latency, speed := 12.5, 256.0
		return Measurement{Status: "success", LatencyMS: &latency, BytesPerSecond: &speed}
	}))
	t.Cleanup(s.Close)
	request := probeRequest("first", "first", "second")
	job, err := s.Start(context.Background(), "org", "owner", request)
	if err != nil {
		t.Fatal(err)
	}
	request.Modes[0] = ModeDownload
	for _, scope := range [][2]string{{"another", "owner"}, {"org", "another"}} {
		if _, err := s.Get(scope[0], scope[1], job.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("Get exposed another scope: %v", err)
		}
		if _, err := s.Cancel(scope[0], scope[1], job.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("Cancel accepted another scope: %v", err)
		}
	}
	finished := waitFinished(t, s, "owner", job.ID)
	if finished.Total != 2 || finished.Completed != 2 || calls.Load() != 2 || finished.Results[0].Measurements[0].Mode != ModeTCPing {
		t.Fatalf("incorrect deduplicated results: %+v; calls=%d", finished, calls.Load())
	}
	encoded, err := json.Marshal(finished)
	if err != nil || strings.Contains(string(encoded), "private-node") || strings.Contains(string(encoded), "uuid") || strings.Contains(string(encoded), "server") {
		t.Fatal("job leaked node configuration")
	}
	finished.Options.Modes[0] = ModeDownload
	finished.Results[0].Name = "changed"
	*finished.Results[0].Measurements[0].LatencyMS = 999
	*finished.Results[0].Measurements[0].BytesPerSecond = 999
	*finished.FinishedAt = time.Time{}
	again, err := s.Get("org", "owner", job.ID)
	if err != nil || again.Options.Modes[0] != ModeTCPing || again.Results[0].Name != "node first" || *again.Results[0].Measurements[0].LatencyMS != 12.5 || *again.Results[0].Measurements[0].BytesPerSecond != 256 || again.FinishedAt.IsZero() {
		t.Fatalf("snapshot mutation changed retained job: %+v, %v", again, err)
	}
}

func TestServicePartialResultsSurviveRequestEndAndCancellation(t *testing.T) {
	started := make(chan struct{}, 1)
	s := NewService(testLoader, measureFunc(func(ctx context.Context, _ normalize.Node, mode Mode, _ Options) Measurement {
		if mode == ModePing {
			return Measurement{Status: "success"}
		}
		started <- struct{}{}
		<-ctx.Done()
		return Measurement{Status: "cancelled"}
	}))
	t.Cleanup(s.Close)
	ctx, cancelRequest := context.WithCancel(context.Background())
	job, err := s.Start(ctx, "org", "user", Request{NodeIDs: []string{"one"}, Options: Options{Modes: []Mode{ModePing, ModeTCPing}}})
	if err != nil {
		t.Fatal(err)
	}
	cancelRequest()
	waitSignal(t, started)
	partial, err := s.Get("org", "user", job.ID)
	if err != nil || partial.Status != "running" || partial.Completed != 0 || len(partial.Results[0].Measurements) != 1 || partial.Results[0].Measurements[0].Status != "success" {
		t.Fatalf("request cancellation stopped job or hid partial results: %+v, %v", partial, err)
	}
	if _, err := s.Cancel("org", "user", job.ID); err != nil {
		t.Fatal(err)
	}
	finished := waitFinished(t, s, "user", job.ID)
	if finished.Status != "cancelled" || finished.Completed != 1 || finished.Results[0].Status != "cancelled" || len(finished.Results[0].Measurements) != 2 || finished.Results[0].Measurements[0].Status != "success" || finished.Results[0].Measurements[1].Status != "cancelled" {
		t.Fatalf("cancellation lost completed measurements: %+v", finished)
	}
}

func TestServiceJobLimitsAndCancelledQueuedNodes(t *testing.T) {
	started := make(chan struct{}, 16)
	s := NewService(testLoader, measureFunc(func(ctx context.Context, _ normalize.Node, _ Mode, _ Options) Measurement {
		started <- struct{}{}
		<-ctx.Done()
		return Measurement{Status: "cancelled"}
	}))
	t.Cleanup(s.Close)
	first, err := s.Start(context.Background(), "org", "first", probeRequest("1", "2", "3", "4", "5", "6"))
	if err != nil {
		t.Fatal(err)
	}
	waitSignal(t, started)
	if _, err := s.Start(context.Background(), "org", "first", probeRequest("7")); !errors.Is(err, ErrBusy) {
		t.Fatalf("one-user limit: %v", err)
	}
	second, err := s.Start(context.Background(), "org", "second", probeRequest("8"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Start(context.Background(), "org", "third", probeRequest("9")); !errors.Is(err, ErrBusy) {
		t.Fatalf("global job limit: %v", err)
	}
	if _, err := s.Cancel("org", "first", first.ID); err != nil {
		t.Fatal(err)
	}
	finished := waitFinished(t, s, "first", first.ID)
	if finished.Completed != 6 || finished.Status != "cancelled" {
		t.Fatalf("queued nodes not resolved on cancellation: %+v", finished)
	}
	for _, row := range finished.Results {
		if row.Status != "cancelled" || len(row.Measurements) != 1 || row.Measurements[0].Status != "cancelled" {
			t.Fatalf("incomplete cancelled row: %+v", row)
		}
	}
	third, err := s.Start(context.Background(), "org", "third", probeRequest("9"))
	if err != nil {
		t.Fatalf("finished job did not free capacity: %v", err)
	}
	s.Close()
	waitFinished(t, s, "second", second.ID)
	waitFinished(t, s, "third", third.ID)
	if _, err := s.Start(context.Background(), "org", "fourth", probeRequest("10")); !errors.Is(err, ErrClosed) {
		t.Fatalf("service allowed start after shutdown: %v", err)
	}
}

func TestServiceGlobalConcurrencyAndSerializedDownloads(t *testing.T) {
	var active, maximum, downloading, maxDownloads atomic.Int32
	started := make(chan struct{}, 100)
	gate := make(chan struct{})
	s := NewService(testLoader, measureFunc(func(ctx context.Context, _ normalize.Node, mode Mode, _ Options) Measurement {
		now := active.Add(1)
		defer active.Add(-1)
		for old := maximum.Load(); now > old && !maximum.CompareAndSwap(old, now); old = maximum.Load() {
		}
		if mode == ModeDownload {
			now := downloading.Add(1)
			defer downloading.Add(-1)
			for old := maxDownloads.Load(); now > old && !maxDownloads.CompareAndSwap(old, now); old = maxDownloads.Load() {
			}
		}
		started <- struct{}{}
		select {
		case <-gate:
		case <-ctx.Done():
			return Measurement{Status: "cancelled"}
		}
		select {
		case <-time.After(time.Millisecond):
		case <-ctx.Done():
		}
		return Measurement{Status: "success"}
	}))
	t.Cleanup(s.Close)
	request := Request{NodeIDs: []string{"1", "2", "3", "4", "5", "6"}, Options: Options{Modes: []Mode{ModeTCPing, ModeDownload}, DownloadURL: "https://speed.example/file"}}
	first, err := s.Start(context.Background(), "org", "first", request)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Start(context.Background(), "org", "second", request)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		waitSignal(t, started)
	}
	close(gate)
	waitFinished(t, s, "first", first.ID)
	waitFinished(t, s, "second", second.ID)
	if maximum.Load() != 4 || maxDownloads.Load() != 1 {
		t.Fatalf("unexpected maximum concurrency: all=%d download=%d", maximum.Load(), maxDownloads.Load())
	}
}

func TestServiceOptionValidationBeforeLoad(t *testing.T) {
	var loads atomic.Int32
	s := NewService(func(context.Context, string, string) (normalize.Node, error) {
		loads.Add(1)
		return normalize.Node{}, nil
	}, measureFunc(func(context.Context, normalize.Node, Mode, Options) Measurement {
		return Measurement{Status: "success"}
	}))
	t.Cleanup(s.Close)
	tooMany := make([]string, 101)
	for i := range tooMany {
		tooMany[i] = fmt.Sprint(i)
	}
	tests := []struct {
		name    string
		request Request
	}{
		{"empty nodes", probeRequest()},
		{"too many nodes", probeRequest(tooMany...)},
		{"empty ID", probeRequest(" ")},
		{"unknown mode", Request{NodeIDs: []string{"1"}, Options: Options{Modes: []Mode{"unknown"}}}},
		{"timeout", Request{NodeIDs: []string{"1"}, Options: Options{TimeoutMS: -1}}},
		{"duration", Request{NodeIDs: []string{"1"}, Options: Options{DurationSeconds: 31}}},
		{"download size", Request{NodeIDs: []string{"1"}, Options: Options{MaxBytes: 256*1024*1024 + 1}}},
		{"download missing URL", Request{NodeIDs: []string{"1"}, Options: Options{Modes: []Mode{ModeDownload}}}},
		{"credential URL", Request{NodeIDs: []string{"1"}, Options: Options{Modes: []Mode{ModeLatency}, LatencyURL: "https://secret@example.com/"}}},
		{"private URL", Request{NodeIDs: []string{"1"}, Options: Options{Modes: []Mode{ModeDownload}, DownloadURL: "http://127.0.0.1/file"}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := s.Start(context.Background(), "org", "user", test.request)
			var invalid *ValidationError
			if !errors.As(err, &invalid) {
				t.Fatalf("expected validation error: %v", err)
			}
		})
	}
	if loads.Load() != 0 {
		t.Fatal("invalid requests reached node loader")
	}
	options, err := normalizeProbeOptions(Options{Modes: []Mode{ModeTCPing, ModeTCPing}, DownloadURL: "not used"})
	if err != nil || len(options.Modes) != 1 || options.TimeoutMS != 5000 || options.DurationSeconds != 10 || options.MaxBytes != 64*1024*1024 {
		t.Fatalf("defaults/deduplication/unused URL validation incorrect: %+v, %v", options, err)
	}
}

func TestServiceExpiredAndBoundedRetention(t *testing.T) {
	s := NewService(testLoader, measureFunc(func(context.Context, normalize.Node, Mode, Options) Measurement {
		return Measurement{Status: "success"}
	}))
	t.Cleanup(s.Close)
	now := time.Now()
	s.now = func() time.Time { return now }
	expired := now.Add(-time.Hour - time.Second)
	s.jobs["expired"] = &ownedJob{organization: "org", user: "user", job: Job{ID: "expired", CreatedAt: expired, FinishedAt: &expired}}
	if _, err := s.Get("org", "user", "expired"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired job retained: %v", err)
	}
	for i := 0; i < 100; i++ {
		finished := now.Add(-time.Duration(100-i) * time.Second)
		id := fmt.Sprint(i)
		s.jobs[id] = &ownedJob{organization: "org", user: "user", job: Job{ID: id, CreatedAt: finished, FinishedAt: &finished}}
	}
	job, err := s.Start(context.Background(), "org", "user", probeRequest("one"))
	if err != nil {
		t.Fatal(err)
	}
	waitFinished(t, s, "user", job.ID)
	s.mu.Lock()
	count := len(s.jobs)
	_, oldest := s.jobs["0"]
	s.mu.Unlock()
	if count != 100 || oldest {
		t.Fatalf("retention cap did not evict oldest finished job: count=%d oldest=%v", count, oldest)
	}
}

func TestServiceEnginePanicBecomesSafeResult(t *testing.T) {
	s := NewService(testLoader, measureFunc(func(context.Context, normalize.Node, Mode, Options) Measurement { panic("private-node-credential") }))
	t.Cleanup(s.Close)
	job, err := s.Start(context.Background(), "org", "user", probeRequest("one"))
	if err != nil {
		t.Fatal(err)
	}
	finished := waitFinished(t, s, "user", job.ID)
	measurement := finished.Results[0].Measurements[0]
	if finished.Status != "completed" || measurement.Status != "error" || measurement.Error != "node measurement failed" {
		t.Fatalf("panic leaked or left job active: %+v", finished)
	}
}

func TestServiceMeasurementTimeoutAllowsRemainingModes(t *testing.T) {
	s := NewService(testLoader, measureFunc(func(ctx context.Context, _ normalize.Node, mode Mode, _ Options) Measurement {
		if mode == ModePing {
			<-ctx.Done()
			return Measurement{Status: "error", Error: "engine timeout detail"}
		}
		return Measurement{Status: "success"}
	}))
	t.Cleanup(s.Close)
	job, err := s.Start(context.Background(), "org", "user", Request{NodeIDs: []string{"one"}, Options: Options{Modes: []Mode{ModePing, ModeTCPing}, TimeoutMS: 500}})
	if err != nil {
		t.Fatal(err)
	}
	finished := waitFinished(t, s, "user", job.ID)
	measurements := finished.Results[0].Measurements
	if finished.Status != "completed" || finished.Completed != 1 || len(measurements) != 2 || measurements[0].Status != "error" || measurements[0].Error != "measurement timed out" || measurements[1].Status != "success" {
		t.Fatalf("timed-out measurement stopped later modes: %+v", finished)
	}
}

func TestServiceCloseWaitsForMeasurementCleanup(t *testing.T) {
	started := make(chan struct{})
	cancelled := make(chan struct{})
	cleanupAllowed := make(chan struct{})
	var cleaned atomic.Bool
	var release sync.Once
	s := NewService(testLoader, measureFunc(func(ctx context.Context, _ normalize.Node, _ Mode, _ Options) Measurement {
		close(started)
		<-ctx.Done()
		close(cancelled)
		<-cleanupAllowed
		cleaned.Store(true)
		return Measurement{Status: "cancelled"}
	}))
	t.Cleanup(func() {
		release.Do(func() { close(cleanupAllowed) })
		s.Close()
	})
	job, err := s.Start(context.Background(), "org", "user", probeRequest("one"))
	if err != nil {
		t.Fatal(err)
	}
	waitSignal(t, started)
	closed := make(chan struct{})
	go func() {
		s.Close()
		close(closed)
	}()
	waitSignal(t, cancelled)
	select {
	case <-closed:
		t.Fatal("Close returned before measurement cleanup")
	case <-time.After(20 * time.Millisecond):
	}
	if _, err := s.Start(context.Background(), "org", "another", probeRequest("two")); !errors.Is(err, ErrClosed) {
		t.Fatalf("new job accepted while shutdown waits for cleanup: %v", err)
	}
	release.Do(func() { close(cleanupAllowed) })
	waitSignal(t, closed)
	if !cleaned.Load() {
		t.Fatal("Close returned before cleanup flag")
	}
	finished, err := s.Get("org", "user", job.ID)
	if err != nil || finished.Status != "cancelled" || finished.Completed != 1 {
		t.Fatalf("shutdown left job unfinished: %+v, %v", finished, err)
	}
}
