package permissions

import (
	"encoding/json"
	"fmt"
)

const CurrentSchemaVersion = 1

type file struct {
	SchemaVersion int                        `json:"schemaVersion"`
	Tools         map[string]json.RawMessage `json:"tools,omitempty"`
}

func migrate(f file) (file, error) {
	if f.SchemaVersion == 0 {

		f.SchemaVersion = 1
	}
	for f.SchemaVersion < CurrentSchemaVersion {
		switch f.SchemaVersion {
		default:
			return f, fmt.Errorf("permissions: no migrator for schemaVersion %d", f.SchemaVersion)
		}
	}
	if f.SchemaVersion > CurrentSchemaVersion {
		return f, fmt.Errorf("permissions: file schemaVersion %d is newer than this binary supports (%d) — upgrade gocoon-agent",
			f.SchemaVersion, CurrentSchemaVersion)
	}
	return f, nil
}
