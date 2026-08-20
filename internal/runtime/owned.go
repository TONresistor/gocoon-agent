package runtime

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/gofrs/flock"
)

var ErrOwnedElsewhere = errors.New("runtime: another gocoon-agent process is already running the agent")

type OwnedService struct {
	service *Service
	lock    *flock.Flock

	mu     sync.Mutex
	locked bool
}

func NewOwnedService(service *Service, lockPath string) *OwnedService {
	return &OwnedService{service: service, lock: flock.New(lockPath)}
}

func (s *OwnedService) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return ErrAlreadyRunning
	}
	locked, err := s.lock.TryLock()
	if err != nil {
		return fmt.Errorf("runtime lock: %w", err)
	}
	if !locked {
		return ErrOwnedElsewhere
	}
	s.locked = true
	if err := s.service.Start(ctx); err != nil {
		s.release()
		return err
	}
	return nil
}

func (s *OwnedService) Stop(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.locked {
		return ErrNotRunning
	}
	if err := s.service.Stop(ctx); err != nil {
		return err
	}
	s.release()
	return nil
}

func (s *OwnedService) Status() Status {
	return s.service.Status()
}

func (s *OwnedService) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.locked {
		return nil
	}
	s.release()
	return nil
}

func (s *OwnedService) release() {
	_ = s.lock.Unlock()
	s.locked = false
}
