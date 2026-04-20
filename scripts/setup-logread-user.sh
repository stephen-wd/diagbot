#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Usage:
  sudo bash scripts/setup-logread-user.sh --pubkey-file /path/to/diagbot.pub [options]
  sudo bash scripts/setup-logread-user.sh --pubkey "ssh-ed25519 AAAA... diagbot" [options]

Options:
  --user USER            SSH user to create or update. Default: diagbot-logread
  --log-root PATH        Log directory to grant read access to. Default: /home/themartian/servers/logs
  --pubkey-file PATH     Public key file to install into authorized_keys
  --pubkey VALUE         Public key string to install into authorized_keys
  --source-ip CIDR/IP    Optional source IP restriction for authorized_keys
  --home-dir PATH        User home directory. Default: /home/<user>
  --shell PATH           Login shell. Default: /bin/bash
  --help                 Show this help

What this script does:
  1. Creates or updates a dedicated SSH user
  2. Disables password login for that user
  3. Installs the provided SSH public key with "restrict"
  4. Grants read-only ACLs to the log root and execute ACLs to parent directories

Notes:
  - This script keeps a usable shell because the current DiagBot ssh_file adapter
    runs regular remote shell commands over SSH.
  - For stronger hardening later, replace the generic shell access with a forced
    command wrapper such as command="/usr/local/bin/diagbot-logread".
EOF
}

require_root() {
  if [[ "${EUID}" -ne 0 ]]; then
    echo "error: run this script as root or with sudo" >&2
    exit 1
  fi
}

require_command() {
  local cmd="$1"
  if ! command -v "${cmd}" >/dev/null 2>&1; then
    echo "error: missing required command: ${cmd}" >&2
    exit 1
  fi
}

read_pubkey() {
  if [[ -n "${PUBKEY_FILE}" ]]; then
    cat "${PUBKEY_FILE}"
    return
  fi
  printf '%s\n' "${PUBKEY_VALUE}"
}

normalize_pubkey_line() {
  local key="$1"
  key="$(printf '%s' "${key}" | tr -d '\r' | sed 's/[[:space:]]\+$//')"
  if [[ -z "${key}" ]]; then
    echo "error: empty public key" >&2
    exit 1
  fi

  local prefix="restrict"
  if [[ -n "${SOURCE_IP}" ]]; then
    prefix="from=\"${SOURCE_IP}\",${prefix}"
  fi
  printf '%s %s\n' "${prefix}" "${key}"
}

ensure_user() {
  if id -u "${SSH_USER}" >/dev/null 2>&1; then
    usermod -d "${HOME_DIR}" -s "${LOGIN_SHELL}" "${SSH_USER}"
  else
    useradd --create-home --home-dir "${HOME_DIR}" --shell "${LOGIN_SHELL}" "${SSH_USER}"
  fi

  passwd -l "${SSH_USER}" >/dev/null 2>&1 || true
}

install_authorized_key() {
  local key_line="$1"
  local ssh_dir="${HOME_DIR}/.ssh"
  local auth_keys="${ssh_dir}/authorized_keys"

  mkdir -p "${ssh_dir}"
  touch "${auth_keys}"
  chmod 700 "${ssh_dir}"
  chmod 600 "${auth_keys}"
  chown -R "${SSH_USER}:${SSH_USER}" "${ssh_dir}"

  if ! grep -Fqx "${key_line}" "${auth_keys}"; then
    printf '%s\n' "${key_line}" >> "${auth_keys}"
  fi
}

grant_parent_traverse_acls() {
  local path="$1"
  local current
  current="$(dirname "${path}")"

  while [[ "${current}" != "/" && "${current}" != "." ]]; do
    setfacl -m "u:${SSH_USER}:--x" "${current}"
    current="$(dirname "${current}")"
  done
}

grant_log_read_acls() {
  local path="$1"
  if [[ ! -d "${path}" ]]; then
    echo "error: log root does not exist or is not a directory: ${path}" >&2
    exit 1
  fi

  grant_parent_traverse_acls "${path}"
  setfacl -R -m "u:${SSH_USER}:rX" "${path}"
  setfacl -dR -m "u:${SSH_USER}:rX" "${path}"
}

print_summary() {
  cat <<EOF
done

User:
  ${SSH_USER}

Home:
  ${HOME_DIR}

Log root:
  ${LOG_ROOT}

Authorized key restriction:
  ${AUTHORIZED_KEY_LINE}

Quick verification:
  sudo -u ${SSH_USER} test -r ${LOG_ROOT}
  sudo -u ${SSH_USER} find ${LOG_ROOT} -maxdepth 2 -type f | head

Suggested DiagBot host entry:
  ${SSH_USER}@$(hostname -f 2>/dev/null || hostname)
EOF
}

SSH_USER="diagbot-logread"
LOG_ROOT="/home/themartian/servers/logs"
PUBKEY_FILE=""
PUBKEY_VALUE=""
SOURCE_IP=""
HOME_DIR=""
LOGIN_SHELL="/bin/bash"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --user)
      SSH_USER="$2"
      shift 2
      ;;
    --log-root)
      LOG_ROOT="$2"
      shift 2
      ;;
    --pubkey-file)
      PUBKEY_FILE="$2"
      shift 2
      ;;
    --pubkey)
      PUBKEY_VALUE="$2"
      shift 2
      ;;
    --source-ip)
      SOURCE_IP="$2"
      shift 2
      ;;
    --home-dir)
      HOME_DIR="$2"
      shift 2
      ;;
    --shell)
      LOGIN_SHELL="$2"
      shift 2
      ;;
    --help|-h)
      usage
      exit 0
      ;;
    *)
      echo "error: unknown argument: $1" >&2
      usage
      exit 1
      ;;
  esac
done

require_root
require_command useradd
require_command usermod
require_command passwd
require_command setfacl
require_command getfacl

if [[ -z "${PUBKEY_FILE}" && -z "${PUBKEY_VALUE}" ]]; then
  echo "error: provide --pubkey-file or --pubkey" >&2
  usage
  exit 1
fi

if [[ -n "${PUBKEY_FILE}" && ! -f "${PUBKEY_FILE}" ]]; then
  echo "error: public key file not found: ${PUBKEY_FILE}" >&2
  exit 1
fi

if [[ -z "${HOME_DIR}" ]]; then
  HOME_DIR="/home/${SSH_USER}"
fi

PUBKEY_CONTENT="$(read_pubkey)"
AUTHORIZED_KEY_LINE="$(normalize_pubkey_line "${PUBKEY_CONTENT}")"

ensure_user
install_authorized_key "${AUTHORIZED_KEY_LINE}"
grant_log_read_acls "${LOG_ROOT}"
print_summary
