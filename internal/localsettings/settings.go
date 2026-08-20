package localsettings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/gofrs/flock"

	"github.com/TONresistor/gocoon-agent/internal/access"
	"github.com/TONresistor/gocoon-agent/internal/moderation"
	"github.com/TONresistor/gocoon-agent/pkg/allowlist"
)

type Settings struct {
	Access       access.Policy     `json:"access"`
	TrustedUsers []allowlist.User  `json:"trusted_users"`
	Groups       []Group           `json:"groups"`
	Moderation   moderation.Config `json:"moderation"`
	Voice        VoiceSettings     `json:"voice"`
	Secretary    SecretarySettings `json:"secretary"`
}

type Group struct {
	ChatID      int64  `json:"chat_id"`
	Type        string `json:"type"`
	Title       string `json:"title,omitempty"`
	Username    string `json:"username,omitempty"`
	Status      string `json:"status,omitempty"`
	CanPost     bool   `json:"can_post,omitempty"`
	CanDelete   bool   `json:"can_delete,omitempty"`
	CanRestrict bool   `json:"can_restrict,omitempty"`
}

type VoiceSettings struct {
	TranscribeIncoming bool   `json:"transcribe_incoming"`
	ReplyMode          string `json:"reply_mode"`
	Voice              string `json:"voice"`
	MaxReplyChars      int    `json:"max_reply_chars"`
}

type SecretarySettings struct {
	Enabled      bool   `json:"enabled"`
	Connected    bool   `json:"connected"`
	UserChatID   int64  `json:"user_chat_id,omitempty"`
	Instructions string `json:"instructions"`
}

type trustedUsersFile struct {
	SchemaVersion int              `json:"schemaVersion"`
	Users         []allowlist.User `json:"users,omitempty"`
}

type groupsFile struct {
	Version int     `json:"version"`
	Groups  []Group `json:"groups,omitempty"`
}

func Load(dir string) (Settings, error) {
	settings := Settings{
		Access:     access.Policy{Version: access.Version, DM: access.Gate{Mode: access.ModeOff}, Group: access.GroupGate{Mode: access.ModeOff}},
		Moderation: moderation.Config{Version: 1, Groups: map[string]*moderation.Group{}},
		Voice:      VoiceSettings{ReplyMode: "off", Voice: "af_heart", MaxReplyChars: 600},
		Secretary:  SecretarySettings{Enabled: true},
	}
	if err := readJSONIfExists(filepath.Join(dir, "access.json"), &settings.Access); err != nil {
		return settings, err
	}
	var trusted trustedUsersFile
	if err := readJSONIfExists(filepath.Join(dir, "allowlist.json"), &trusted); err != nil {
		return settings, err
	}
	settings.TrustedUsers = trusted.Users
	var groups groupsFile
	if err := readJSONIfExists(filepath.Join(dir, "groups.json"), &groups); err != nil {
		return settings, err
	}
	settings.Groups = groups.Groups
	if err := readJSONIfExists(filepath.Join(dir, "moderation.json"), &settings.Moderation); err != nil {
		return settings, err
	}
	if settings.Moderation.Groups == nil {
		settings.Moderation.Groups = map[string]*moderation.Group{}
	}
	if err := readJSONIfExists(filepath.Join(dir, "voice.json"), &settings.Voice); err != nil {
		return settings, err
	}
	var secretary struct {
		Enabled    *bool `json:"enabled"`
		Connected  bool  `json:"connected"`
		UserChatID int64 `json:"user_chat_id"`
	}
	if err := readJSONIfExists(filepath.Join(dir, "secretary.json"), &secretary); err != nil {
		return settings, err
	}
	if secretary.Enabled != nil {
		settings.Secretary.Enabled = *secretary.Enabled
	}
	settings.Secretary.Connected = secretary.Connected
	settings.Secretary.UserChatID = secretary.UserChatID
	if body, err := os.ReadFile(filepath.Join(dir, "workspace", "SECRETARY.md")); err == nil {
		settings.Secretary.Instructions = strings.TrimSpace(string(body))
	} else if !errors.Is(err, fs.ErrNotExist) {
		return settings, err
	}
	Normalize(&settings)
	return settings, nil
}

