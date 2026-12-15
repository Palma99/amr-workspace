# Agent Multi Repo Workspace

`amw` is built for working with coding agents across multiple Git repositories.
When a task spans frontend, backend, and infrastructure projects, agents need to
know which repositories matter, what each one does, and which documentation and
team instructions to consult.

`amw` creates a shared opinionated workspace and generates an `AGENTS.md` index from repository
descriptions, registered documentation, and custom instructions, helping agents
choose where to look for each task. The team shares that context while each
developer selects the repositories they need locally. Every repository keeps its
own Git history and workflow.

## Install

Supported systems: **macOS and Linux**, on **Intel/AMD64 or ARM64**.
You need Bash 3.2+, `curl`, `tar`, and `sha256sum` or `shasum`. Git is required
for workspace operations. Go is not required.

```sh
curl -fsSL https://github.com/palma99/amr-workspace/releases/latest/download/install.sh | bash
export PATH="$HOME/.local/bin:$PATH"
amw --version
```

The default installation is `~/.local/bin/amw`. Add the `export PATH` line to your
shell profile, such as `~/.zshrc` or `~/.bashrc`, to make it available in new terminals.

### Installation options

Choose another installation directory:

```sh
curl -fsSL https://github.com/palma99/amr-workspace/releases/latest/download/install.sh | bash -s -- --bin-dir "$HOME/bin"
```

Install a specific release, replacing `v1.2.3` with the tag you need:

```sh
curl -fsSL https://github.com/palma99/amr-workspace/releases/latest/download/install.sh | bash -s -- --version v1.2.3
```

## Upgrade

```sh
amw upgrade --check
amw upgrade
amw --version
```

`upgrade` installs the latest stable CLI release. Use `--check` to check without
installing. To update the repositories in a workspace instead, use `amw update`.

## Start using a workspace

Replace the example repository URLs and paths below with your own.

### Join your team's workspace

```sh
amw clone git@github.com:your-team/platform-workspace.git
cd platform-workspace
```

In a terminal, `clone` asks whether to include every repository or exclude some
for your local copy. For a scripted installation, use `--all` or repeat `--exclude`:

```sh
amw clone git@github.com:your-team/platform-workspace.git --all
amw clone git@github.com:your-team/platform-workspace.git --exclude repositories/backend
```

These are alternative clone commands; run the one that matches your needs.
If you already cloned the workspace with Git, run `amw sync` from its root.

### Initialize a folder containing repositories

```sh
cd /path/to/projects
amw init --recursive --with-descriptions
```

**`init` replaces the entire `AGENTS.md`, including on the first run.** Put
instructions you want to keep in `agents.custom.md` before initializing.

Repositories stay at their current paths. Omit `--with-descriptions` to skip the
questions. By default AMW skips symbolic links during discovery.

### Use a folder of links to existing repositories

For a domain folder such as `fsbo/` with links like
`backend -> ../workspaces/fsbo-backend`, run the following from that folder.

```sh
amw init --include-links --with-descriptions
amw list
amw doctor
```

AMW keeps the original links and their names. A shareable Git origin goes in
the team catalog. The absolute target stays in `config.local.toml`. A teammate
running `amw clone` gets a normal checkout at the same relative path. Links
without a shareable origin stay personal.

To use your own checkout for a project already registered by the team, clone
the workspace with Git and bind the project before the first sync.

```sh
amw bind backend ~/workspaces/fsbo-backend
amw sync
```

