package supervisor

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"
)

type Config struct {
	BinaryPath string
	ConfigPath string
	HealthURL  string
	StartGrace time.Duration
	Verbosity  int
	Logger     *slog.Logger
	BackoffCap time.Duration
	Stdout     io.Writer
	Stderr     io.Writer
}

type Supervisor struct {
	cfg Config

	mu      sync.Mutex
	cmd     *exec.Cmd
	running atomic.Bool
	stopped atomic.Bool

	doneCh chan struct{}
}

func New(cfg Config) *Supervisor {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.StartGrace == 0 {
		cfg.StartGrace = 30 * time.Second
	}
	if cfg.BackoffCap == 0 {
		cfg.BackoffCap = 60 * time.Second
	}
	return &Supervisor{cfg: cfg, doneCh: make(chan struct{})}
}

func (s *Supervisor) Start(ctx context.Context) error {
	inUse, err := healthEndpointInUse(s.cfg.HealthURL)
	if err != nil {
		return err
	}
	if inUse {
		return fmt.Errorf("supervisor: health endpoint %s is already in use", s.cfg.HealthURL)
	}
	if err := s.spawn(); err != nil {
		return err
	}
	if err := WaitReady(ctx, s.cfg.HealthURL, s.cfg.StartGrace); err != nil {

		s.signalKillChild()
		s.mu.Lock()
		cmd := s.cmd
		s.mu.Unlock()
		if cmd != nil {
			_ = cmd.Wait()
		}
		s.running.Store(false)
		return fmt.Errorf("supervisor: child not healthy: %w", err)
	}
	go s.watchdog()
	return nil
}

func (s *Supervisor) Stop() {
	if !s.stopped.CompareAndSwap(false, true) {
		return
	}
	s.signalKillChild()
	select {
	case <-s.doneCh:
	case <-time.After(5 * time.Second):
		s.cfg.Logger.Warn("supervisor: watchdog did not exit within 5s")
	}
}

func (s *Supervisor) IsRunning() bool { return s.running.Load() }

func (s *Supervisor) spawn() error {
	args := []string{"--config", s.cfg.ConfigPath}
	if s.cfg.Verbosity > 0 {
		args = append(args, fmt.Sprintf("-v%d", s.cfg.Verbosity))
	}
	cmd := exec.Command(s.cfg.BinaryPath, args...)
	cmd.Stdout = s.cfg.Stdout
	if cmd.Stdout == nil {
		cmd.Stdout = os.Stdout
	}
	cmd.Stderr = s.cfg.Stderr
	if cmd.Stderr == nil {
		cmd.Stderr = os.Stderr
	}
	cmd.SysProcAttr = sysProcAttr()

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("supervisor: start: %w", err)
	}
	s.mu.Lock()
	s.cmd = cmd
	s.mu.Unlock()
	s.running.Store(true)
	s.cfg.Logger.Info("supervisor: started gocoon-runner", "pid", cmd.Process.Pid)
	return nil
}

func (s *Supervisor) signalKillChild() {
	s.mu.Lock()
	cmd := s.cmd
	s.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return
	}
	killProcessGroup(cmd.Process)
}

func (s *Supervisor) watchdog() {
	defer close(s.doneCh)
	backoff := time.Second
	failures := 0

	for {

		s.mu.Lock()
		cmd := s.cmd
		s.mu.Unlock()
		if cmd == nil {
			return
		}
		_ = cmd.Wait()
		s.running.Store(false)
		if s.stopped.Load() {
			return
		}
		s.cfg.Logger.Warn("supervisor: child exited unexpectedly", "backoff", backoff)

		for {
			<-time.After(backoff)

			if err := s.spawn(); err != nil {
				failures++
				s.cfg.Logger.Error("supervisor: respawn failed",
					"err", err, "failures", failures)
				if failures >= 5 {
					s.cfg.Logger.Error("supervisor: too many failures, giving up")
					return
				}
				backoff = nextBackoff(backoff, s.cfg.BackoffCap)
				continue
			}

			ctx, cancel := context.WithTimeout(context.Background(), s.cfg.StartGrace)
			werr := WaitReady(ctx, s.cfg.HealthURL, s.cfg.StartGrace)
			cancel()
			if werr != nil {
				failures++
				s.cfg.Logger.Error("supervisor: respawn unhealthy",
					"err", werr, "failures", failures)
				s.signalKillChild()
				if failures >= 5 {
					s.cfg.Logger.Error("supervisor: too many failures, giving up")
					s.stopped.Store(true)
				}
				backoff = nextBackoff(backoff, s.cfg.BackoffCap)

				break
			}

			failures = 0
			backoff = time.Second
			break
		}
	}
}

func nextBackoff(cur, cap time.Duration) time.Duration {
	n := cur * 2
	if n > cap {
		return cap
	}
	return n
}
