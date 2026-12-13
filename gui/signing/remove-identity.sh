#!/usr/bin/env bash
#
# Removes what create-identity.sh created.
set -euo pipefail

# shellcheck source=common.sh
source "$(dirname "${BASH_SOURCE[0]}")/common.sh"

usage() {
    cat <<EOF
Usage: $SCRIPT_NAME [-h | --help]

Deletes the certificate "$IDENTITY_NAME" and its private key
from your login keychain, after showing the fingerprint and asking. Nothing
else in the keychain is touched.

Then offers to withdraw the Full Disk Access of the application. Both
questions are answered no unless you type yes.

Applications that are signed already keep working. Create a new certificate
with create-identity.sh; it is a different one, so macOS will ask for Full Disk
Access again.
EOF
}

main() {
    case "${1:-}" in
        "") ;;
        -h|--help) usage; exit 0 ;;
        *) usage_error "unexpected argument: $1" ;;
    esac

    local keychain found hash
    keychain="$(login_keychain)"
    found="$(fingerprints "$keychain")"
    if [[ -z "$found" ]]; then
        echo "There is no certificate \"$IDENTITY_NAME\" in $keychain."
    else
        echo "Found \"$IDENTITY_NAME\" in $keychain:"
        while IFS= read -r hash; do
            echo "  Fingerprint: $hash"
        done <<<"$found"
        if confirm "Delete the certificate and its private key?"; then
            while IFS= read -r hash; do
                security delete-identity -Z "$hash" "$keychain" >/dev/null ||
                    die "could not delete $hash"
            done <<<"$found"
            [[ -z "$(fingerprints "$keychain")" ]] || die "a certificate with this name is still there"
            echo "Deleted."
        else
            echo "Kept."
        fi
    fi

    echo
    if confirm "Withdraw the Full Disk Access of $BUNDLE_ID?"; then
        tccutil reset SystemPolicyAllFiles "$BUNDLE_ID"
    else
        echo "Kept."
    fi
}

main "$@"
