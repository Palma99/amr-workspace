#!/usr/bin/env bash
# Test release downloads offline; never use the network or the user's install directory.
set -euo pipefail

script_parent=${BASH_SOURCE[0]%/*}
repo_root=$(CDPATH= cd -- "$script_parent/.." && pwd -P)
test_root=$(mktemp -d "${TMPDIR:-/tmp}/amr-install-test.XXXXXX")
trap 'rm -rf "$test_root"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }

fake_bin=$test_root/fake-bin
fixture_dir=$test_root/releases
mkdir -p "$fake_bin" "$fixture_dir" "$test_root/home" "$test_root/package"
printf '#!/usr/bin/env bash\nexit 0\n' > "$test_root/package/amw"
for platform in darwin linux; do
    for architecture in amd64 arm64; do
        tar -czf "$fixture_dir/amr-workspace_v1.2.3_${platform}_${architecture}.tar.gz" -C "$test_root/package" amw
    done
done
write_checksums() {
    (
        cd -- "$1"
        if command -v sha256sum >/dev/null 2>&1; then
            sha256sum ./*.tar.gz
        else
            shasum -a 256 ./*.tar.gz
        fi
    ) | sed 's|  \./|  |' > "$1/checksums.txt"
}
write_checksums "$fixture_dir"

cat > "$fake_bin/uname" <<'FAKE'
#!/usr/bin/env bash
case "$1" in
    -s) printf '%s\n' "${TEST_OS:-Linux}" ;;
    -m) printf '%s\n' "${TEST_ARCH:-x86_64}" ;;
    *) exit 1 ;;
esac
FAKE
cat > "$fake_bin/curl" <<'FAKE'
#!/usr/bin/env bash
set -euo pipefail
output=
url=
while [[ $# -gt 0 ]]; do
    case "$1" in
        --output) output=$2; shift 2 ;;
        --write-out|--proto|--proto-redir|--retry|--connect-timeout|--max-time) shift 2 ;;
        --*) shift ;;
        *) url=$1; shift ;;
    esac
done
printf '%s\n' "$url" >> "$TEST_CURL_LOG"
[[ ${TEST_DOWNLOAD_FAIL:-0} == 0 ]] || exit 22
case "$url" in
    https://github.com/test-org/amr-workspace/releases/latest)
        printf 'https://github.com/test-org/amr-workspace/releases/tag/v1.2.3'
        ;;
    https://github.com/test-org/amr-workspace/releases/download/v1.2.3/*)
        asset=${url##*/}
        [[ -f $TEST_FIXTURES/$asset ]] || exit 22
        cp "$TEST_FIXTURES/$asset" "$output"
        if [[ $asset == checksums.txt ]]; then
            if [[ ${TEST_MISSING_CHECKSUM:-0} == 1 ]]; then
                printf '%064d  unrelated.tar.gz\n' 0 > "$output"
            elif [[ ${TEST_DUPLICATE_CHECKSUM:-0} == 1 ]]; then
                cat "$TEST_FIXTURES/$asset" >> "$output"
            fi
        elif [[ ${TEST_CORRUPT:-0} == 1 ]]; then
            printf 'corruption' >> "$output"
        fi
        ;;
    *) exit 22 ;;
esac
FAKE
# Any accidental compilation or Git dependency makes the installer tests fail.
for dependency in go git; do
    printf '#!/usr/bin/env bash\nexit 99\n' > "$fake_bin/$dependency"
done
chmod +x "$fake_bin/"*
export PATH="$fake_bin:$PATH"
export HOME="$test_root/home"
export AMR_REPO=test-org/amr-workspace
export TEST_FIXTURES=$fixture_dir
export TEST_CURL_LOG=$test_root/curl.log

cd "$test_root"
destination=$test_root/bin\ with\ spaces
bash "$repo_root/install.sh" --bin-dir "$destination" > "$test_root/output"
[[ -x $destination/amw ]] || fail 'Binary not installed.'
"$destination/amw" --help || fail 'Installed binary is not runnable.'
[[ $(< "$test_root/output") == *'export PATH='* ]] || fail 'Missing PATH instructions.'
[[ $(< "$TEST_CURL_LOG") == *'/releases/tag/'* ]] && fail 'Installer tried to download a release page as an asset.'
[[ $(< "$TEST_CURL_LOG") == *'/releases/download/v1.2.3/checksums.txt'* ]] || fail 'Downloads were not pinned to the resolved tag.'

# Mapping includes Apple Silicon, Intel Macs and Linux ARM64.
for combination in 'Darwin arm64 darwin_arm64' 'Darwin x86_64 darwin_amd64' 'Linux aarch64 linux_arm64'; do
    read -r os architecture asset_suffix <<< "$combination"
    : > "$TEST_CURL_LOG"
    TEST_OS=$os TEST_ARCH=$architecture bash "$repo_root/install.sh" --version v1.2.3 --bin-dir "$destination" > "$test_root/output"
    [[ $(< "$TEST_CURL_LOG") == *"amr-workspace_v1.2.3_${asset_suffix}.tar.gz"* ]] || fail 'Wrong release architecture.'
    [[ $(< "$TEST_CURL_LOG") != *'/releases/latest'* ]] || fail 'Pinned version resolved latest unnecessarily.'
