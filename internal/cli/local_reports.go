package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/TONresistor/gocoon-agent/internal/bot"
)

type localStateReporter struct {
	dir string
	mu  sync.Mutex
}

func newLocalStateReporter(dir string) *localStateReporter { return &localStateReporter{dir: dir} }

type localGroupRecord struct {
	ChatID      int64  `json:"chat_id"`
	Type        string `json:"type"`
	Title       string `json:"title,omitempty"`
	Username    string `json:"username,omitempty"`
	Status      string `json:"status,omitempty"`
	CanPost     bool   `json:"can_post,omitempty"`
	CanDelete   bool   `json:"can_delete,omitempty"`
	CanRestrict bool   `json:"can_restrict,omitempty"`
}

func (r *localStateReporter) ReportMembership(_ context.Context, event bot.MyChatMemberEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	path := filepath.Join(r.dir, "groups.json")
	state := struct {
		Version int                `json:"version"`
		Groups  []localGroupRecord `json:"groups,omitempty"`
	}{Version: 1}
	if body, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(body, &state)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	next := localGroupRecord{
		ChatID: event.ChatID, Type: string(event.ChatType), Title: event.Title,
		Username: event.Username, Status: event.Status, CanPost: event.CanPost,
		CanDelete: event.CanDelete, CanRestrict: event.CanRestrict,
	}
	found := false
	for i := range state.Groups {
		if state.Groups[i].ChatID == event.ChatID {
			state.Groups[i] = next
			found = true
			break
		}
	}
	if !found {
		state.Groups = append(state.Groups, next)
	}
	sort.Slice(state.Groups, func(i, j int) bool { return state.Groups[i].ChatID < state.Groups[j].ChatID })
	return writeLocalJSON(path, state)
}

func (r *localStateReporter) ReportSecretary(_ context.Context, connected bool, userChatID int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	path := filepath.Join(r.dir, "secretary.json")
	state := struct {
		Enabled    *bool `json:"enabled,omitempty"`
		Connected  bool  `json:"connected"`
		UserChatID int64 `json:"user_chat_id,omitempty"`
	}{Connected: connected, UserChatID: userChatID}
	if body, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(body, &state)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	state.Connected = connected
	state.UserChatID = userChatID
	return writeLocalJSON(path, state)
}

func writeLocalJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	body, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".local-state-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer func() { _ = os.Remove(name) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(body, '\n')); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
