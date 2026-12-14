package benchmark

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"
	"widebench/internal/adapter"
	"widebench/internal/store"
)

// ActiveStatus describes the currently executing (or idle) benchmark for Live Monitoring & Overview.
type ActiveStatus struct {
	Running        bool                       `json:"running"`
	ExperimentID   string                     `json:"experiment_id,omitempty"`
	ConnectionID   string                     `json:"connection_id,omitempty"`
	ConnectionName string                     `json:"connection_name,omitempty"`
	DBType         adapter.DatabaseType       `json:"db_type,omitempty"`
	TestCase       string                     `json:"test_case,omitempty"`
	WorkloadType   string                     `json:"workload_type,omitempty"`
	StartedAt      time.Time                  `json:"started_at,omitempty"`
	Samples        []store.ExperimentSample   `json:"samples,omitempty"`
	FaultEvents    []store.FaultEvent         `json:"fault_events,omitempty"`
	Logs           []string                   `json:"logs,omitempty"`
}

// StreamEvent is pushed to SSE subscribers on /api/benchmarks/stream.
type StreamEvent struct {
	Type   string `json:"type"` // sample, log, fault_event, completed, status
	Data   any    `json:"data"`
}

// RunManager coordinates active benchmark execution, SSE broadcasting, and operator controls.
type RunManager struct {
	mu           sync.RWMutex
	store        *store.Store
	engine       *Engine
	running      bool
	active       ActiveStatus
	cancelFn     context.CancelFunc
	rebalanceCh  chan *adapter.ClusterInfo
	activeConn   adapter.ConnectionConfig
	subscribers  map[chan StreamEvent]struct{}
}

// NewRunManager creates a RunManager backed by Store and Engine.
func NewRunManager(st *store.Store, eng *Engine) *RunManager {
	return &RunManager{
		store:       st,
		engine:      eng,
		subscribers: make(map[chan StreamEvent]struct{}),
	}
}

// Start launches a benchmark asynchronously in the background.
func (m *RunManager) Start(cfg BenchmarkConfig) (ActiveStatus, error) {
	if err := cfg.Validate(); err != nil {
		return ActiveStatus{}, err
	}

	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return ActiveStatus{}, errors.New("a benchmark is already running; stop it before starting another")
	}

	conn, err := m.store.GetConnectionWithSecret(cfg.ConnectionID)
	if err != nil {
		m.mu.Unlock()
		return ActiveStatus{}, fmt.Errorf("load connection %q: %w", cfg.ConnectionID, err)
	}
	ad, err := adapter.NewAdapter(conn)
	if err != nil {
		m.mu.Unlock()
		return ActiveStatus{}, err
	}

	expID := newExpID()
	ctx, cancel := context.WithCancel(context.Background())
	rebalCh := make(chan *adapter.ClusterInfo, 1)

	m.running = true
	m.cancelFn = cancel
	m.rebalanceCh = rebalCh
	m.activeConn = conn
	m.active = ActiveStatus{
		Running:        true,
		ExperimentID:   expID,
		ConnectionID:   conn.ID,
		ConnectionName: conn.Name,
		DBType:         conn.DBType,
		TestCase:       cfg.TestCase,
		WorkloadType:   cfg.WorkloadType,
		StartedAt:      time.Now().UTC(),
		Samples:        []store.ExperimentSample{},
		FaultEvents:    []store.FaultEvent{},
		Logs:           []string{},
	}
	snapshot := m.active
	m.mu.Unlock()

	m.broadcast(StreamEvent{Type: "status", Data: snapshot})

	go func() {
		exp, _ := m.engine.Run(ctx, RunInput{
			ExperimentID:     expID,
			ConnConfig:       conn,
			Adapter:          ad,
			BenchConfig:      cfg,
			RebalanceAfterCh: rebalCh,
			OnSample: func(s store.ExperimentSample) {
				m.mu.Lock()
				m.active.Samples = append(m.active.Samples, s)
				m.mu.Unlock()
				m.broadcast(StreamEvent{Type: "sample", Data: s})
			},
			OnLog: func(line string) {
				m.mu.Lock()
				m.active.Logs = append(m.active.Logs, line)
				m.mu.Unlock()
				m.broadcast(StreamEvent{Type: "log", Data: line})
			},
			FaultEventsFn: func() []store.FaultEvent {
				m.mu.RLock()
				defer m.mu.RUnlock()
				cp := make([]store.FaultEvent, len(m.active.FaultEvents))
				copy(cp, m.active.FaultEvents)
				return cp
			},
		})

		if saveErr := func() error {
			_, e := m.store.SaveExperiment(exp)
			return e
		}(); saveErr != nil {
			m.broadcast(StreamEvent{Type: "log", Data: fmt.Sprintf("Failed to save experiment: %v", saveErr)})
		}

		m.mu.Lock()
		m.running = false
		m.cancelFn = nil
		m.rebalanceCh = nil
		m.active.Running = false
		m.mu.Unlock()

		m.broadcast(StreamEvent{Type: "completed", Data: exp})
	}()

	return snapshot, nil
}