func Validate(settings *Settings) []string {
	Normalize(settings)
	var problems []string
	validMode := func(mode string) bool {
		return mode == access.ModeOff || mode == access.ModeAllowlist || mode == access.ModeAll
	}
	if settings.Access.Version == 0 {
		settings.Access.Version = access.Version
	}
	if !validMode(settings.Access.DM.Mode) {
		problems = append(problems, "access.dm.mode must be off, allowlist, or all")
	}
	if !validMode(settings.Access.Group.Mode) {
		problems = append(problems, "access.group.mode must be off, allowlist, or all")
	}
	if settings.Access.Rate.PerUserHour < 0 {
		problems = append(problems, "access.rate.per_user_hour must not be negative")
	}
	seenUsers := map[int64]bool{}
	for _, user := range settings.TrustedUsers {
		if user.ID <= 0 {
			problems = append(problems, "trusted user IDs must be positive")
			break
		}
		if seenUsers[user.ID] {
			problems = append(problems, fmt.Sprintf("trusted user %d is duplicated", user.ID))
			break
		}
		seenUsers[user.ID] = true
	}
	switch settings.Voice.ReplyMode {
	case "off", "mirror", "always":
	default:
		problems = append(problems, "voice.reply_mode must be off, mirror, or always")
	}
	if settings.Voice.MaxReplyChars < 0 || settings.Voice.MaxReplyChars > 10000 {
		problems = append(problems, "voice.max_reply_chars must be between 0 and 10000")
	}
	if len([]byte(settings.Secretary.Instructions)) > 8*1024 {
		problems = append(problems, "secretary.instructions must be at most 8192 bytes")
	}
	if settings.Moderation.Version == 0 {
		settings.Moderation.Version = 1
	}
	return problems
}

func Normalize(settings *Settings) {
	if settings.Access.Group.Groups == nil {
		settings.Access.Group.Groups = []int64{}
	}
	if settings.TrustedUsers == nil {
		settings.TrustedUsers = []allowlist.User{}
	}
	if settings.Groups == nil {
		settings.Groups = []Group{}
	}
	if settings.Moderation.Groups == nil {
		settings.Moderation.Groups = map[string]*moderation.Group{}
	}
}

func Save(dir string, settings *Settings) error {
	if problems := Validate(settings); len(problems) > 0 {
		return fmt.Errorf("settings validation failed: %s", strings.Join(problems, "; "))
	}
	if err := os.MkdirAll(filepath.Join(dir, "workspace"), 0o700); err != nil {
		return err
	}
	settingsLock := flock.New(filepath.Join(dir, "settings.lock"))
	locked, err := settingsLock.TryLock()
	if err != nil {
		return fmt.Errorf("settings lock: %w", err)
	}
	if !locked {
		return errors.New("settings are being changed by another gocoon-agent process")
	}
	defer func() { _ = settingsLock.Unlock() }()

	type pendingFile struct {
		path string
		body []byte
	}
	values := []struct {
		name  string
		value any
	}{
		{"access.json", settings.Access},
		{"allowlist.json", trustedUsersFile{SchemaVersion: allowlist.CurrentSchemaVersion, Users: settings.TrustedUsers}},
		{"moderation.json", settings.Moderation},
		{"voice.json", settings.Voice},
		{"secretary.json", map[string]any{"enabled": settings.Secretary.Enabled, "connected": settings.Secretary.Connected, "user_chat_id": settings.Secretary.UserChatID}},
	}
	files := make([]pendingFile, 0, len(values)+1)
	for _, item := range values {
		body, err := json.MarshalIndent(item.value, "", "  ")
		if err != nil {
			return err
		}
		files = append(files, pendingFile{path: filepath.Join(dir, item.name), body: append(body, '\n')})
	}
	instructions := strings.TrimSpace(settings.Secretary.Instructions)
	if instructions != "" {
		instructions += "\n"
	}
	files = append(files, pendingFile{path: filepath.Join(dir, "workspace", "SECRETARY.md"), body: []byte(instructions)})

	type previousFile struct {
		body   []byte
		exists bool
	}
	previous := make(map[string]previousFile, len(files))
	for _, file := range files {
		body, err := os.ReadFile(file.path)
		switch {
		case err == nil:
			previous[file.path] = previousFile{body: body, exists: true}
		case errors.Is(err, fs.ErrNotExist):
			previous[file.path] = previousFile{}
		default:
			return err
		}
	}
	written := make([]string, 0, len(files))
	for _, file := range files {
		if err := WriteAtomic(file.path, file.body); err != nil {
			for index := len(written) - 1; index >= 0; index-- {
				path := written[index]
				old := previous[path]
				if old.exists {
					_ = WriteAtomic(path, old.body)
				} else {
					_ = os.Remove(path)
				}
			}
			return err
		}
		written = append(written, file.path)
	}
	return nil
}

func readJSONIfExists(path string, dst any) error {
	body, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}
	return nil
}

func WriteAtomic(path string, body []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(body); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
