# {{ .WorkspaceName }}

This workspace groups multiple repositories for development with coding agents.
This file is the repository index: use it to decide which projects are relevant
to the current task before loading their instructions or source code.

## Workspace layout

- `agents/`: shared agent skills and tools.
- `docs/`: workspace documentation and notes about relationships between repositories.
- `config.toml`: workspace name and configuration format version.
- `repositories/`: default destination for newly cloned repositories. Existing
  repositories can live elsewhere in the workspace; use the paths in the index.

## Selecting repositories for a task

- Start with the repository list below. Use project names and descriptions to
  select the smallest set of repositories needed for the task.
- Read the `AGENTS.md` or `agents.md` files and relevant documentation only in
  the selected repositories, respecting any instructions that apply to the files
  you work on. Do not preload instructions from every repository in the workspace.
- If a description is missing or unclear, inspect the likely repository's README
  or targeted metadata to establish its purpose before exploring further.
- Expand the selection when you find a dependency, shared contract or other
  evidence that another repository is involved. Descriptions are a starting point,
  not a complete dependency map.

## Working in selected repositories

- Run Git commands, builds and tests from the relevant repository directory.
  Each repository has its own history, dependencies and development workflow.
- Check the working tree before editing and preserve existing user changes.
- When a change spans repositories, check the affected interfaces and describe
  any required coordination, such as API changes or dependency updates.
- Run the relevant checks for each repository you modify and report any checks
  you could not complete.

## Repositories

Each entry should link to a project and briefly describe its purpose and main
responsibilities so agents can select it without opening the repository.

<!-- amr-workspace:repositories:start -->
{{ range .Repositories }}- [{{ .Name }}]({{ .Path }}/) — {{ if .Description }}{{ .Description }}{{ else }}Description not set.{{ end }}{{ if .Tags }} (tags: {{ .Tags }}){{ end }}
{{ end }}{{ if .Groups }}
### Repositories by tag

Tags group related repositories. When a task names an area, start from the
repositories with the matching tag, then apply the selection rules above.

{{ range .Groups }}- `{{ .Tag }}`: {{ .Repositories }}
{{ end }}{{ end }}
Repositories available only on this machine, if any, are listed in
[agents.local.md](agents.local.md), which is not shared with the team.
<!-- amr-workspace:repositories:end -->
