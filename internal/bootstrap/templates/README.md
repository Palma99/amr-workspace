# {{ .WorkspaceName }}

This workspace groups independent Git repositories managed with `amr-workspace`.
Use this guide for everyday operations and [AGENTS.md](AGENTS.md) to find the
repositories relevant to a task.

## Joining the team? Start here

Cloning this GitHub repository gives you the workspace configuration and shared
instructions. The project repositories are separate Git repositories: AMR clones
them using the URLs in `config.toml`.

### 1. Install the CLI and check access

You need Git and the `amr-workspace` CLI in your PATH, plus access to this workspace
and the project repositories listed in `config.toml`. Use the SSH keys or HTTPS
credentials configured for your GitHub account; Git handles authentication.

If the CLI is not installed, ask your team for its source repository URL and
installation instructions. To build it from source, install Go 1.26 or later,
replace `AMR_CLI_REPOSITORY_URL` below with the CLI repository's clone URL, and run
these commands in a directory where you keep development tools:

```sh
git clone "AMR_CLI_REPOSITORY_URL" amr-workspace-cli
cd amr-workspace-cli
go install ./cmd/amr-workspace
cd ..
```

Add `GOBIN` to your PATH, or `$(go env GOPATH)/bin` if `GOBIN` is not set. Check
that the CLI is available before continuing:

```sh
amr-workspace --help
```

### 2. Clone this workspace and its projects

On this workspace's GitHub page, click **Code** and copy its SSH or HTTPS clone
URL. Replace `WORKSPACE_CLONE_URL` below with that URL, then run these commands
from the parent directory where you want the workspace:

```sh
amr-workspace clone "WORKSPACE_CLONE_URL" "{{ .WorkspaceName }}"
cd "{{ .WorkspaceName }}"
```

`amr-workspace clone` clones the workspace and runs `sync` to download its shared
project repositories. In a terminal it asks whether to include all repositories or
exclude some for this copy only. Use `--all` to skip the prompt or repeat
`--exclude <name-or-path>` for scripted selection. Without a terminal, all are included.
Keep the existing configuration; you do not need to run
`create` or `init` to join a workspace.

If you already cloned this workspace with Git or GitHub Desktop, open a terminal
in its root directory and run:

```sh
amr-workspace sync
```

If access to a project fails, check its URL in `config.toml` and your GitHub
permissions or credentials, then rerun `amr-workspace sync`. Already present
repositories are preserved. Machine-local repositories and links belonging to
other teammates are not downloaded.

### 3. Find your project and get it running

1. Read [AGENTS.md](AGENTS.md) for project descriptions and paths. Your team's
   repositories may live outside `repositories/`, so follow the listed paths.
2. Open the relevant repository and follow its own README for dependencies,
   environment variables, setup, and tests. Ask your team for required secrets
   or environment access.
3. Make and commit project changes inside that repository. Changes to shared
   workspace configuration or documentation belong in the workspace repository.

For agent tools that read `AGENTS.md`, the workspace instructions are already
available. If you use Claude Code or Gemini CLI, enable their imports from the
workspace root as needed:

```sh
amr-workspace integrate claude
amr-workspace integrate gemini
```

## Everyday commands

Run the following commands from the workspace root. The `amr-workspace` CLI and
Git must be available in your PATH.

```sh
# Clone missing repositories listed in the workspace configuration.
amr-workspace sync
# Check the available repository groups.
amr-workspace tag list
# Pull repository branches from their upstreams using fast-forward only.
amr-workspace update
# Or update only a particular group.
amr-workspace update --tag backend
```

Replace example names, paths, URLs, and tags with those used by your team.
An unknown tag produces an error. Repositories with local changes, a detached
HEAD, or no upstream are skipped by `update`; diverged branches require manual
attention. Run builds, tests, and Git commands inside the relevant repository.

## Add or discover repositories

```sh
amr-workspace add git@github.com:example/api.git --description "Public API" --tag backend
amr-workspace add /path/to/local/project --link --description "Local working copy"
# Discover repositories already present without moving them.
amr-workspace init
# Include deeper directories and enter descriptions interactively.
amr-workspace init --recursive --with-descriptions
```

New clones and links go under `repositories/`. Existing repositories discovered
by `init` stay at their current paths. Links refer to the original working copy:
editing files through them changes the original project.

## Edit descriptions and instructions

- Edit shared repository descriptions, URLs, and tags in `config.toml`.
- Edit local repository entries in `config.local.toml`.
- Run `amr-workspace init` afterward to refresh the index. Use `--recursive` to
  discover repositories in deeper directories.
