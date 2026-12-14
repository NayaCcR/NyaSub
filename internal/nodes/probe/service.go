package probe

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/nayaccr/nyasub/internal/source/normalize"
)

var (
	ErrNotFound = errors.New("probe job not found or expired")
	ErrBusy     = errors.New("another probe job is already running; wait or cancel it first")
	ErrClosed   = errors.New("probe service is shutting down")
)

type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

// Loader must check organization membership and return the effective node,
// including administrator overrides. Disabled nodes should return an error.
type Loader func(context.Context, string, string) (normalize.Node, error)

type Measurer interface {
	Measure(context.Context, normalize.Node, Mode, Options) Measurement
}

type ownedJob struct {
	job          Job
	organization string
	user         string
	cancel       context.CancelFunc
	active       bool
}

// Service holds only short-lived measurements in memory. Nodes and credentials
// are kept in the running workers, never included in a Job or retained afterwards.
type Service struct {
	mu           sync.Mutex
	jobs         map[string]*ownedJob
	loader       Loader
	engine       Measurer
	measureSlot  chan struct{}
	downloadSlot chan struct{}
	jobsDone     sync.WaitGroup
	closed       bool
	now          func() time.Time
}

func NewService(loader Loader, engine Measurer) *Service {
	return &Service{
		jobs: make(map[string]*ownedJob), loader: loader, engine: engine,
		measureSlot: make(chan struct{}, 4), downloadSlot: make(chan struct{}, 1), now: time.Now,
	}
}

