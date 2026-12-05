package output

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"agents-workspace/internal/schema"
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
		_ = json.NewEncoder(p.Stdout).Encode(Envelope{
			SchemaVersion: schema.SchemaVersion,
			OK:            true,
			Command:       p.Command,
			Data:          data,
			Warnings:      warnings,
			Error:         nil,
		})
		return schema.ExitOK
	}
	writeHuman(p.Stdout, data)
	for _, w := range warnings {
		fmt.Fprintf(p.Stderr, "warning: %s\n", w)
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
		_ = json.NewEncoder(p.Stdout).Encode(Envelope{
			SchemaVersion: schema.SchemaVersion,
			OK:            false,
			Command:       p.Command,
			Data:          data,
			Warnings:      []string{},
			Error:         err,
		})
		return err.ExitCode
	}
	fmt.Fprintf(p.Stderr, "error: %s (%s)\n", err.Message, err.Code)
	if err.Changed {
		fmt.Fprintf(p.Stderr, "note: some changes may have been applied\n")
	}
	return err.ExitCode
}

func writeHuman(w io.Writer, data any) {
	switch v := data.(type) {
	case string:
		fmt.Fprintln(w, v)
	case map[string]any:
		keys := sortedKeys(v)
		for _, k := range keys {
			fmt.Fprintf(w, "%s: %v\n", k, formatValue(v[k]))
		}
	case []map[string]any:
		for i, row := range v {
			if i > 0 {
				fmt.Fprintln(w, "---")
			}
			writeHuman(w, row)
		}
	default:
		b, err := json.MarshalIndent(data, "", "  ")
		if err != nil {
			fmt.Fprintf(w, "%v\n", data)
			return
		}
		fmt.Fprintln(w, string(b))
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