- Put shared custom agent instructions in the optional `agents.custom.md` and commit
  it. Run `amr-workspace sync` to incorporate it into `AGENTS.md`.
- `AGENTS.md` is fully generated and ignored by Git. It lists active shared and
  personal repositories in this copy and marks selected repositories missing locally.
  Direct edits will be overwritten. There is no separate local index.

This README is created only when missing. You can customize it for your team;
subsequent `init` runs do not overwrite it.

## Add workspace documentation

```sh
# Enter a file path and a description when prompted:
amr-workspace docs add
# Or provide both values directly:
amr-workspace docs add architecture/services.md --description "Service boundaries and API contracts"
```

Paths are relative to `docs/` from anywhere in the workspace; a `docs/` prefix is
also accepted. AMR creates an empty file and missing parent directories when
needed, and preserves existing file contents. The description is required and
saved in the shared `config.toml`. Repeating the command updates the description.
Commit both the document and its registration to share them with the team.

Only registered files present locally are listed in `AGENTS.md`, with descriptions
to help agents choose what to read. The documentation section and consultation
rule are omitted when none are available. Contents are never embedded in the
index. After editing registrations or restoring a missing file, run `sync`.
To unregister a document, remove its `[[documentation]]` entry from `config.toml`
and run `sync`; the document itself is preserved. `clean` preserves docs files too.

## Group or exclude repositories

```sh
amr-workspace tag add api backend shared
amr-workspace tag remove api shared
amr-workspace exclude apps/experiments
# Undo an exclusion using its saved workspace-relative path.
amr-workspace exclude apps/experiments --remove
amr-workspace init --recursive
```

An exclusion removes matching registrations from the configuration and index,
and prevents future `init` scans from adding them again. It preserves repository
files. Exclusions in `config.toml` are shared with the team and also apply to
descendants of the excluded path.

## Select repositories for this copy

```sh
amr-workspace exclude platform/api --local
# Re-enable it, then download it if missing:
amr-workspace exclude platform/api --local --remove
amr-workspace sync
```

Local exclusions are stored in `config.local.toml` and preserve the shared catalog
and existing files. Use a registered name or a literal path relative to the workspace
root, even before it is registered or exists, for example:

```sh
amr-workspace exclude ./tuko-backoffice-old --local
```

They disable exact registered paths in `sync`, `update`, and `reorganize`, even
with a tag filter. `init` skips excluded directories before inspecting Git metadata
or descending into them, while retaining existing registrations. They also add
local Git ignore rules without modifying the shared `.gitignore`.
After removing an exclusion, run `sync` for registered repositories or `init`
to discover unregistered ones.
New repositories added by the team are included by the next `sync`.
`clone --tag frontend` is only a one-time filter; use local exclusions to persist
personal choices. If clone selection is interrupted, the workspace remains, no child
repositories are downloaded, and you can set exclusions before running `sync`.

## Share skills

Put team skills in `.agents/skills/<name>/SKILL.md` with any supporting resources
and commit them to the workspace repository. Teammates receive changes with
`git pull`. AMR preserves the contents of `.agents/`; `clean` removes this directory
only when empty. Agent-specific directories are handled by integrations when supported.

## Work with your team

The workspace and each project have separate Git histories. Commit workspace
configuration, this README, `agents.custom.md`, `.gitignore`, and shared files under
`.agents/` and `docs/` in the workspace repository. Commit project changes inside
each project repository.

`config.local.toml` and generated `AGENTS.md` are machine-local and ignored by Git.
Links and repositories without a shareable remote URL are local too.

```sh
# After pulling team changes to the workspace:
git pull
amr-workspace sync
# Set up instruction imports for your agent tools.
amr-workspace integrate claude gemini
```

`AGENTS.md` is generated by `clone`, `init`, or `sync`. After a normal Git clone,
run `sync` before starting an agent. After pulling team instructions, run `sync` again.

## Reorganize or remove AMR metadata

```sh
# Preview before moving registered repositories under repositories/.
amr-workspace reorganize --dry-run
amr-workspace reorganize
# Preview before removing workspace configuration and generated index content.
amr-workspace clean --dry-run
amr-workspace clean
```

Review the preview before applying either operation. Reorganization may require
manual updates to paths in scripts, IDE settings, or local dependencies.
`clean` preserves project files and Git history, but removes workspace
configuration, including descriptions and exclusions. Custom agent instructions
and this README are preserved.

Use one AMR command at a time in this workspace. Run `amr-workspace --help` or
`amr-workspace <command> --help` for more options.