func (s *Service) Start(ctx context.Context, organizationID, userID string, request Request) (Job, error) {
	if organizationID == "" || userID == "" {
		return Job{}, ErrNotFound
	}
	options, err := normalizeProbeOptions(request.Options)
	if err != nil {
		return Job{}, err
	}
	if len(request.NodeIDs) == 0 || len(request.NodeIDs) > 100 {
		return Job{}, &ValidationError{"select between 1 and 100 nodes"}
	}
	ids := make([]string, 0, len(request.NodeIDs))
	seen := make(map[string]bool)
	for _, id := range request.NodeIDs {
		id = strings.TrimSpace(id)
		if id == "" || len(id) > 128 {
			return Job{}, &ValidationError{"invalid node ID"}
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	// Fail early when saturated, then check again when publishing the job. The
	// loader runs without the mutex and ALL nodes pass before any network probe.
	s.mu.Lock()
	s.cleanLocked()
	err = s.canStartLocked(userID)
	s.mu.Unlock()
	if err != nil {
		return Job{}, err
	}
	nodes := make([]normalize.Node, len(ids))
	for i, id := range ids {
		if err := ctx.Err(); err != nil {
			return Job{}, err
		}
		node, err := s.loader(ctx, organizationID, id)
		if err != nil {
			// Loader errors may contain SQL, addresses or decrypted configuration.
			return Job{}, &ValidationError{"one or more selected nodes are unavailable, disabled, or outside this organization"}
		}
		nodes[i] = node
	}
	if err := ctx.Err(); err != nil {
		return Job{}, err
	}
	var randomID [16]byte
	if _, err := rand.Read(randomID[:]); err != nil {
		return Job{}, fmt.Errorf("generate probe job ID: %w", err)
	}
	// An HTTP request ending must not cancel the job; explicit cancellation and
	// this hard lifetime bound own the worker context instead.
	jobCtx, cancel := context.WithTimeout(context.Background(), time.Hour)
	job := Job{ID: hex.EncodeToString(randomID[:]), Status: "running", CreatedAt: s.now().UTC(), Total: len(ids), Options: options, Results: make([]NodeResult, len(ids))}
	for i, id := range ids {
		job.Results[i] = NodeResult{NodeID: id, Name: nodes[i].Name, Status: "queued", Measurements: []Measurement{}}
	}
	s.mu.Lock()
	s.cleanLocked()
	if err = s.canStartLocked(userID); err != nil {
		s.mu.Unlock()
		cancel()
		return Job{}, err
	}
	s.makeRoomLocked()
	owned := &ownedJob{job: job, organization: organizationID, user: userID, cancel: cancel, active: true}
	s.jobs[job.ID] = owned
	// Close marks the service closed under the same mutex before waiting, so
	// no job may Add after shutdown begins or race Wait from a zero count.
	s.jobsDone.Add(1)
	result := copyJob(job)
	s.mu.Unlock()
	go s.run(jobCtx, owned, nodes)
	return result, nil
}

func (s *Service) Get(organizationID, userID, jobID string) (Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cleanLocked()
	owned, ok := s.jobs[jobID]
	if !ok || owned.organization != organizationID || owned.user != userID {
		return Job{}, ErrNotFound
	}
	return copyJob(owned.job), nil
}

func (s *Service) Cancel(organizationID, userID, jobID string) (Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cleanLocked()
	owned, ok := s.jobs[jobID]
	if !ok || owned.organization != organizationID || owned.user != userID {
		return Job{}, ErrNotFound
	}
	if owned.active {
		owned.job.Status = "cancelling"
		owned.cancel()
	}
	return copyJob(owned.job), nil
}

func (s *Service) Close() {
	s.mu.Lock()
	s.closed = true
	for _, owned := range s.jobs {
		if owned.active {
			owned.job.Status = "cancelling"
			owned.cancel()
		}
	}
	s.mu.Unlock()
	// Proxy-core processes and their temporary credential files are cleaned by
	// the measurement workers. Do not let server shutdown outlive that cleanup.
	s.jobsDone.Wait()
}

func (s *Service) canStartLocked(userID string) error {
	if s.closed {
		return ErrClosed
	}
	active := 0
	for _, owned := range s.jobs {
		if owned.active {
			active++
			if owned.user == userID {
				return ErrBusy
			}
		}
	}
	if active >= 2 {
		return ErrBusy
	}
	return nil
}

func (s *Service) cleanLocked() {
	cutoff := s.now().Add(-time.Hour)
	for id, owned := range s.jobs {
		if !owned.active && owned.job.FinishedAt != nil && owned.job.FinishedAt.Before(cutoff) {
			delete(s.jobs, id)
		}
	}
}

func (s *Service) makeRoomLocked() {
	for len(s.jobs) >= 100 {
		var oldestID string
		var oldest time.Time
		for id, owned := range s.jobs {
			if !owned.active && (oldestID == "" || owned.job.CreatedAt.Before(oldest)) {
				oldestID, oldest = id, owned.job.CreatedAt
			}
		}
		if oldestID == "" {
			return
		}
		delete(s.jobs, oldestID)
	}
}

func (s *Service) run(ctx context.Context, owned *ownedJob, nodes []normalize.Node) {
	defer s.jobsDone.Done()
	defer owned.cancel()
	var workers sync.WaitGroup
	indices := make(chan int)
	for worker := 0; worker < min(4, len(nodes)); worker++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for i := range indices {
				s.runNode(ctx, owned, i, nodes[i])
			}
		}()
	}
	for i := range nodes {
		indices <- i
	}
	close(indices)
	workers.Wait()
	s.mu.Lock()
	owned.active = false
	finished := s.now().UTC()
	owned.job.FinishedAt = &finished
	owned.job.Status = "completed"
	if ctx.Err() != nil {
		owned.job.Status = "cancelled"
	}
	s.mu.Unlock()
}

func (s *Service) runNode(ctx context.Context, owned *ownedJob, index int, node normalize.Node) {
	s.mu.Lock()
	owned.job.Results[index].Status = "running"
	options := owned.job.Options
	s.mu.Unlock()
	for _, mode := range options.Modes {
		measurement := s.measure(ctx, node, mode, options)
		s.mu.Lock()
		owned.job.Results[index].Measurements = append(owned.job.Results[index].Measurements, measurement)
		s.mu.Unlock()
	}
	s.mu.Lock()
	row := &owned.job.Results[index]
	row.Status = "completed"
	for _, measurement := range row.Measurements {
		if measurement.Status == "cancelled" {
			row.Status = "cancelled"
			break
		}
	}
	owned.job.Completed++
	s.mu.Unlock()
}

