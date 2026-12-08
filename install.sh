#!/usr/bin/env bash
# Download a prebuilt GitHub Release binary. Compatible with Bash 3.2+.
set -euo pipefail

usage() {
    cat <<'HELP'
Usage: bash install.sh [--bin-dir DIRECTORY] [--version TAG] [--repo OWNER/REPO]

Install the prebuilt amw command from amr-workspace for macOS or Linux (Intel/AMD64 or ARM64).
Requires Bash 3.2+, curl, tar and sha256sum or shasum. No Go compiler is needed.

Options:
  --bin-dir DIRECTORY  Install directory (default: $HOME/.local/bin).
  --version TAG        Release tag, e.g. v1.2.3 (default: latest stable release).
  --repo OWNER/REPO    GitHub repository (also configurable through AMR_REPO).
  -h, --help           Show this help.

Published release installers already know their GitHub repository. When running
this file from the source checkout, supply --repo OWNER/REPO or set AMR_REPO.
Existing regular binaries are replaced after download, checksum and runtime checks.
Shell profiles are not edited. Git is required for subsequent workspace operations.
HELP
}

fail() {
    printf 'amr-workspace installer: %s\n' "$*" >&2
    exit 1
}

# Replaced automatically by scripts/build-release.sh in published installers.
repository=${AMR_REPO:-__GITHUB_REPOSITORY__}
version=latest
bin_dir=${HOME:+"$HOME/.local/bin"}
while [[ $# -gt 0 ]]; do
    case "$1" in
        --bin-dir|--version|--repo)
            [[ $# -ge 2 && -n $2 ]] || fail "$1 requires a value."
            case "$1" in
                --bin-dir) bin_dir=$2 ;;
                --version) version=$2 ;;
                --repo) repository=$2 ;;
            esac
            shift 2
            ;;
        -h|--help) usage; exit 0 ;;
        *) fail "Unknown argument: $1. Use --help for usage." ;;
    esac
done
[[ -n $bin_dir ]] || fail 'HOME is unset; supply --bin-dir DIRECTORY.'
[[ $repository =~ ^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_.-]+$ && ${repository#*/} != . && ${repository#*/} != .. ]] ||
    fail 'Specify the GitHub repository with --repo OWNER/REPO (or AMR_REPO).'
valid_version() {
    [[ $1 =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z0-9][A-Za-z0-9.-]*)?$ ]]
}
[[ $version == latest ]] || valid_version "$version" || fail 'Version must be a release tag such as v1.2.3 or v1.2.3-rc.1.'

for dependency in curl tar uname mkdir mktemp chmod mv rm; do
    command -v "$dependency" >/dev/null 2>&1 || fail "Required command not found: $dependency. Install it and retry."
done
if command -v sha256sum >/dev/null 2>&1; then
    checksum_tool=sha256sum
elif command -v shasum >/dev/null 2>&1; then
    checksum_tool=shasum
else
    fail 'Required command not found: sha256sum or shasum.'
fi
case "$(uname -s)" in
    Darwin) platform=darwin ;;
    Linux) platform=linux ;;
    *) fail 'Supported operating systems: macOS and Linux.' ;;
esac
case "$(uname -m)" in
    x86_64|amd64) architecture=amd64 ;;
    arm64|aarch64) architecture=arm64 ;;
    *) fail 'Supported architectures: Intel/AMD64 and ARM64.' ;;
esac