// Stop cancels the currently active benchmark gracefully.
func (m *RunManager) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.running || m.cancelFn == nil {
		return errors.New("no active benchmark is running")
	}
	m.cancelFn()
	return nil
}

// Status returns a copy of the current active benchmark state.
func (m *RunManager) Status() ActiveStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	cp := m.active
	cp.Samples = append([]store.ExperimentSample(nil), m.active.Samples...)
	cp.FaultEvents = append([]store.FaultEvent(nil), m.active.FaultEvents...)
	cp.Logs = append([]string(nil), m.active.Logs...)
	return cp
}

// RecordFaultEvent logs an operator-confirmed node_unavailable or node_restored marker for TC08.
func (m *RunManager) RecordFaultEvent(eventType, targetNode, note, confirmedBy string) (store.FaultEvent, error) {
	if eventType != "node_unavailable" && eventType != "node_restored" {
		return store.FaultEvent{}, fmt.Errorf("invalid event_type %q", eventType)
	}
	if confirmedBy == "" {
		return store.FaultEvent{}, errors.New("operator confirmation is required before recording fault tolerance action")
	}
	m.mu.Lock()
	if !m.running {
		m.mu.Unlock()
		return store.FaultEvent{}, errors.New("no active benchmark is running")
	}
	ev := store.FaultEvent{
		ID:           newExpID(),
		EventType:    eventType,
		TargetNode:   targetNode,
		OperatorNote: note,
		ConfirmedBy:  confirmedBy,
		Timestamp:    time.Now().UTC(),
	}
	m.active.FaultEvents = append(m.active.FaultEvents, ev)
	m.mu.Unlock()

	m.broadcast(StreamEvent{Type: "fault_event", Data: ev})
	return ev, nil
}

// CaptureRebalanceSnapshot refreshes live ClusterInfo and completes an awaiting TC10 experiment.
func (m *RunManager) CaptureRebalanceSnapshot(ctx context.Context) (*adapter.ClusterInfo, error) {
	m.mu.RLock()
	running := m.running
	conn := m.activeConn
	ch := m.rebalanceCh
	m.mu.RUnlock()

	if !running || ch == nil {
		return nil, errors.New("no active rebalancing experiment")
	}
	ad, err := adapter.NewAdapter(conn)
	if err != nil {
		return nil, err
	}
	if err := ad.Connect(ctx); err != nil {
		return nil, err
	}
	defer ad.Disconnect()

	info, err := ad.GetClusterInfo(ctx)
	if err != nil {
		return nil, err
	}
	select {
	case ch <- &info:
	default:
	}
	return &info, nil
}

// Subscribe registers an SSE subscriber channel.
func (m *RunManager) Subscribe() (chan StreamEvent, func()) {
	ch := make(chan StreamEvent, 64)
	m.mu.Lock()
	m.subscribers[ch] = struct{}{}
	m.mu.Unlock()

	unsub := func() {
		m.mu.Lock()
		delete(m.subscribers, ch)
		close(ch)
		m.mu.Unlock()
	}
	return ch, unsub
}

func (m *RunManager) broadcast(ev StreamEvent) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for ch := range m.subscribers {
		select {
		case ch <- ev:
		default:
			// Drop if a slow browser client lags behind 1s intervals.
		}
	}
}

func newExpID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("exp_%d_%s", time.Now().UTC().Unix(), hex.EncodeToString(b[:]))
}

