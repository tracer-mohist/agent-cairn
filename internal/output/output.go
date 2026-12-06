package output

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/tracer-mohist/agent-cairn/internal/schema"
)

type Envelope struct {
	SchemaVersion int           `json:"schema_version"`
	OK            bool          `json:"ok"`
	Command       string        `json:"command"`
	Data          any           `json:"data"`
	Warnings      []string      `json:"warnings"`
	Error         *schema.Error `json:"error"`
}

type Printer struct {
	JSON    bool
	Stdout  io.Writer
	Stderr  io.Writer
	Command string
}

func New(jsonMode bool, command string) *Printer {
	return &Printer{
		JSON:    jsonMode,
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		Command: command,
	}
}

func (p *Printer) Success(data any, warnings []string) int {
	if warnings == nil {
		warnings = []string{}
	}
	if data == nil {
		data = map[string]any{}
	}
	if p.JSON {
		if err := json.NewEncoder(p.Stdout).Encode(Envelope{
			SchemaVersion: schema.SchemaVersion,
			OK:            true,
			Command:       p.Command,
			Data:          data,
			Warnings:      warnings,
			Error:         nil,
		}); err != nil {
			return schema.ExitInternal
		}
		return schema.ExitOK
	}
	if err := writeHuman(p.Stdout, data); err != nil {
		return schema.ExitInternal
	}
	for _, w := range warnings {
		if _, err := fmt.Fprintf(p.Stderr, "warning: %s\n", w); err != nil {
			return schema.ExitInternal
		}
	}
	return schema.ExitOK
}

func (p *Printer) Fail(err *schema.Error, data any) int {
	if err == nil {
		err = schema.Internal("unknown failure", nil)
	}
	if data == nil {
		data = map[string]any{}
	}
	if err.Changed {
		if dataMap, ok := data.(map[string]any); ok {
			dataMap["changed"] = true
		}
	}
	if p.JSON {
		if encErr := json.NewEncoder(p.Stdout).Encode(Envelope{
			SchemaVersion: schema.SchemaVersion,
			OK:            false,
			Command:       p.Command,
			Data:          data,
			Warnings:      []string{},
			Error:         err,
		}); encErr != nil {
			return schema.ExitInternal
		}
		return err.ExitCode
	}
	if _, werr := fmt.Fprintf(p.Stderr, "error: %s (%s)\n", err.Message, err.Code); werr != nil {
		return schema.ExitInternal
	}
	if err.Changed {
		if _, werr := fmt.Fprintf(p.Stderr, "note: some changes may have been applied\n"); werr != nil {
			return schema.ExitInternal
		}
	}
	return err.ExitCode
}

func writeHuman(w io.Writer, data any) error {
	switch v := data.(type) {
	case string:
		_, err := fmt.Fprintln(w, v)
		return err
	case map[string]any:
		keys := sortedKeys(v)
		for _, k := range keys {
			if _, err := fmt.Fprintf(w, "%s: %v\n", k, formatValue(v[k])); err != nil {
				return err
			}
		}
		return nil
	case []map[string]any:
		for i, row := range v {
			if i > 0 {
				if _, err := fmt.Fprintln(w, "---"); err != nil {
					return err
				}
			}
			if err := writeHuman(w, row); err != nil {
				return err
			}
		}
		return nil
	default:
		b, err := json.MarshalIndent(data, "", "  ")
		if err != nil {
			_, werr := fmt.Fprintf(w, "%v\n", data)
			return werr
		}
		_, err = fmt.Fprintln(w, string(b))
		return err
	}
}

func formatValue(v any) string {
	switch t := v.(type) {
	case []string:
		if len(t) == 0 {
			return "[]"
		}
		return fmt.Sprintf("%v", t)
	case []any:
		if len(t) == 0 {
			return "[]"
		}
		return fmt.Sprintf("%v", t)
	default:
		return fmt.Sprintf("%v", v)
	}
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[j] < keys[i] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	return keys
}
