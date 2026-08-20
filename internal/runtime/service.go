package runtime

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

const defaultLogCapacity = 128

var (
	ErrNoRuntime      = errors.New("runtime: no runtime configured")
	ErrAlreadyRunning = errors.New("runtime: already running")
	ErrNotRunning     = errors.New("runtime: not running")
)

type State string

const (
	StateStopped  State = "stopped"
	StateStarting State = "starting"
	StateRunning  State = "running"
	StateStopping State = "stopping"
	StateError    State = "error"
)

type EventKind string

const (
	EventState EventKind = "state"
	EventInfo  EventKind = "info"
	EventError EventKind = "error"
)

type Event struct {
	Time    time.Time `json:"time"`
	Kind    EventKind `json:"kind"`
	State   State     `json:"state,omitempty"`
	Message string    `json:"message,omitempty"`
	Err     string    `json:"error,omitempty"`
}

type Status struct {
	State     State     `json:"state"`
	StartedAt time.Time `json:"started_at,omitempty"`
	StoppedAt time.Time `json:"stopped_at,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
	LastError string    `json:"last_error,omitempty"`
	Events    []Event   `json:"events,omitempty"`
}

type EventSink interface {
	Emit(Event)
}

type Starter interface {
	Start(context.Context, EventSink) error
}

type Stopper interface {
	Stop(context.Context) error
}

type Runtime interface {
	Starter
	Stopper
}

type Config struct {
	Runtime     Runtime
	LogCapacity int
}

type Service struct {
	runtime Runtime
	logs    *LogBuffer

	opMu sync.Mutex
	mu   sync.RWMutex

	state     State
	startedAt time.Time
	stoppedAt time.Time
	updatedAt time.Time
	lastError string
}

func New(cfg Config) *Service {
	capacity := cfg.LogCapacity
	if capacity <= 0 {
		capacity = defaultLogCapacity
	}
	now := time.Now()
	return &Service{
		runtime:   cfg.Runtime,
		logs:      NewLogBuffer(capacity),
		state:     StateStopped,
		updatedAt: now,
		stoppedAt: now,
	}
}

func (s *Service) Start(ctx context.Context) error {
	if s.runtime == nil {
		return ErrNoRuntime
	}

	s.opMu.Lock()
	defer s.opMu.Unlock()

	if !s.canStart() {
		return ErrAlreadyRunning
	}
	s.transition(StateStarting, "runtime starting", "")

	if err := s.runtime.Start(ctx, s); err != nil {
		s.transition(StateError, "runtime start failed", err.Error())
		return fmt.Errorf("runtime start: %w", err)
	}

	s.mu.Lock()
	s.startedAt = time.Now()
	s.stoppedAt = time.Time{}
	s.mu.Unlock()
	s.transition(StateRunning, "runtime running", "")
	return nil
}

func (s *Service) Stop(ctx context.Context) error {
	if s.runtime == nil {
		return ErrNoRuntime
	}

	s.opMu.Lock()
	defer s.opMu.Unlock()

	if !s.canStop() {
		return ErrNotRunning
	}
	s.transition(StateStopping, "runtime stopping", "")

	if err := s.runtime.Stop(ctx); err != nil {
		s.transition(StateError, "runtime stop failed", err.Error())
		return fmt.Errorf("runtime stop: %w", err)
	}

	s.mu.Lock()
	s.stoppedAt = time.Now()
	s.mu.Unlock()
	s.transition(StateStopped, "runtime stopped", "")
	return nil
}

func (s *Service) Status() Status {
	s.mu.RLock()
	status := Status{
		State:     s.state,
		StartedAt: s.startedAt,
		StoppedAt: s.stoppedAt,
		UpdatedAt: s.updatedAt,
		LastError: s.lastError,
	}
	s.mu.RUnlock()
	status.Events = s.logs.Snapshot()
	return status
}

func (s *Service) Emit(event Event) {
	if event.Time.IsZero() {
		event.Time = time.Now()
	}

	s.mu.Lock()
	if event.State == "" {
		event.State = s.state
	}
	if event.Kind == EventError && event.Err != "" {
		s.lastError = event.Err
		s.updatedAt = event.Time
	}
	s.mu.Unlock()

	s.logs.Append(event)
}

func (s *Service) canStart() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state == StateStopped || s.state == StateError
}

func (s *Service) canStop() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state == StateRunning
}

func (s *Service) transition(state State, message, errText string) {
	now := time.Now()
	kind := EventState
	if errText != "" {
		kind = EventError
	}

	s.mu.Lock()
	s.state = state
	s.updatedAt = now
	s.lastError = errText
	s.mu.Unlock()

	s.logs.Append(Event{
		Time:    now,
		Kind:    kind,
		State:   state,
		Message: message,
		Err:     errText,
	})
}
