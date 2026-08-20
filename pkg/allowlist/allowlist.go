package allowlist

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

const CurrentSchemaVersion = 1

type User struct {
	ID        int64  `json:"id"`
	Username  string `json:"username,omitempty"`
	FirstName string `json:"first_name,omitempty"`
	AddedAt   string `json:"added_at,omitempty"`
}

type file struct {
	SchemaVersion int    `json:"schemaVersion"`
	Users         []User `json:"users,omitempty"`
}

type Allowlist struct {
	ids map[int64]struct{}
}

func Empty() *Allowlist {
	return &Allowlist{ids: map[int64]struct{}{}}
}

func Load(path string) (*Allowlist, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Empty(), nil
		}
		return nil, fmt.Errorf("allowlist: read %s: %w", path, err)
	}
	var f file
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("allowlist: parse %s: %w", path, err)
	}
	if f.SchemaVersion == 0 {
		f.SchemaVersion = 1
	}
	if f.SchemaVersion > CurrentSchemaVersion {
		return nil, fmt.Errorf("allowlist: file schemaVersion %d > supported %d (upgrade gocoon-agent)",
			f.SchemaVersion, CurrentSchemaVersion)
	}
	out := Empty()
	for _, u := range f.Users {
		if u.ID > 0 {
			out.ids[u.ID] = struct{}{}
		}
	}
	return out, nil
}

func (a *Allowlist) Contains(userID int64) bool {
	if a == nil {
		return false
	}
	_, ok := a.ids[userID]
	return ok
}

func (a *Allowlist) Len() int {
	if a == nil {
		return 0
	}
	return len(a.ids)
}
