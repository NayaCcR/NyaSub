package probe

import "time"

type Mode string

const (
	ModePing     Mode = "ping"
	ModeTCPing   Mode = "tcping"
	ModeLatency  Mode = "latency"
	ModeDownload Mode = "download"
)

type Options struct {
	Modes           []Mode `json:"modes"`
	LatencyURL      string `json:"latency_url"`
	DownloadURL     string `json:"download_url"`
	TimeoutMS       int    `json:"timeout_ms"`
	DurationSeconds int    `json:"duration_seconds"`
	MaxBytes        int64  `json:"max_bytes"`
}

type Request struct {
	NodeIDs []string `json:"node_ids"`
	Options
}

type Measurement struct {
	Mode           Mode      `json:"mode"`
	Status         string    `json:"status"`
	LatencyMS      *float64  `json:"latency_ms,omitempty"`
	Bytes          int64     `json:"bytes,omitempty"`
	DurationMS     int64     `json:"duration_ms,omitempty"`
	BytesPerSecond *float64  `json:"bytes_per_second,omitempty"`
	Error          string    `json:"error,omitempty"`
	CheckedAt      time.Time `json:"checked_at"`
}

type NodeResult struct {
	NodeID       string        `json:"node_id"`
	Name         string        `json:"name"`
	Status       string        `json:"status"`
	Measurements []Measurement `json:"measurements"`
}

type Job struct {
	ID         string       `json:"id"`
	Status     string       `json:"status"`
	CreatedAt  time.Time    `json:"created_at"`
	FinishedAt *time.Time   `json:"finished_at,omitempty"`
	Total      int          `json:"total"`
	Completed  int          `json:"completed"`
	Options    Options      `json:"options"`
	Results    []NodeResult `json:"results"`
}

type Capability struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

type Capabilities struct {
	Ping     Capability `json:"ping"`
	TCPing   Capability `json:"tcping"`
	Latency  Capability `json:"latency"`
	Download Capability `json:"download"`
}

type EngineConfig struct {
	CorePath string
	WorkDir  string
}
