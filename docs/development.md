# Development and releases

These instructions are for contributors and maintainers. To install the CLI
without a Go toolchain, use the [public installer](../README.md#install).

The CLI uses [Cobra](https://github.com/spf13/cobra) for commands and shell
completion, and [Viper](https://github.com/spf13/viper) for TOML configuration.

Run the commands below from a clone of this repository. Building requires Go 1.26
or later and Git.

## Build from source

Developers can still install from a checkout using Go 1.26 or later:

```sh
go install ./cmd/amw
```

This installs in `GOBIN`, or `$(go env GOPATH)/bin` when `GOBIN` is not set.
Direct source builds report `dev` with `amw --version`. To replace a source build
with the latest stable release, specify its repository:

```sh
amw upgrade --repo palma99/amr-workspace
```

Release builds embed the version tag and repository through the release builder.

## Publish a release

The GitHub Actions workflow in `.github/workflows/release.yml` tests the code,
builds binaries for the four supported platforms, and publishes a GitHub Release
when a version tag is pushed:

```sh
git tag v0.1.0
git push origin v0.1.0
```

Push the workflow and scripts to the repository before pushing the tag. Ensure
GitHub Actions is enabled and allowed to write release contents. The workflow
uses the repository's built-in `GITHUB_TOKEN`; no personal access token is needed.
Tags such as `v0.2.0-rc.1` produce prereleases, which are not used by the default
latest-stable installer. An explicit `--version` can install a prerelease.

Each release includes:

- `amr-workspace_<tag>_darwin_amd64.tar.gz`
- `amr-workspace_<tag>_darwin_arm64.tar.gz`
- `amr-workspace_<tag>_linux_amd64.tar.gz`
- `amr-workspace_<tag>_linux_arm64.tar.gz`
- `checksums.txt` and an `install.sh` with the repository address embedded.

Each archive contains the `amw` executable.

To build the same assets locally without publishing (requires Go):

```sh
bash scripts/build-release.sh v0.1.0 palma99/amr-workspace dist
```

The builder refuses to overwrite existing release assets. Use a fresh output
directory for another build. Release assets in `dist/` are ignored by Git.

## Configuration compatibility

Keep the AMW identifier independent of the schema version. Bump `configVersion`
when older writers cannot safely round-trip a new field. Include migration and
rejection tests for shared and local configuration changes.

## Local checks

Pull requests and pushes to main run formatting, vet, race tests and installer
checks on Linux and macOS.

```sh
go run ./cmd/amw --help
go run ./cmd/amw create --help
go run ./cmd/amw init --help
go run ./cmd/amw docs add --help
go run ./cmd/amw update --help
go run ./cmd/amw reorganize --help
go run ./cmd/amw clean --help
go run ./cmd/amw tag --help
go run ./cmd/amw integrate --help
go run ./cmd/amw sync --help
go run ./cmd/amw clone --help
gofmt -l .
for script in install.sh scripts/build-release.sh scripts/test-install.sh; do bash -n "$script"; done
bash scripts/test-install.sh
go test -race -count=1 ./...
go vet ./...
```