# Pin all downloads to a single tag, even if a new release appears mid-install.
release_root=https://github.com/$repository/releases
curl_options=(--fail --silent --show-error --location --proto '=https' --proto-redir '=https' --retry 3 --connect-timeout 15 --max-time 180)
if [[ $version == latest ]]; then
    resolved=$(curl "${curl_options[@]}" --output /dev/null --write-out '%{url_effective}' "$release_root/latest") ||
        fail "Cannot find the latest release of $repository. Check the repository URL and that a public release exists."
    prefix=$release_root/tag/
    [[ $resolved == "$prefix"* ]] || fail "Cannot resolve a release tag for $repository. Specify --version TAG."
    version=${resolved#"$prefix"}
    valid_version "$version" || fail 'The latest release does not have a supported version tag.'
fi
asset=amr-workspace_${version}_${platform}_${architecture}.tar.gz
release_url=$release_root/download/$version

case "$bin_dir" in
    /*) ;;
    *) bin_dir=$PWD/$bin_dir ;;
esac
mkdir -p "$bin_dir" || fail "Cannot create $bin_dir. Choose a writable --bin-dir."
bin_dir=$(CDPATH= cd -- "$bin_dir" && pwd -P)
[[ -w $bin_dir ]] || fail "Directory is not writable: $bin_dir."
target=$bin_dir/amw
check_target() {
    [[ ! -L $target ]] || fail "Refusing to replace symbolic link: $target. Choose another --bin-dir."
    [[ ! -e $target || -f $target ]] || fail "Destination is not a regular file: $target."
}
check_target
staging_dir=$(mktemp -d "$bin_dir/.amr-workspace-install.XXXXXX") || fail "Cannot create a temporary directory in $bin_dir."
trap 'rm -rf "$staging_dir"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

printf 'Downloading amr-workspace %s for %s/%s...\n' "$version" "$platform" "$architecture"
curl "${curl_options[@]}" --output "$staging_dir/$asset" "$release_url/$asset" ||
    fail "Cannot download $asset. Check that the release contains this platform's binary."
curl "${curl_options[@]}" --output "$staging_dir/checksums.txt" "$release_url/checksums.txt" ||
    fail 'Cannot download release checksums; the existing installation was not changed.'
expected_checksum=
while read -r checksum filename; do
    if [[ $filename == "$asset" ]]; then
        [[ -z $expected_checksum && $checksum =~ ^[0-9a-f]{64}$ ]] || fail 'Invalid or duplicate release checksum.'
        expected_checksum=$checksum
    fi
done < "$staging_dir/checksums.txt"
[[ -n $expected_checksum ]] || fail "No checksum found for $asset."
if [[ $checksum_tool == sha256sum ]]; then
    actual_checksum=$(sha256sum < "$staging_dir/$asset")
else
    actual_checksum=$(shasum -a 256 < "$staging_dir/$asset")
fi
actual_checksum=${actual_checksum%% *}
[[ $actual_checksum == "$expected_checksum" ]] || fail 'Checksum mismatch; the existing installation was not changed.'

# The release archive contains exactly one file, never paths outside staging.
archive_contents=$(tar -tzf "$staging_dir/$asset") || fail 'Cannot read the release archive.'
[[ $archive_contents == amw ]] || fail 'Unexpected release archive contents.'
tar -xzf "$staging_dir/$asset" -C "$staging_dir" amw || fail 'Cannot extract the release binary.'
[[ -f $staging_dir/amw && ! -L $staging_dir/amw ]] || fail 'The release binary is not a regular file.'
chmod 0755 "$staging_dir/amw"
"$staging_dir/amw" --help >/dev/null ||
    fail 'The downloaded binary could not run; the existing installation was not changed.'
check_target
mv -f "$staging_dir/amw" "$target" || fail "Cannot install the binary at $target."
printf 'Installed amw %s: %s\n' "$version" "$target"

case ":${PATH-}:" in
    *":$bin_dir:"*) ;;
    *)
        printf '\nAdd the install directory to PATH in your shell profile, or run:\n'
        printf '  export PATH=%q:"$PATH"\n' "$bin_dir"
        ;;
esac
existing=$(command -v amw || true)
if [[ -n $existing && ! $existing -ef $target ]]; then
    printf '\nAnother installation is currently selected by PATH: %s\n' "$existing"
    printf 'Put the new directory first in PATH, or choose the existing binary directory with --bin-dir.\n'
fi
printf '\nVerify with:\n  %q --help\n' "$target"
