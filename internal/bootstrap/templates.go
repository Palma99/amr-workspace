package bootstrap

import (
	"bytes"
	_ "embed"
	"fmt"
	"text/template"
)

//go:embed templates/agents.md
var agentsTemplate string

//go:embed templates/README.md
var readmeTemplate string

// RenderReadme builds the human-facing operating guide for a workspace.
func RenderReadme(workspaceName string) ([]byte, error) {
	tmpl, err := template.New("README.md").Option("missingkey=error").Parse(readmeTemplate)
	if err != nil {
		return nil, fmt.Errorf("parse README.md template: %w", err)
	}
	var output bytes.Buffer
	if err := tmpl.Execute(&output, struct{ WorkspaceName string }{workspaceName}); err != nil {
		return nil, fmt.Errorf("render README.md template: %w", err)
	}
	return output.Bytes(), nil
}

// RenderAgents builds the initial agent instructions for a workspace.
func RenderAgents(workspaceName string, repositories []Repository, groups []Group, documentation []Document) ([]byte, error) {
	tmpl, err := template.New("AGENTS.md").Option("missingkey=error").Parse(agentsTemplate)
	if err != nil {
		return nil, fmt.Errorf("parse AGENTS.md template: %w", err)
	}
	data := struct {
		WorkspaceName string
		Repositories  []Repository
		Groups        []Group
		Documentation []Document
	}{WorkspaceName: workspaceName, Repositories: repositories, Groups: groups, Documentation: documentation}
	var output bytes.Buffer
	if err := tmpl.Execute(&output, data); err != nil {
		return nil, fmt.Errorf("render AGENTS.md template: %w", err)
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

// Document contains display-ready metadata, never the document body.
type Document struct {
	Path, Label, Description string
}
