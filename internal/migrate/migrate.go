package migrate

import (
	"github.com/tracer-mohist/agent-cairn/internal/root"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
)

func Run(ws *root.Workspace, dryRun bool) (map[string]any, error) {
	current := ws.Config.SchemaVersion
	target := schema.SchemaVersion
	data := map[string]any{
		"from":    current,
		"to":      target,
		"dry_run": dryRun,
	}
	if current == target {
		data["status"] = "noop"
		data["message"] = "workspace already at current schema_version"
		return data, nil
	}
	if current > target {
		return data, schema.Incompatible("schema_too_new", "cannot migrate downward or from newer schema", map[string]any{
			"workspace": current, "cli": target,
		})
	}
	// v1 has no historical migrators yet; refuse rather than guess.
	return data, schema.Incompatible("migrate_unsupported", "no migrator available for this schema_version; restore compatible CLI or wait for supported migrate", map[string]any{
		"workspace": current, "cli": target,
	})
}
