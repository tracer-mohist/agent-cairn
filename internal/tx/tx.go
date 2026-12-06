package tx

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/tracer-mohist/agent-cairn/internal/fsx"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
)

type Status string

const (
	StatusPending    Status = "pending"
	StatusCommitted  Status = "committed"
	StatusRolledBack Status = "rolled_back"
)

type Record struct {
	ID        string         `json:"id"`
	Op        string         `json:"op"`
	Status    Status         `json:"status"`
	Stage     string         `json:"stage"`
	CreatedAt string         `json:"created_at"`
	UpdatedAt string         `json:"updated_at"`
	Payload   map[string]any `json:"payload"`
}

func Dir(root string) string {
	return filepath.Join(root, schema.DirLayout, schema.DirTx)
}

func pathFor(root, id string) string {
	return filepath.Join(Dir(root), id+".json")
}

func Begin(root, op string, payload map[string]any) (*Record, error) {
	if err := fsx.EnsureDir(Dir(root), 0o755); err != nil {
		return nil, err
	}
	id := fmt.Sprintf("%d-%s", time.Now().UnixNano(), op)
	now := time.Now().UTC().Format(time.RFC3339)
	rec := &Record{
		ID:        id,
		Op:        op,
		Status:    StatusPending,
		Stage:     "started",
		CreatedAt: now,
		UpdatedAt: now,
		Payload:   payload,
	}
	if err := Save(root, rec); err != nil {
		return nil, err
	}
	return rec, nil
}

func Save(root string, rec *Record) error {
	rec.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return fsx.WriteFileAtomic(pathFor(root, rec.ID), b, 0o644)
}

func Commit(root string, rec *Record) error {
	rec.Status = StatusCommitted
	rec.Stage = "committed"
	return Save(root, rec)
}

func Rollback(root string, rec *Record) error {
	rec.Status = StatusRolledBack
	rec.Stage = "rolled_back"
	return Save(root, rec)
}

func ListPending(root string) ([]*Record, error) {
	dir := Dir(root)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []*Record
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var rec Record
		if err := json.Unmarshal(b, &rec); err != nil {
			continue
		}
		if rec.Status == StatusPending {
			out = append(out, &rec)
		}
	}
	return out, nil
}

func SetStage(root string, rec *Record, stage string) error {
	rec.Stage = stage
	return Save(root, rec)
}