`amw unbind backend` forgets the binding and keeps the link and target. Edits
and Git operations through links affect the original working tree.
See [Local bindings](docs/cli-reference.md#local-bindings) before sharing a folder
that already contains links.

### Create a new workspace

```sh
amw create platform
cd platform
amw add git@github.com:your-team/frontend.git --description "Web interface" --tag frontend
```

To reuse a repository already on your machine:

```sh
amw add /path/to/backend --link --description "Backend API"
```

`--link` creates a symlink under `repositories/` and records it only in your local
configuration. Edits through the link affect the original working copy.

## Everyday commands

Run these from the workspace or one of its subdirectories:

| Task | Command |
| --- | --- |
| Check for missing projects, broken links and stale metadata | `amw doctor` |
| Show local branches and changes | `amw status` |
| Export the active catalog for an agent | `amw list --json` |
| Preview a sync and eligible pulls offline | `amw sync --dry-run --update` |
| Sync up to four independent repositories at once | `amw sync --jobs 4` |
| Change a description | `amw edit api --description "HTTP API"` |
| Unregister a project and keep its files | `amw remove api` |
| Unregister a document and keep its contents | `amw docs remove overview.md` |
| Clone missing repositories and refresh generated files | `amw sync` |
| Pull repository updates using fast-forward only | `amw update` |
| Sync missing repositories and update existing ones | `amw sync --update` |
| Update a repository group | `amw update --tag frontend` |
| List repository groups | `amw tag list` |
| Add a document and describe when to read it | `amw docs add` |
| Preview moving repositories under `repositories/` | `amw reorganize --dry-run` |

After pulling changes to the workspace itself, run:

```sh
git pull
amw sync
```

AMW manages both TOML files. Use the CLI to change registrations, descriptions,
tags and exclusions. Commit project changes inside each project repository. Commit shared workspace
configuration, instructions, skills, and documentation in the workspace repository.

## Choose repositories for your local copy

```sh
amw exclude repositories/backend --local
```

This saves your choice in `config.local.toml` and preserves files already on disk.
Paths are relative to the workspace root. You can also exclude a path that has
not been registered yet; future `init` scans will skip it.

To re-enable a registered repository:

```sh
amw exclude repositories/backend --local --remove
amw sync
```

For an unregistered repository, run `amw init` after removing its exclusion.
Exclusions without `--local` change the shared workspace configuration.

## Set up coding agents

`AGENTS.md` is generated for your local repository selection. Put shared custom
instructions in `agents.custom.md` and run `amw sync` to include them.

To enable instruction imports for Claude Code or Gemini CLI:

```sh
amw integrate claude gemini
```

| File or directory | Purpose | Commit to Git? |
| --- | --- | --- |
| `config.toml` | Shared repositories, tags, documentation, and integrations | Yes |
| `agents.custom.md` | Team instructions | Yes |
| `.agents/skills/<name>/SKILL.md` | Shared agent skills | Yes |
| `docs/` | Workspace documentation | Yes |
| `AGENTS.md` | Generated local instructions and index | No |
| `config.local.toml` | Personal repositories, links, and exclusions | No |

Use `amw docs add` to register documents with descriptions. They appear in
`AGENTS.md` when present locally, so agents can choose what is relevant to a task.

## Troubleshooting

- **`amw: command not found`:** run `export PATH="$HOME/.local/bin:$PATH"` and add it
  to your shell profile. If you chose another install directory, use that path.
- **The wrong version runs:** check `command -v amw`. Put the desired installation
  directory first in `PATH`; in Bash, run `hash -r` to clear a cached binary path.
- **`upgrade` is not recognized:** rerun the public installer once to replace an
  older CLI version.
- **The version is `dev`:** use the public installer to switch to a release, or see
  the [source build instructions](docs/development.md#build-from-source).
- **An upgrade cannot write to the install directory:** rerun the installer with
  `--bin-dir` pointing to a directory you can write to. Update symlink installations
  through their installer or package manager.
- **A repository cannot be cloned or updated:** check its URL and your Git access,
  then rerun the command. Git handles SSH keys and HTTPS credentials.

## More help

```sh
amw --help
amw clone --help
amw upgrade --help
```

- [Full CLI reference](docs/cli-reference.md): configuration, repository selection,
  tags, integrations, documentation, cleanup, and team workflows.
- [Development and releases](docs/development.md): build from source, run checks,
  and publish a new CLI version.
