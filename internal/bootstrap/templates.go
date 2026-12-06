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
func RenderAgents(workspaceName string, repositories []Repository, groups []Group) ([]byte, error) {
	tmpl, err := template.New("agents.md").Option("missingkey=error").Parse(agentsTemplate)
	if err != nil {
		return nil, fmt.Errorf("parse agents.md template: %w", err)
	}
	data := struct {
		WorkspaceName string
		Repositories  []Repository
		Groups        []Group
	}{WorkspaceName: workspaceName, Repositories: repositories, Groups: groups}
	var output bytes.Buffer
	if err := tmpl.Execute(&output, data); err != nil {
		return nil, fmt.Errorf("render agents.md template: %w", err)
	}
	return output.Bytes(), nil
}

// Repository contains display-ready values for the agent index.
// Tags is a ready-made list such as "`backend`, `api`", empty when untagged.
type Repository struct {
	Name, Path, Description, Tags string
}

// Group contains a tag and a ready-made list of links to its repositories.
type Group struct {
	Tag, Repositories string
}