func (s *Service) measure(ctx context.Context, node normalize.Node, mode Mode, options Options) (result Measurement) {
	result = Measurement{Mode: mode, Status: "cancelled", CheckedAt: s.now().UTC()}
	if ctx.Err() != nil {
		return result
	}
	if string(mode) == "download" {
		select {
		case s.downloadSlot <- struct{}{}:
			defer func() { <-s.downloadSlot }()
		case <-ctx.Done():
			return result
		}
	}
	select {
	case s.measureSlot <- struct{}{}:
		defer func() { <-s.measureSlot }()
	case <-ctx.Done():
		return result
	}
	if ctx.Err() != nil {
		return result
	}
	timeout := time.Duration(options.TimeoutMS) * time.Millisecond
	if string(mode) == "download" {
		timeout += time.Duration(options.DurationSeconds) * time.Second
	}
	measureCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	defer func() {
		if recover() != nil {
			result = Measurement{Mode: mode, Status: "error", Error: "node measurement failed", CheckedAt: s.now().UTC()}
		}
	}()
	result = s.engine.Measure(measureCtx, node, mode, options)
	result.Mode = mode
	if result.CheckedAt.IsZero() {
		result.CheckedAt = s.now().UTC()
	}
	if ctx.Err() != nil {
		result.Status, result.Error = "cancelled", ""
	} else if measureCtx.Err() != nil && result.Status != "success" {
		result.Status, result.Error = "error", "measurement timed out"
	}
	return result
}

func copyJob(job Job) Job {
	job.Options.Modes = append([]Mode(nil), job.Options.Modes...)
	job.Results = append([]NodeResult(nil), job.Results...)
	if job.FinishedAt != nil {
		finished := *job.FinishedAt
		job.FinishedAt = &finished
	}
	for i := range job.Results {
		job.Results[i].Measurements = append([]Measurement{}, job.Results[i].Measurements...)
		for j := range job.Results[i].Measurements {
			measurement := &job.Results[i].Measurements[j]
			if measurement.LatencyMS != nil {
				value := *measurement.LatencyMS
				measurement.LatencyMS = &value
			}
			if measurement.BytesPerSecond != nil {
				value := *measurement.BytesPerSecond
				measurement.BytesPerSecond = &value
			}
		}
	}
	return job
}

func normalizeProbeOptions(options Options) (Options, error) {
	if len(options.Modes) == 0 {
		options.Modes = []Mode{ModePing, ModeTCPing}
	}
	if len(options.Modes) > 4 {
		return Options{}, &ValidationError{"select at most four measurement modes"}
	}
	modes := make([]Mode, 0, len(options.Modes))
	seen := map[Mode]bool{}
	for _, mode := range options.Modes {
		switch string(mode) {
		case "ping", "tcping", "latency", "download":
		default:
			return Options{}, &ValidationError{"unsupported measurement mode"}
		}
		if !seen[mode] {
			seen[mode] = true
			modes = append(modes, mode)
		}
	}
	options.Modes = modes
	if options.TimeoutMS == 0 {
		options.TimeoutMS = 5000
	}
	if options.TimeoutMS < 500 || options.TimeoutMS > 30000 {
		return Options{}, &ValidationError{"timeout_ms must be between 500 and 30000"}
	}
	if options.DurationSeconds == 0 {
		options.DurationSeconds = 10
	}
	if options.DurationSeconds < 1 || options.DurationSeconds > 30 {
		return Options{}, &ValidationError{"duration_seconds must be between 1 and 30"}
	}
	if options.MaxBytes == 0 {
		options.MaxBytes = 64 * 1024 * 1024
	}
	if options.MaxBytes < 1024*1024 || options.MaxBytes > 256*1024*1024 {
		return Options{}, &ValidationError{"max_bytes must be between 1048576 and 268435456"}
	}
	if options.LatencyURL == "" {
		options.LatencyURL = "https://www.gstatic.com/generate_204"
	}
	for _, target := range []struct {
		value    string
		required bool
	}{
		{options.LatencyURL, seen[Mode("latency")]},
		{options.DownloadURL, seen[Mode("download")]},
	} {
		if !target.required {
			continue
		}
		if len(target.value) > 4096 || ValidateURL(target.value) != nil {
			return Options{}, &ValidationError{"test URLs must be HTTP(S) addresses without credentials or fragments; download mode requires a file URL"}
		}
	}
	return options, nil
}
