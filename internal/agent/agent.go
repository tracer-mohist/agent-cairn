package agent

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/tracer-mohist/agent-cairn/internal/fsx"
	"github.com/tracer-mohist/agent-cairn/internal/root"
	"github.com/tracer-mohist/agent-cairn/internal/schema"

	"github.com/pelletier/go-toml/v2"
)

// Use is a cooperative resource declaration ([[uses]] on agent.toml).
type Use struct {
	Path          string `toml:"path"`
	Mode          string `toml:"mode"` // read | exclusive
	Purpose       string `toml:"purpose,omitempty"`
	ClaimedAt     string `toml:"claimed_at"`
	ExpiresAt     string `toml:"expires_at"`
	RenewedAt     string `toml:"renewed_at,omitempty"`
	ReleaseReason string `toml:"release_reason,omitempty"`
	State         string `toml:"state"` // active | stale | released
}

type Meta struct {
	SchemaVersion int                `toml:"schema_version"`
	ID            string             `toml:"id"`
	Role          string             `toml:"role"`
	Status        schema.AgentStatus `toml:"status"`
	JoinedAt      string             `toml:"joined_at"`
	LeftAt        string             `toml:"left_at,omitempty"`
	Uses          []Use              `toml:"uses,omitempty"`
}

func Dir(taskDir, agentID string) string {
	return filepath.Join(taskDir, schema.DirAgents, agentID)
}

func Read(taskDir, agentID string) (Meta, error) {
	b, err := os.ReadFile(filepath.Join(Dir(taskDir, agentID), schema.FileAgent))
	if err != nil {
		return Meta{}, err
	}
	var m Meta
	if err := toml.Unmarshal(b, &m); err != nil {
		return Meta{}, schema.Validation("agent_meta_invalid", err.Error(), nil)
	}
	return m, nil
}

func Write(taskDir string, m Meta) error {
	dir := Dir(taskDir, m.ID)
	if err := fsx.EnsureDir(dir, 0o755); err != nil {
		return err
	}
	b, err := toml.Marshal(m)
	if err != nil {
		return err
	}
	return fsx.WriteFileAtomic(filepath.Join(dir, schema.FileAgent), b, 0o644)
}

func List(taskDir string) ([]Meta, error) {
	base := filepath.Join(taskDir, schema.DirAgents)
	entries, err := os.ReadDir(base)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Meta
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		m, err := Read(taskDir, e.Name())
		if err != nil {
			continue
		}
		out = append(out, m)
	}
	return out, nil
}

func Joined(taskDir string) ([]Meta, error) {
	all, err := List(taskDir)
	if err != nil {
		return nil, err
	}
	var out []Meta
	for _, m := range all {
		if m.Status == schema.AgentJoined {
			out = append(out, m)
		}
	}
	return out, nil
}

func EnsureJoinedDirs(taskDir, agentID string) error {
	dir := Dir(taskDir, agentID)
	for _, sub := range []string{schema.DirScratch, schema.DirArtifacts} {
		if err := fsx.EnsureDir(filepath.Join(dir, sub), 0o755); err != nil {
			return err
		}
	}
	return nil
}

func CreateNew(taskDir, agentID, role string) (Meta, error) {
	if err := schema.ValidateID(agentID); err != nil {
		return Meta{}, schema.Validation("invalid_id", err.Error(), nil)
	}
	if role == "" {
		role = "member"
	}
	dir := Dir(taskDir, agentID)
	if fsx.Exists(filepath.Join(dir, schema.FileAgent)) {
		existing, err := Read(taskDir, agentID)
		if err != nil {
			return Meta{}, err
		}
		if existing.Status == schema.AgentJoined && existing.Role == role {
			return existing, nil // idempotent
		}
		if existing.Status == schema.AgentJoined && existing.Role != role {
			return Meta{}, schema.Conflict("role_conflict", fmt.Sprintf("agent %q already joined with role %q", agentID, existing.Role), map[string]any{
				"agent": agentID, "existing_role": existing.Role, "requested_role": role,
			})
		}
		// re-join after leave
		existing.Status = schema.AgentJoined
		existing.Role = role
		existing.JoinedAt = root.NowRFC3339()
		existing.LeftAt = ""
		if err := EnsureJoinedDirs(taskDir, agentID); err != nil {
			return Meta{}, err
		}
		if err := Write(taskDir, existing); err != nil {
			return Meta{}, err
		}
		return existing, nil
	}
	if err := fsx.EnsureDir(dir, 0o755); err != nil {
		return Meta{}, err
	}
	if err := EnsureJoinedDirs(taskDir, agentID); err != nil {
		return Meta{}, err
	}
	m := Meta{
		SchemaVersion: schema.SchemaVersion,
		ID:            agentID,
		Role:          role,
		Status:        schema.AgentJoined,
		JoinedAt:      root.NowRFC3339(),
	}
	if err := Write(taskDir, m); err != nil {
		return Meta{}, err
	}
	return m, nil
}

func Leave(taskDir, agentID string) (Meta, error) {
	m, err := Read(taskDir, agentID)
	if err != nil {
		if os.IsNotExist(err) {
			return Meta{}, schema.Operational("agent_not_found", fmt.Sprintf("agent %q not found", agentID), nil)
		}
		return Meta{}, err
	}
	if m.Status == schema.AgentLeft {
		return m, nil
	}
	m.Status = schema.AgentLeft
	m.LeftAt = root.NowRFC3339()
	if err := Write(taskDir, m); err != nil {
		return Meta{}, err
	}
	return m, nil
}

func SetRole(taskDir, agentID, role string) (Meta, error) {
	if role == "" {
		return Meta{}, schema.Usage("missing_role", "--role is required", nil)
	}
	m, err := Read(taskDir, agentID)
	if err != nil {
		if os.IsNotExist(err) {
			return Meta{}, schema.Operational("agent_not_found", fmt.Sprintf("agent %q not found", agentID), nil)
		}
		return Meta{}, err
	}
	m.Role = role
	if err := Write(taskDir, m); err != nil {
		return Meta{}, err
	}
	return m, nil
}
