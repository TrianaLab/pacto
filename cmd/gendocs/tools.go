package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// writeToolTables writes the tool table of every docs page that holds one
// (tasks.ToolTablePages) from the task registry.
func writeToolTables() error {
	for _, page := range tasks.ToolTablePages {
		path := filepath.Join("docs", page)
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		doc, ok := tasks.WithToolTable(string(raw))
		if !ok {
			return fmt.Errorf("%s holds no pacto:tools markers", path)
		}
		if err := os.WriteFile(path, []byte(doc), 0o644); err != nil { //nolint:gosec // a docs page in the repository
			return err
		}
		fmt.Printf("Generated the tool table in %s\n", path)
	}
	return nil
}
