package bootstrap

import (
	"bytes"
	_ "embed"
	"fmt"
	"text/template"
)

//go:embed templates/agents.md
var agentsTemplate string

// RenderAgents builds the initial agent instructions for a workspace.
func RenderAgents(workspaceName string) ([]byte, error) {
	tmpl, err := template.New("agents.md").Option("missingkey=error").Parse(agentsTemplate)
	if err != nil {
		return nil, fmt.Errorf("parse agents.md template: %w", err)
	}
	data := struct {
		WorkspaceName string
	}{WorkspaceName: workspaceName}
	var output bytes.Buffer
	if err := tmpl.Execute(&output, data); err != nil {
		return nil, fmt.Errorf("render agents.md template: %w", err)
	}
	return output.Bytes(), nil
}
