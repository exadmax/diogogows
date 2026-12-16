#!/usr/bin/env bash
# Apply a locally built and tested Diogows package to the existing Linux service.
# Staging contains four fixed files, SHA256SUMS and VERSION. No Internet or sudo.
set -Eeuo pipefail
umask 077
[[ $# == 2 && "$2" =~ ^[a-f0-9]{64}$ ]] || { echo 'Uso: apply-tested-update.sh PASTA SHA256_DO_MANIFESTO'; exit 2; }
stage=$(realpath -e -- "$1")
root=/opt/diogows
service=diogows.service
base=http://127.0.0.1:8090
files=(diogows VERSION www/emulator.html www/js/desktop/updates.js)
[[ "$stage" != "$root" && "$stage" != "$root/"* ]]
exec 9>"$root/.diogows-update.lock"
flock -n 9
backup=$(mktemp -d "$root/.rollback.XXXXXXXX")
changed=0
oldpid=
newpid=
pid() { systemctl show "$service" -p MainPID --value; }
owned_diogows() {
  [[ "$1" =~ ^[1-9][0-9]*$ && -O "/proc/$1" ]] || return 1
  local exe
  exe=$(readlink "/proc/$1/exe") || return 1
  [[ "$exe" == "$root/diogows" || "$exe" == "$root/diogows (deleted)" ]]
}
replace() {
  local source=$1 rel=$2 mode=$3 temp
  temp=$(mktemp "$(dirname "$root/$rel")/.diogows-swap.XXXXXXXX") || return
  if ! install -m "$mode" -- "$source" "$temp" || ! mv -fT -- "$temp" "$root/$rel"; then
    rm -f -- "$temp"
    return 1
  fi
}
healthy() {
  curl -fsS --max-time 2 "$base/api/health" | python3 -c 'import json,sys; h=json.load(sys.stdin); sys.exit(not(h.get("ok") is True and h.get("version")==sys.argv[1]))' "$1" &&
  [[ "$(curl -sS --max-time 2 -o /dev/null -w '%{http_code}' "$base/api/desk/me")" == "401" ]]
}
wait_healthy() {
  local expect=$1 former=$2 running
  for _ in {1..40}; do
    running=$(pid)
    if [[ "$running" != "$former" ]] && owned_diogows "$running" && healthy "$expect"; then return 0; fi
    sleep 1
  done
  return 1
}
rollback() {
  local status=$? current rel mode failed=0
  trap - EXIT HUP INT TERM
  if (( changed )); then
    set +e
    echo 'A versão nova não passou na verificação; restaurando a anterior.' >&2
    current=$(pid)
    for rel in "${files[@]}"; do
      mode=644; [[ "$rel" == diogows ]] && mode=755
      replace "$backup/$rel" "$rel" "$mode" || failed=1
    done
    if owned_diogows "$current"; then
      kill -TERM "$current" || failed=1
    fi
    if (( failed )) || ! wait_healthy "$previous" "$current"; then
      echo "ATENÇÃO: reversão não confirmada; cópia preservada em $backup" >&2
      exit 1
    fi
    echo "Versão $previous restaurada." >&2
  fi
  exit "$status"
}
trap rollback EXIT
trap 'exit 130' HUP INT TERM
[[ "$(systemctl show "$service" -p Restart --value)" == always ]]
oldpid=$(pid)
owned_diogows "$oldpid"
for rel in "${files[@]}"; do
  [[ -f "$stage/$rel" && ! -L "$stage/$rel" && -f "$root/$rel" && ! -L "$root/$rel" ]]
done
[[ -f "$stage/SHA256SUMS" && ! -L "$stage/SHA256SUMS" ]]
# Validate exactly the expected files, not arbitrary paths from the manifest.
checks=
for rel in "${files[@]}"; do
  line=$(cd "$stage"; sha256sum -- "$rel")
  checks+="$line"$'\n'
done
printf '%s' "$checks" | cmp -s -- "$stage/SHA256SUMS" -
[[ "$(sha256sum -- "$stage/SHA256SUMS" | cut -d ' ' -f1)" == "$2" ]]
version=$(cat "$stage/VERSION")
previous=$(cat "$root/VERSION")
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ && "$previous" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ && "$version" != "$previous" ]]
[[ "$(printf '%s\n' "$previous" "$version" | sort -V | tail -1)" == "$version" ]]
healthy "$previous"
for rel in "${files[@]}"; do
  mkdir -p "$backup/$(dirname "$rel")"
  cp -p -- "$root/$rel" "$backup/$rel"
done
changed=1
for rel in "${files[@]}"; do
  mode=644; [[ "$rel" == diogows ]] && mode=755
  replace "$stage/$rel" "$rel" "$mode"
done
[[ "$(pid)" == "$oldpid" ]] && owned_diogows "$oldpid"
kill -TERM "$oldpid"
wait_healthy "$version" "$oldpid"
for rel in www/emulator.html www/js/desktop/updates.js; do
  curl -fsS --max-time 10 "$base/${rel#www/}" | cmp -s "$stage/$rel" -
done
changed=0
echo "Diogows $previous -> $version; API, banco e front-end verificados; backup: $backup"
