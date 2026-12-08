#!/usr/bin/env bash
# Build assets locally or in GitHub Actions; publishing is handled by the workflow.
set -euo pipefail

fail() { printf 'amr-workspace release: %s\n' "$*" >&2; exit 1; }
[[ $# -ge 2 && $# -le 3 ]] || fail 'Usage: bash scripts/build-release.sh v1.2.3 OWNER/REPO [output-directory]'
version=$1
repository=$2
output_dir=${3:-dist}
[[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z0-9][A-Za-z0-9.-]*)?$ ]] || fail 'Expected a version tag such as v1.2.3.'
[[ $repository =~ ^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_.-]+$ && ${repository#*/} != . && ${repository#*/} != .. ]] || fail 'Expected a GitHub repository in OWNER/REPO format.'
[[ -n $output_dir ]] || fail 'Output directory must not be empty.'
for dependency in go tar sed mkdir mktemp mv rm chmod; do
    command -v "$dependency" >/dev/null 2>&1 || fail "Required command not found: $dependency."
done
if command -v sha256sum >/dev/null 2>&1; then checksum_tool=sha256sum
elif command -v shasum >/dev/null 2>&1; then checksum_tool=shasum
else fail 'sha256sum or shasum is required.'; fi

script_parent=${BASH_SOURCE[0]%/*}
source_dir=$(CDPATH= cd -- "$script_parent/.." && pwd -P)
case "$output_dir" in /*) ;; *) output_dir=$PWD/$output_dir ;; esac
mkdir -p "$output_dir"
output_dir=$(CDPATH= cd -- "$output_dir" && pwd -P)
assets=()
for platform in darwin linux; do
    for architecture in amd64 arm64; do
        assets+=("amr-workspace_${version}_${platform}_${architecture}.tar.gz")
    done
done
assets+=(install.sh checksums.txt)
for asset in "${assets[@]}"; do
    [[ ! -e $output_dir/$asset && ! -L $output_dir/$asset ]] || fail "Refusing to overwrite an existing asset: $output_dir/$asset"
done
staging_dir=$(mktemp -d "$output_dir/.build-release.XXXXXX")
trap 'rm -rf "$staging_dir"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
for platform in darwin linux; do
    for architecture in amd64 arm64; do
        printf 'Building %s/%s...\n' "$platform" "$architecture"
        binary_dir=$staging_dir/$platform-$architecture
        mkdir -p "$binary_dir"
        (
            cd -- "$source_dir"
            CGO_ENABLED=0 GOOS=$platform GOARCH=$architecture \
                go build -mod=readonly -trimpath -ldflags="-s -w -X amr-workspace/internal/buildinfo.Version=$version -X amr-workspace/internal/buildinfo.Repository=$repository" -o "$binary_dir/amw" ./cmd/amw
        )
        tar -czf "$staging_dir/amr-workspace_${version}_${platform}_${architecture}.tar.gz" -C "$binary_dir" amw
    done
done
# Published installers work directly from curl without --repo or a local checkout.
sed "s|__GITHUB_REPOSITORY__|$repository|g" "$source_dir/install.sh" > "$staging_dir/install.sh"
chmod 0755 "$staging_dir/install.sh"
(
    cd -- "$staging_dir"
    if [[ $checksum_tool == sha256sum ]]; then
        sha256sum ./*.tar.gz install.sh > checksums.txt
    else
        shasum -a 256 ./*.tar.gz install.sh > checksums.txt
    fi
    # Remove the optional ./ prefix so the manifest has identical names on every host.
    sed 's|  \./|  |' checksums.txt > checksums.normalized
    mv checksums.normalized checksums.txt
)
for asset in "${assets[@]}"; do mv "$staging_dir/$asset" "$output_dir/$asset"; done
printf 'Release assets ready in %s\n' "$output_dir"