done

for failure in TEST_CORRUPT TEST_DOWNLOAD_FAIL TEST_MISSING_CHECKSUM TEST_DUPLICATE_CHECKSUM; do
    printf 'previous binary\n' > "$destination/amw"
    if env "$failure=1" bash "$repo_root/install.sh" --version v1.2.3 --bin-dir "$destination" > "$test_root/output" 2>&1; then
        fail "Ignored download/integrity failure: $failure."
    fi
    [[ $(< "$destination/amw") == 'previous binary' ]] || fail 'Download/integrity failure replaced the old binary.'
done

# A valid checksum does not excuse an archive with unexpected paths or a bad binary.
bad_fixtures=$test_root/bad-releases
mkdir -p "$bad_fixtures"
cp "$fixture_dir/"*.tar.gz "$bad_fixtures/"
printf 'unexpected\n' > "$test_root/package/extra.txt"
asset=amr-workspace_v1.2.3_linux_amd64.tar.gz
tar -czf "$bad_fixtures/$asset" -C "$test_root/package" amw extra.txt
write_checksums "$bad_fixtures"
if TEST_FIXTURES=$bad_fixtures bash "$repo_root/install.sh" --version v1.2.3 --bin-dir "$destination" > "$test_root/output" 2>&1; then fail 'Unexpected archive contents accepted.'; fi
printf '#!/usr/bin/env bash\nexit 1\n' > "$test_root/package/amw"
tar -czf "$bad_fixtures/$asset" -C "$test_root/package" amw
write_checksums "$bad_fixtures"
if TEST_FIXTURES=$bad_fixtures bash "$repo_root/install.sh" --version v1.2.3 --bin-dir "$destination" > "$test_root/output" 2>&1; then fail 'Non-working binary installed.'; fi
[[ $(< "$destination/amw") == 'previous binary' ]] || fail 'Archive/runtime failure replaced the old binary.'

mkdir -p "$test_root/symlink-bin"
printf 'keep target\n' > "$test_root/link-target"
ln -s "$test_root/link-target" "$test_root/symlink-bin/amw"
if bash "$repo_root/install.sh" --version v1.2.3 --bin-dir "$test_root/symlink-bin" > "$test_root/output" 2>&1; then fail 'Existing symbolic link replaced.'; fi
[[ -L $test_root/symlink-bin/amw && $(< "$test_root/link-target") == 'keep target' ]] || fail 'Symlink changed.'
mkdir -p "$test_root/directory-bin/amw"
if bash "$repo_root/install.sh" --version v1.2.3 --bin-dir "$test_root/directory-bin" > "$test_root/output" 2>&1; then fail 'Directory replaced.'; fi

if TEST_OS=FreeBSD bash "$repo_root/install.sh" --bin-dir "$destination" > "$test_root/output" 2>&1; then fail 'Unsupported OS accepted.'; fi
if TEST_ARCH=riscv64 bash "$repo_root/install.sh" --bin-dir "$destination" > "$test_root/output" 2>&1; then fail 'Unsupported architecture accepted.'; fi
if bash "$repo_root/install.sh" --version ../bad --bin-dir "$destination" > "$test_root/output" 2>&1; then fail 'Invalid version accepted.'; fi
if bash "$repo_root/install.sh" --repo bad --bin-dir "$destination" > "$test_root/output" 2>&1; then fail 'Invalid repository accepted.'; fi
if bash "$repo_root/install.sh" --bin-dir > "$test_root/output" 2>&1; then fail 'Missing value accepted.'; fi
if bash "$repo_root/install.sh" --bin-dir '' > "$test_root/output" 2>&1; then fail 'Empty destination accepted.'; fi
if bash "$repo_root/install.sh" --unknown > "$test_root/output" 2>&1; then fail 'Unknown flag accepted.'; fi

# The public curl | bash form must work without any local checkout or Go compiler.
cat "$repo_root/install.sh" | bash -s -- --version v1.2.3 --bin-dir "$destination" > "$test_root/output"
"$destination/amw" --help || fail 'Piped installer did not replace the old binary.'
bash "$repo_root/install.sh" --version v1.2.3 > "$test_root/output"
[[ -x $HOME/.local/bin/amw ]] || fail 'Wrong default install directory.'
[[ ! -e $HOME/.bashrc && ! -e $HOME/.bash_profile && ! -e $HOME/.zshrc && ! -e $HOME/.profile ]] || fail 'Shell profile changed.'
shopt -s nullglob dotglob
leftovers=("$destination"/.amr-workspace-install.*)
[[ ${#leftovers[@]} -eq 0 ]] || fail 'Temporary installation files remain.'
printf 'Release installer checks passed.\n'
