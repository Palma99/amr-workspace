# {{ .WorkspaceName }}

This workspace groups independent Git repositories managed with `amw`.
Use this guide for everyday operations and [AGENTS.md](AGENTS.md) to find the
repositories relevant to a task.

## Joining the team? Start here

Cloning this GitHub repository gives you the workspace configuration and shared
instructions. The project repositories are separate Git repositories: AMR clones
them using the URLs in `config.toml`.

### 1. Install the CLI and check access

You need Git and the `amw` CLI in your PATH, plus access to this workspace
and the project repositories listed in `config.toml`. Use the SSH keys or HTTPS
credentials configured for your GitHub account; Git handles authentication.

If the CLI is not installed, run the following command in a terminal:

```sh
curl -fsSL https://github.com/palma99/amr-workspace/releases/latest/download/install.sh | bash
export PATH="$HOME/.local/bin:$PATH"
amw --help
```

The Bash installer downloads a precompiled binary for macOS or Linux on
Intel/AMD64 or ARM64 and verifies its SHA-256 checksum. Go is not required.
It needs `curl`, `tar`, and `sha256sum` or `shasum`, and installs in `~/.local/bin`.
Use `bash -s -- --bin-dir /your/bin/directory` after the pipe to select another
destination. After installation, update the CLI with `amw upgrade` or check with
`amw upgrade --check`. Show the installed version with `amw --version`.
You can also rerun the installer with `--version v1.2.3` to pin a release.
The CLI repository must have published at least one release. Git is still needed
for workspace and repository operations.

### 2. Clone this workspace and its projects

On this workspace's GitHub page, click **Code** and copy its SSH or HTTPS clone
URL. Replace `WORKSPACE_CLONE_URL` below with that URL, then run these commands
from the parent directory where you want the workspace:

```sh
amw clone "WORKSPACE_CLONE_URL" "{{ .WorkspaceName }}"
cd "{{ .WorkspaceName }}"
```

`amw clone` clones the workspace and runs `sync` to download its shared
project repositories. In a terminal it asks whether to include all repositories or
exclude some for this copy only. Use `--all` to skip the prompt or repeat
`--exclude <name-or-path>` for scripted selection. Without a terminal, all are included.
Keep the existing configuration; you do not need to run
`create` or `init` to join a workspace.

If you already cloned this workspace with Git or GitHub Desktop, open a terminal
in its root directory and run:

```sh
amw sync
```

If access to a project fails, check its URL in `config.toml` and your GitHub
permissions or credentials, then rerun `amw sync`. Already present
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
amw integrate claude
amw integrate gemini
```

## Everyday commands

Run the following commands from the workspace root. The `amw` CLI and
Git must be available in your PATH.

```sh
# Check local branches, validate the workspace and preview synchronization.
amw status
amw doctor
amw sync --dry-run
# Export the active catalog for scripts and agents.
amw list --json
# Clone missing repositories listed in the workspace configuration.
amw sync
# Check the available repository groups.
amw tag list
# Pull repository branches from their upstreams using fast-forward only.
amw update
# Or update only a particular group.
amw update --tag backend
```

Replace example names, paths, URLs, and tags with those used by your team.
An unknown tag produces an error. Repositories with local changes, a detached
HEAD, or no upstream are skipped by `update`; diverged branches require manual
attention. Run builds, tests, and Git commands inside the relevant repository.

## Add or discover repositories

```sh
amw add git@github.com:example/api.git --description "Public API" --tag backend
amw add /path/to/local/project --link --description "Local working copy"
# Discover repositories already present without moving them.
amw init
# Include deeper directories and enter descriptions interactively.
amw init --recursive --with-descriptions
```

`amw add` places clones and personal links under `repositories/`. To adopt an
existing folder of links, use `amw init --include-links`. AMW keeps the names
and links in place. For new links with shareable origins, it registers a team
project and keeps the target path in a local binding.

After cloning the workspace with Git, you can run
`amw bind api ~/workspaces/api` before the first sync to use your own checkout
for a shared project. `amw unbind api` forgets the binding and keeps the link.
Move the link aside before syncing to get a normal clone. Editing or updating
through a link changes the original working tree.

## Edit descriptions and instructions

- AMW manages both TOML files. Use `amw edit api --description "Public API"`,
  `amw edit api --url git@example.com:team/api.git` or `amw tag add api backend`.
- Use `amw remove api` to unregister a project while keeping its files.
  A later `amw init` can discover the directory again.
- `amw init` overwrites the entire `AGENTS.md` on every run.
- Put shared custom agent instructions in the optional `agents.custom.md` and commit
  it. Run `amw sync` to incorporate it into `AGENTS.md`.
- `AGENTS.md` is fully generated and ignored by Git. It lists active shared and
  personal repositories in this copy and marks selected repositories missing locally.
  Direct edits will be overwritten. There is no separate local index.

This README is created only when missing. You can customize it for your team;
subsequent `init` runs do not overwrite it.

## Add workspace documentation

```sh
# Enter a file path and a description when prompted:
amw docs add
# Or provide both values directly:
amw docs add architecture/services.md --description "Service boundaries and API contracts"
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
Use `amw docs remove architecture/services.md` to unregister a document while
keeping the file. `clean` preserves docs files too.

## Group or exclude repositories

```sh
amw tag add api backend shared
amw tag remove api shared
amw exclude apps/experiments
# Undo an exclusion using its saved workspace-relative path.
amw exclude apps/experiments --remove
amw init --recursive
```

An exclusion removes matching registrations from the configuration and index,
and prevents future `init` scans from adding them again. It preserves repository
files. Exclusions in `config.toml` are shared with the team and also apply to
descendants of the excluded path.

## Select repositories for this copy

```sh
amw exclude platform/api --local
# Re-enable it, then download it if missing:
amw exclude platform/api --local --remove
amw sync
```

Local exclusions are stored in `config.local.toml` and preserve the shared catalog
and existing files. Use a registered name or a literal path relative to the workspace
root, even before it is registered or exists, for example:

```sh
amw exclude ./tuko-backoffice-old --local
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
Bindings, links created with `add --link` and projects without a shareable remote stay local.

```sh
# After pulling team changes to the workspace:
git pull
amw sync
# Set up instruction imports for your agent tools.
amw integrate claude gemini
```

`AGENTS.md` is generated by `clone`, `init`, or `sync`. After a normal Git clone,
run `sync` before starting an agent. After pulling team instructions, run `sync` again.

## Reorganize or remove AMR metadata

```sh
# Preview before moving registered repositories under repositories/.
amw reorganize --dry-run
amw reorganize
# Preview before removing workspace configuration and generated index content.
amw clean --dry-run
amw clean
```

Review the preview before applying either operation. Reorganization may require
manual updates to paths in scripts, IDE settings, or local dependencies.
`clean` preserves project files and Git history, but removes workspace
configuration, including descriptions and exclusions. Custom agent instructions
and this README are preserved.

Use `amw sync --jobs 4` for up to four repositories at once. If a command reports
a busy workspace, retry when the other command finishes. Run `amw --help` or
`amw <command> --help` for more options.
