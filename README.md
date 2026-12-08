# Agent Multi Repo Workspace

A Go CLI for creating multi-repository workspaces for development with coding agents.

The CLI uses [Cobra](https://github.com/spf13/cobra) for commands, help, and shell
completion, and [Viper](https://github.com/spf13/viper) to read and write TOML configuration.

## Requirements

- Go 1.26 or later to build the CLI.
- Git available in your PATH to discover or add repositories.

## Installation

```sh
go install ./cmd/amr-workspace
```

The binary is installed in `GOBIN`, or in `$(go env GOPATH)/bin` if `GOBIN` is
not set. Add this directory to your PATH.

## Usage

```sh
amr-workspace create my-workspace
cd my-workspace
amr-workspace add https://github.com/example/backend.git --description "API and business logic"
amr-workspace add git@github.com:example/frontend.git --description "Web interface" --tag web
```

`create` generates the following structure without overwriting existing directories
and initializes the workspace as a Git repository to share with your team
(see [Working with a team](#working-with-a-team); use `--no-git` to skip Git initialization):

```text
my-workspace/
├── .agents/
├── docs/
├── config.toml
├── AGENTS.md
├── README.md
├── .gitignore
└── repositories/
```

To join a workspace already shared by your team, run a single command:

```sh
amr-workspace clone git@github.com:example/platform-workspace.git
```

## Initialize an existing directory

```sh
cd directory-with-repositories
amr-workspace init
# Or, from another directory:
amr-workspace init ./directory-with-repositories --recursive --name my-platform
# To enter descriptions during initialization:
amr-workspace init --with-descriptions
```

`init` registers repositories at their current paths without moving or modifying them.
By default, it scans immediate subdirectories and the standard `repositories/`
directory. `--recursive` searches deeper, stopping at each repository to avoid
including its submodules. It also recognizes Git worktrees and ignores symbolic
links, hidden directories, `node_modules/`, and `vendor/`.
The scan covers working copies with `.git`, not bare repositories.

The workspace name defaults to the directory name; use `--name` to choose another.
Only missing support directories, `.agents/` and `docs/`, are created.
Conflicts with existing files or unrecognized configurations produce an error.

Both `create` and `init` add an operational `README.md` at the workspace root
when it is missing. It covers everyday commands, repository discovery, descriptions,
tags, exclusions, team workflows, and agent integrations. Unlike this CLI reference,
it is a guide for people using that workspace. Existing READMEs are preserved,
and the generated guide can be customized without being overwritten on later runs.
`clean` preserves it too. The guide is embedded from
[`internal/bootstrap/templates/README.md`](internal/bootstrap/templates/README.md).

`--with-descriptions` prompts for a description of each discovered repository and
also works with `--recursive`. Answers are saved in `config.toml` and included in
the index. Pressing Enter without text displays `Description not set.` in the
index and leaves the description empty in the configuration. If a description
already exists, it is shown before the prompt; an empty answer still replaces it
with the placeholder. Without this flag, `init` preserves existing descriptions
and does not prompt for input.

If input ends before all prompts are answered, or the command is interrupted
while entering descriptions, the configuration and index are left unchanged.

## Configuration and index

`config.toml` contains the workspace name, configuration format version, and list
of repositories with paths relative to the workspace root.
The configuration is validated before repositories are added: syntax errors,
invalid names, and unsupported versions stop the command.
Example:

```toml
version = 1
name = "my-workspace"

[[repositories]]
name = "backend"
path = "apps/backend"
url = "git@github.com:example/backend.git"
description = "API and business logic"
```

`init` detects the `origin` URL; if none exists, the `url` field is omitted.
HTTP(S) credentials, passwords in SSH URLs, query parameters, and fragments are
removed from URLs saved in the workspace configuration.
Descriptions for discovered projects can be entered with `init --with-descriptions`
or edited in `config.toml`; the index displays `Description not set.` until they
are provided.

Run `init` again to discover new repositories and refresh the index after editing
descriptions. Existing entries, descriptions, and explicitly configured URLs are
preserved; repositories no longer found by the scan are not removed automatically.
To remove them from the index, delete their configuration entries.
A TOML file is rewritten only when its values change; when that happens, comments
and formatting may change.

`add` clones a repository into `repositories/<name>`, creating the parent directory
if needed, and registers its URL, path, and description. Repositories with a
shareable URL are stored in `config.toml`; others, including those added with
`--local`, are stored in `config.local.toml` (see [Working with a team](#working-with-a-team)).
The command also works from workspace subdirectories and accepts local Git paths,
resolved relative to the current directory. Git handles SSH/HTTPS authentication.

To link an existing local project, including one outside the workspace:

```sh
amr-workspace add /path/to/backend --link --description "API and business logic"
```

`--link` creates `repositories/<name>` as a symbolic link to the original working
copy without cloning it. It also accepts paths relative to the current directory
and Git worktrees. The original repository must exist, and the path must point to
its root. The link uses the resolved absolute path, recorded as `target` with
`type = "symlink"` in `config.local.toml` because it applies only to this machine.
The URL is read from `origin`, if present.
Editing files through the link changes the original project.

`init` preserves links registered in the configuration, even when their targets
are no longer available, without following other links during the scan. If you
move the original project, update the link and its `target`.
Run AMR commands from the workspace directory: inside a link, your environment
may resolve the current directory to the original external path.

## Register workspace documentation

Use `docs add` (also available as `doc add`) to register a file and explain when
an agent should read it:

```sh
# Prompt for the file path and description:
amr-workspace docs add
# Or supply both values for scripts:
amr-workspace docs add architecture/services.md --description "Service boundaries and API contracts"
# An optional docs/ prefix is accepted:
amr-workspace docs add docs/onboarding.md --description "Local development setup"
```

Paths are relative to the workspace's `docs/` directory, even when the command is
run from a subdirectory. Missing parent directories and an empty file are created;
existing files are preserved. Paths outside `docs/`, directories, and symbolic
links are rejected. A description is required. Input failures or cancellation do
not save a partial registration. Repeating the command for a path updates its
description without adding a duplicate or replacing its content.

Registrations are shared in `config.toml`:

```toml
[[documentation]]
path = "docs/architecture/services.md"
description = "Service boundaries and API contracts"
```

`AGENTS.md` includes a documentation index and guidance to read only relevant
files when at least one registered document exists locally. Document contents are
not embedded. Unregistered files are not listed, and missing files are omitted
without deleting their registrations. Restoring a file and running `sync` brings
its entry back. Edit descriptions in `config.toml` or repeat `docs add`; to remove a
registration, delete its `[[documentation]]` entry and run `sync`.
Commit the document files and `config.toml` so teammates receive the same catalog.
`clean` preserves document files while removing their metadata with `config.toml`.

## Exclude a repository

```sh
amr-workspace exclude backend
amr-workspace exclude apps/experiments
# Also available during the first initialization (repeatable flag):
amr-workspace init --recursive --exclude apps/experiments
# To undo an exclusion, use the saved path:
amr-workspace exclude apps/experiments --remove
amr-workspace init --recursive
```

`exclude` accepts a registered repository name or a path relative to the workspace
root, even if it does not exist yet. Ambiguous names require a path.
It saves paths in `excluded_repositories` in the team's shared `config.toml` and
removes matching registrations from the configuration and index.
Excluded directories and all their descendants are skipped before Git inspection,
including with `--recursive` and `--with-descriptions`. Repository files remain
intact, and the workspace's Git repository also ignores excluded paths.

Paths are literal: globs, absolute paths, and paths outside the workspace are not
allowed. Repeating an exclusion does not add duplicates. `--remove` removes only
the rule for that path; rules for parent directories remain active.
Run `init` afterward to register the project again. For symbolic links, restore
their entries in `config.local.toml` instead.

## Reorganize existing repositories

Run these commands from the root of an initialized workspace:

```sh
amr-workspace reorganize --dry-run
amr-workspace reorganize
```

`--dry-run` shows the plan and conflicts without creating directories, moving
projects, or writing the configuration and index. Without the flag, `reorganize`
moves repositories registered in `config.toml` under `repositories/`, preserving
the original directory name: for example, `apps/backend` becomes
`repositories/backend`. Repositories already under `repositories/` stay where
they are, including those in subdirectories.

The entire plan is checked before any move. Occupied destinations, conflicting
names, missing paths, or overlapping registered repositories block the entire
operation. Blocked operations return a nonzero exit code. Existing directories
are not overwritten, and no clone, pull, or commit is performed.

Symbolic links, Git worktrees, main repositories with linked worktrees, submodules,
and projects containing submodules are skipped. Unusual Git layouts, ongoing Git
operations, and projects whose relocation would break a registered symbolic link
are also reported and left in place.
The summary distinguishes `planned`, `moved`, `unchanged`, `skipped`, and `blocked`.

Moves preserve Git history, staged and unstaged changes, and untracked files.
On completion, the command updates paths in the configuration and regenerates
`AGENTS.md`, preserving names, descriptions, URLs, and instructions in `agents.custom.md`.
If a move or the final save fails, it attempts to return repositories already
moved to their original paths and reports any rollback errors.
Empty intermediate directories, such as `apps/`, are preserved.

The command does not rewrite paths in scripts, IDE files, local dependencies, or
other unregistered links; these references may require manual updates after a
move. Avoid concurrent changes during reorganization.

## Remove AMR files

From the workspace root:

```sh
amr-workspace clean --dry-run
amr-workspace clean
```

`clean` removes `config.toml`, including the project list and saved descriptions.
It also removes the fully generated `AGENTS.md`. Team instructions in
`agents.custom.md` are preserved. Direct edits to `AGENTS.md` are not preserved.

The `.agents/`, `docs/`, and `repositories/` directories are removed only if they
are empty and are not themselves registered as projects. Repositories, Git
history, local changes, symbolic links, and nonempty directories are preserved.
Projects moved with `reorganize` remain at their current locations.

`--dry-run` shows the `remove`, `update`, and `keep` actions without changing anything.
Cleanup requires a valid AMR configuration in the current directory; it does not
search for or clean workspaces in parent directories. It does not uninstall the CLI.
If removing the configuration fails after the index has been changed, the command
attempts to restore `AGENTS.md` to its previous state.

Cleanup also removes `config.local.toml` and the managed blocks
in `.gitignore` and `.git/info/exclude`. `.gitignore` is deleted only if it contains
no other rules. The workspace's Git repository is left untouched.

## Update repositories

```sh
amr-workspace update
```

`update` visits active shared and personal repositories sequentially and
pulls the current branch from its upstream using fast-forward only. It also works
with repositories added using `--link`, updating the original working copy.

Projects with staged or unstaged changes, untracked files, or submodule changes
are skipped before the pull, without fetching. Files ignored by Git do not prevent
updates. Repositories with ongoing Git operations, a detached HEAD, or no available
upstream are also skipped.

The command preserves local commits: if the branch has diverged from its upstream,
it reports an error. It disables rebase, squash, and autostash, and does not
recursively update submodule working copies. A working tree registered under
multiple paths is processed only once.

For each project, the command reports `updated`, `unchanged`, `skipped`, or `failed`,
followed by a summary. An error does not stop other updates; the command returns a
nonzero exit code if at least one project fails. Skipped projects are not treated
as errors. Pressing Ctrl+C stops processing subsequent projects.

With `--tag`, only repositories with at least one of the specified tags are
updated, for example `amr-workspace update --tag backend,shared`. A tag that
matches no repositories produces an error to help catch typos.

`create` and `init` generate `AGENTS.md` from the embedded template
[`internal/bootstrap/templates/agents.md`](internal/bootstrap/templates/agents.md)
using Go's `text/template`. The `{{ .WorkspaceName }}` variable holds the workspace
name, and `{{ .Repositories }}` holds the index entries. The generated file includes
the workspace layout, guidance for working in individual repositories, and a
repository index section. Rebuild the CLI to distribute template changes.
The entire `AGENTS.md` is regenerated and ignored by Git. It includes shared and
personal repositories active in this copy, marks selected repositories that are
unavailable locally, and omits locally excluded repositories. Put team instructions
in the optional, versioned `agents.custom.md`: its Markdown is incorporated verbatim
into the generated document, without template expansion. Do not edit `AGENTS.md`
directly. Run `sync` after changing team instructions or pulling workspace changes.

Use this initial version with one command at a time per workspace.
The `.agents/` and `docs/` directories start empty. Share skills by committing
`.agents/skills/<name>/SKILL.md` and any supporting resources to the workspace
repository. Git distributes skill changes to the team. Agent-specific directories
belong to the corresponding integrations; AMR does not create them by default.

## Group repositories with tags

Tags group related repositories, such as `backend`, `mobile`, or `shared`:

```sh
amr-workspace add git@github.com:example/api.git --tag backend,shared
amr-workspace tag add frontend web shared
amr-workspace tag remove api shared
amr-workspace tag list
```

Identify a repository by name or by its workspace-relative path; if multiple
repositories share a name, use the path. Separate tags with spaces or commas.
Tags are saved in lowercase, sorted, and deduplicated. Allowed characters are
letters, digits, dots, hyphens, and underscores, starting with a letter or digit.
In `config.toml`, tags appear as `tags = ["backend", "shared"]` in the repository
entry and can also be edited manually.

Each repository in the `AGENTS.md` index lists its tags. If any tags exist, the
generated document also includes a "Repositories by tag" list to help agents choose
which repositories to start with when a task concerns a particular area.
`update --tag` uses the same tags to select repositories to update.

## Agent tool integration

Each agent tool reads its own instruction file at the project root.
`integrate` creates these files so that they load `AGENTS.md` without duplicating it:

| Name     | File        | Tool                                      | Content                       |
| -------- | ----------- | ----------------------------------------- | ----------------------------- |
| `agents` | `AGENTS.md` | Codex, Cursor, GitHub Copilot, and others  | Main index, already available |
| `claude` | `CLAUDE.md` | Claude Code                               | Import `@AGENTS.md`           |
| `gemini` | `GEMINI.md` | Gemini CLI                                | Import `@./AGENTS.md`         |

```sh
amr-workspace create my-workspace --integrate claude,agents
amr-workspace init --integrate gemini
amr-workspace integrate claude gemini
amr-workspace integrate --list
amr-workspace integrate --remove gemini
```

Enabled tools are saved in `config.toml` as `integrations = [...]`.
Running `integrate` without arguments, or running `init`, recreates missing files
for enabled tools. If a file already exists, its instructions are preserved and
the import is appended between the `amr-workspace:integration:start` and
`amr-workspace:integration:end` markers. `--remove` removes only that block and
deletes the file if nothing else remains. All checks happen before writing:
malformed markers or symbolic links not created by AMR block the command without
changing files.

`AGENTS.md` is always the workspace's main index. The `agents` integration is
already satisfied and creates no additional files or links; removing it does not
delete the index.

`clean` also removes blocks and links created by integrations while preserving
the rest of each file's content.

## Working with a team

The workspace itself is a Git repository: the team shares the catalog, instructions, descriptions,
tags, integrations, skills, and documentation, while each repository remains an
independent clone with its own history.

| File                    | Shared | Content                                                   |
| ----------------------- | ------ | --------------------------------------------------------- |
| `config.toml`           | Yes    | Repositories, documentation descriptions, tags, integrations |
| `agents.custom.md`      | Yes    | Optional team instructions incorporated into AGENTS.md     |
| `AGENTS.md`             | No     | Generated instructions and active local repository index   |
| `README.md`             | Yes    | Operational guide for workspace users                      |
| `.agents/`, `docs/`      | Yes    | Team skills, tools, and documentation                      |
| `CLAUDE.md`, `GEMINI.md` | Yes    | Agent tool integrations                                   |
| `.gitignore`            | Yes    | Excludes shared repositories and local files               |
| `config.local.toml`     | No     | Personal repositories, links, and exact local exclusions    |

For the person creating the workspace:

```sh
amr-workspace create platform --integrate claude,agents
cd platform
amr-workspace add git@github.com:example/api.git --tag backend --description "Public API"
git add . && git commit -m "Team workspace"
git remote add origin git@github.com:example/platform-workspace.git
git push -u origin main
```

Alternatively, start from an existing directory: run `git init`, then
`amr-workspace init`.

For teammates joining the workspace:

```sh
amr-workspace clone git@github.com:example/platform-workspace.git
# Start with selected areas and sync the rest later:
amr-workspace clone git@github.com:example/platform-workspace.git --tag frontend
```

After pulling the workspace with `git pull`, run `amr-workspace sync` to clone
repositories added by teammates. `sync` never moves or deletes repositories and
can be run again at any time: it creates missing `.agents/` and `docs/` directories,
recreates missing local links, and updates the index, `.gitignore`, and integration
files. `--update` also updates existing repositories, like `update`; `--tag` limits
the selection. Shared repositories without a URL are reported as `skipped`.

### Personal repository selection

In a terminal, `clone` asks whether to include every repository. Choose no to see
names, paths, descriptions, and tags, then enter the numbers to exclude. The choice
is saved only in `config.local.toml`; the team's catalog is never reduced.
Without a terminal, clone includes all repositories unless exclusions are supplied.

```sh
amr-workspace clone WORKSPACE_URL --all
amr-workspace clone WORKSPACE_URL --exclude platform/api --exclude platform/infra
# Force interactive selection, including with piped input:
amr-workspace clone WORKSPACE_URL --interactive
# Change your selection later:
amr-workspace exclude platform/api --local
amr-workspace exclude platform/api --local --remove
amr-workspace sync
```

Local exclusions accept a registered name or a literal workspace-relative path,
even when that path is not registered or does not exist yet. Names must be
unambiguous; unknown references are interpreted as paths relative to the workspace
root, including when invoked from a subdirectory. Absolute paths, globs, and paths
outside the workspace are rejected. For example:

```sh
amr-workspace exclude ./tuko-backoffice-old --local
```

Existing files are never deleted and catalog entries are preserved. `sync`,
`sync --update`, `update`, and `reorganize` disable only exact registered paths,
not their registered descendants. `init` skips excluded directories before Git
inspection without descending into them; it retains any existing catalog entries.
Excluded paths are ignored in this clone's `.git/info/exclude`, keeping the shared
`.gitignore` unchanged. After removing a local exclusion, run `sync` to restore a
registered repository or `init` to discover one that was not registered.
Tags filter the active selection and never re-enable excluded repositories.
`clone --tag` remains a one-time filter, not a saved personal profile.

A file with only local exclusions is valid:

```toml
excluded_repositories = ["platform/api", "platform/infra"]
```

New team repositories are included automatically on the next `sync`. Stale
exclusions do not block synchronization; remove them using their saved exact path.
If input ends or selection is cancelled, no child repositories are downloaded and
no partial selection is saved. The workspace clone remains available: run `sync`
to include all, or use `exclude --local` before syncing to set your preferences.

A normal `git clone` does not include `AGENTS.md`. Run `amr-workspace sync` before
starting an agent; it generates instructions from the current configuration and
`agents.custom.md`. Instructions are refreshed after downloads, including partial
failures. Only one AMR command should run at a time in each workspace.

### Shared and local repositories

A repository is shared when it has a URL that others can clone (SSH, HTTPS, or
`host:path`). The following are registered locally and included only in the generated local index:

- Links created with `add --link`.
- Repositories without `origin` or with a local path as their URL, even if
  discovered by `init`.
- Repositories added with `add --local`.

Workspaces created with older versions that stored links in `config.toml` move
those entries to `config.local.toml` on the next save.

### What Git ignores

Repositories can live anywhere in the workspace, for example at the root after
running `init` on an existing directory. The managed `.gitignore` block therefore
covers more than `repositories/`: it is regenerated on each change with the path
of every shared repository, plus `config.local.toml` and the generated `AGENTS.md`.

Local repositories outside `repositories/` are excluded in `.git/info/exclude`,
which applies only to the current clone. This keeps `.gitignore` identical for
everyone, so adding a personal project does not leave changes to commit.

If teammates use different protocols, such as HTTPS instead of SSH, use Git URL
rewriting rather than changing the shared configuration:

```sh
git config --global url."https://github.com/".insteadOf "git@github.com:"
```

## Development

```sh
go run ./cmd/amr-workspace --help
go run ./cmd/amr-workspace create --help
go run ./cmd/amr-workspace init --help
go run ./cmd/amr-workspace docs add --help
go run ./cmd/amr-workspace update --help
go run ./cmd/amr-workspace reorganize --help
go run ./cmd/amr-workspace clean --help
go run ./cmd/amr-workspace tag --help
go run ./cmd/amr-workspace integrate --help
go run ./cmd/amr-workspace sync --help
go run ./cmd/amr-workspace clone --help
go test ./...
go vet ./...
```
