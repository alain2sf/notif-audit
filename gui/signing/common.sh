# Shared by create-identity.sh and remove-identity.sh. Not a program.
# shellcheck shell=bash

# The name must match IDENTITY in gui/Makefile, the id the one in Info.plist.
# shellcheck disable=SC2034  # used by the scripts that source this file
readonly IDENTITY_NAME="notif-audit local signing"
# shellcheck disable=SC2034
readonly BUNDLE_ID="io.github.alain2sf.notif-audit"
readonly SCRIPT_NAME="${0##*/}"

die() {
    echo "$SCRIPT_NAME: error: $*" >&2
    exit 1
}

usage_error() {
    echo "$SCRIPT_NAME: error: $* (see $SCRIPT_NAME --help)" >&2
    exit 2
}

# The keychain that macOS opens when you log in.
login_keychain() {
    local path
    path="$(security login-keychain)" || die "cannot find the login keychain"
    path="${path#"${path%%[![:space:]]*}"}" # leading spaces
    path="${path%\"}"
    path="${path#\"}"
    [[ -e "$path" ]] || die "the login keychain does not exist: $path"
    printf '%s\n' "$path"
}

# SHA-1 fingerprints of the certificates with exactly our name, one per line.
# SHA-1 is only a label here: it is how the security program names a
# certificate.
fingerprints() {
    local keychain="$1"
    local out
    # find-certificate fails if there is none, which is a normal answer.
    out="$(security find-certificate -a -Z -c "$IDENTITY_NAME" "$keychain" 2>/dev/null)" || return 0
    awk -v want="\"alis\"<blob>=\"$IDENTITY_NAME\"" '
        /^SHA-1 hash:/ { hash = $3 }
        index($0, want) { print hash }' <<<"$out"
}

# confirm <question>: true only for the whole word yes, typed in a terminal.
confirm() {
    local answer=""
    [[ -t 0 ]] || die "this script asks questions, so it needs a terminal"
    read -r -p "$1 Type yes to continue: " answer || true
    [[ "$answer" == "yes" ]]
}
