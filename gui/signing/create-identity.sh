#!/usr/bin/env bash
#
# Creates the local certificate that signs the notif-audit application.
set -euo pipefail

# shellcheck source=common.sh
source "$(dirname "${BASH_SOURCE[0]}")/common.sh"

readonly OPENSSL="/opt/local/bin/openssl"
readonly DAYS=3650

usage() {
    cat <<EOF
Usage: $SCRIPT_NAME [-h | --help]

Creates a certificate "$IDENTITY_NAME" and its private key, and
puts both in your login keychain. 'make app' signs the application with it, so
that macOS recognises a new build as the same application and keeps its Full
Disk Access.

If the certificate exists already, nothing is changed. The certificate is not
trusted by macOS or by anybody else, and needs no administrator rights.

Keep the key to yourself: a program signed with it could get the Full Disk
Access of the application. When macOS asks whether codesign may use the key,
choose Allow, not Always Allow.

To remove everything again: remove-identity.sh
EOF
}

workdir=""
cleanup() {
    [[ -z "$workdir" ]] || rm -rf "$workdir"
}
trap cleanup EXIT

main() {
    case "${1:-}" in
        "") ;;
        -h|--help) usage; exit 0 ;;
        *) usage_error "unexpected argument: $1" ;;
    esac
    [[ -x "$OPENSSL" ]] || die "$OPENSSL not found (MacPorts port: openssl3)"

    local keychain existing
    keychain="$(login_keychain)"
    existing="$(fingerprints "$keychain")"
    if [[ -n "$existing" ]]; then
        echo "The certificate \"$IDENTITY_NAME\" exists already. Nothing was changed."
        echo "Fingerprint: $existing"
        return 0
    fi

    umask 077
    workdir="$(mktemp -d)"
    cat >"$workdir/request.cnf" <<EOF
[req]
distinguished_name = name
x509_extensions = extensions
prompt = no
[name]
CN = $IDENTITY_NAME
[extensions]
basicConstraints = critical, CA:false
keyUsage = critical, digitalSignature
extendedKeyUsage = critical, codeSigning
EOF
    "$OPENSSL" req -x509 -newkey rsa:3072 -sha256 -days "$DAYS" -nodes \
        -config "$workdir/request.cnf" \
        -keyout "$workdir/key.pem" -out "$workdir/certificate.pem" 2>"$workdir/log" ||
        die "could not create the certificate: $(<"$workdir/log")"

    # The password protects the file only until it is imported and deleted.
    # 'security' can only take it as an argument, which other programs of this
    # user could see for a moment. They could read the file as well.
    local password
    password="$("$OPENSSL" rand -hex 24)"
    "$OPENSSL" pkcs12 -export -name "$IDENTITY_NAME" \
        -inkey "$workdir/key.pem" -in "$workdir/certificate.pem" \
        -out "$workdir/identity.p12" -passout file:<(printf '%s\n' "$password")

    # -x: the key cannot be exported again. No -A and no -T: no program may use
    # the key without asking.
    security import "$workdir/identity.p12" -k "$keychain" -f pkcs12 -x -P "$password" >/dev/null ||
        die "could not import the certificate"

    local created
    created="$(fingerprints "$keychain")"
    [[ -n "$created" ]] || die "the certificate is not in the keychain after the import"
    echo "Created \"$IDENTITY_NAME\" in $keychain"
    echo "Fingerprint: $created"
    echo
    echo "Next: make app. When macOS asks for the key, choose Allow, not Always Allow."
}

main "$@"
