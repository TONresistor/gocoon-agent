package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type runUI struct {
	debug bool
	seen  map[string]struct{}
	mu    sync.Mutex
}

func newRunUI(debug bool) *runUI {
	return &runUI{debug: debug, seen: make(map[string]struct{})}
}

func (u *runUI) Header(logPath string) {
	if u == nil {
		return
	}
	printCLIBanner()
	fmt.Println()
	if u.debug {
		fmt.Println(setupTitleStyle.Render("gocoon-agent start") + setupDimStyle.Render("  debug logs enabled"))
		return
	}
	fmt.Println(setupTitleStyle.Render("gocoon-agent is starting"))
	fmt.Println("  " + setupDimStyle.Render("raw logs: "+logPath))
	fmt.Println()
}

func (u *runUI) Step(message string) {
	if u == nil || u.debug {
		return
	}
	fmt.Println("  " + setupTitleStyle.Render("›") + " " + setupDimStyle.Render(message))
}

func (u *runUI) OK(message string) {
	if u == nil || u.debug {
		return
	}
	fmt.Println("  " + setupOKStyle.Render("✓") + " " + message)
}

func (u *runUI) Warn(message string) {
	if u == nil || u.debug {
		return
	}
	fmt.Println("  " + setupWarnStyle.Render("!") + " " + setupWarnStyle.Render(message))
}

func (u *runUI) Ready() {
	if u == nil || u.debug {
		return
	}
	fmt.Println()
	fmt.Println(setupOKStyle.Render("Bot is running.") + setupDimStyle.Render(" Press Ctrl+C to stop."))
}

func (u *runUI) emitOnce(key, message string) {
	if u == nil {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if _, ok := u.seen[key]; ok {
		return
	}
	u.seen[key] = struct{}{}
	u.Step(message)
}

func (u *runUI) warnOnce(key, message string) {
	if u == nil {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if _, ok := u.seen[key]; ok {
		return
	}
	u.seen[key] = struct{}{}
	u.Warn(message)
}

func openRunLog(dataDir string, debug bool) (*os.File, io.Writer, string, error) {
	logDir := filepath.Join(dataDir, "logs")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		return nil, nil, "", fmt.Errorf("logs: mkdir: %w", err)
	}
	logPath := filepath.Join(logDir, "gocoon-agent.log")
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, nil, "", fmt.Errorf("logs: open: %w", err)
	}
	if debug {
		return f, io.MultiWriter(f, os.Stderr), logPath, nil
	}
	return f, f, logPath, nil
}

type cocoonLogFilter struct {
	dst io.Writer
	ui  *runUI

	mu  sync.Mutex
	buf []byte
}

func newCocoonLogFilter(dst io.Writer, ui *runUI) io.Writer {
	return &cocoonLogFilter{dst: dst, ui: ui}
}

func (w *cocoonLogFilter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.dst != nil {
		_, _ = w.dst.Write(p)
	}
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		line := string(w.buf[:i])
		w.buf = w.buf[i+1:]
		w.handleLine(line)
	}
	return len(p), nil
}

func (w *cocoonLogFilter) handleLine(line string) {
	if w.ui == nil || w.ui.debug {
		return
	}
	switch {
	case strings.Contains(line, "liteclient: ready"):
		w.ui.emitOnce("cocoon-wallet", "COCOON wallet loaded")
	case strings.Contains(line, "controlplane: listening"):
		w.ui.emitOnce("controlplane", "local inference API listening on 127.0.0.1:10000")
	case strings.Contains(line, "discovery: attempting live session"):
		w.ui.emitOnce("proxy-connect", "connecting to COCOON proxy...")
	case strings.Contains(line, "cocoon: client init prepared"):
		w.ui.emitOnce("channel-open", "opening COCOON payment channel...")
	case strings.Contains(line, "cocoon: register message broadcast"):
		w.ui.emitOnce("channel-register", "registering payment channel on TON...")
	case strings.Contains(line, "cocoon: top-up message broadcast"):
		w.ui.emitOnce("channel-fund", "funding payment channel...")
	case strings.Contains(line, "cocoon: session ready"):
		w.ui.emitOnce("session-ready", "COCOON session ready")
	case strings.Contains(line, "exitcode=1035"):

		w.ui.warnOnce("err-1035",
			"cocoon_wallet balance below 2 GRAM guard — top up the WALLET (not the client_sc) to recover")
	}
}
