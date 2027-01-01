#!/usr/bin/env bash
# Installs the Helm chart on the current cluster and checks it with a
# simulated station: first the default install, then an upgrade that adds
# ocpp-proxy and a second core, then an install after an uninstall. It also
# checks who can reach the queue and the gateway.
#
#   packaging/test/check-chart.sh [helm option...]
#
# The options go to Helm. CI uses them to name the images that it built.
set -euo pipefail

cd "$(dirname "$0")/../.."

release=check
forwards=()

stop_forwards() {
  if ((${#forwards[@]})); then
    kill "${forwards[@]}" 2>/dev/null || true
    wait "${forwards[@]}" 2>/dev/null || true
  fi
  forwards=()
}

report() {
  local code=$?
  stop_forwards
  if ((code)); then
    kubectl get pods --output wide || true
    kubectl logs --selector "app.kubernetes.io/instance=${release}" \
      --all-containers --prefix --tail 30 || true
  fi
}
trap report EXIT

# check <helm option...>: installs or upgrades, then runs the station.
check() {
  helm upgrade "${release}" charts/ocpp --install --wait --timeout 4m "$@"

  token="$(kubectl get secret "${release}-engine" \
    --output 'jsonpath={.data.api-token}' | base64 --decode)"

  kubectl port-forward "service/${release}-core" 18080:8080 >/dev/null &
  forwards+=("$!")
  kubectl port-forward "service/${release}-stations" 19000:9000 >/dev/null &
  forwards+=("$!")

  for port in 18080 19000; do
    for _ in {1..50}; do
      (: <"/dev/tcp/127.0.0.1/${port}") 2>/dev/null && break
      sleep 0.2
    done
  done

  OCPP_API_TOKEN="${token}" go run ./scripts/station \
    -api http://127.0.0.1:18080 -stations ws://127.0.0.1:19000

  stop_forwards
}

fail() {
  echo "$*" >&2
  exit 1
}

# expect <text> <command...>: the output of the command has the text.
expect() {
  local want="$1" got
  shift
  got="$("$@" 2>&1)" || true
  [[ "${got}" == *"${want}"* ]] || fail "$*: got ${got}, want ${want}"
}

# checksum <helm option...>: the annotation that starts the pods again.
checksum() {
  helm template "${release}" charts/ocpp "$@" | grep checksum/urls
}

echo "== A switch to another database starts the pods again"
url=database.url=postgres://ocpp@db/ocpp
bundled="$(checksum --set "${url}")"
external="$(checksum --set "${url},database.enabled=false")"
[[ "${bundled}" != "${external}" ]] ||
  fail "The pods keep the old database."

echo "== The default install"
check "$@"
first="${token}"

echo "== The queue wants a password, and other pods do not reach it"
queue=(kubectl exec "${release}-queue-0" --)
expect NOAUTH "${queue[@]}" valkey-cli ping
# shellcheck disable=SC2016 # The shell of the pod reads the variable.
expect PONG "${queue[@]}" sh -c \
  'REDISCLI_AUTH="${QUEUE_PASSWORD}" valkey-cli ping'
expect "no answer" kubectl run stranger --rm --stdin --restart Never \
  --image valkey/valkey:9 --command -- sh -c \
  "timeout 5 valkey-cli -h ${release}-queue ping || echo no answer"

echo "== With ocpp-proxy and two cores"
check "$@" --set proxy.enabled=true,core.replicas=2
[[ "${token}" == "${first}" ]] || fail "The upgrade changed the API token."

# 40 for each of the two cores and for a third during an update, and 20 more.
expect 140 kubectl exec "${release}-database-0" -- \
  psql -U ocpp -d ocpp -tAc "SHOW max_connections"

echo "== Behind ocpp-proxy, other pods do not reach the gateway"
# shellcheck disable=SC2016 # The shell of the pod reads the variable.
expect "stations open, gateway closed" kubectl run stranger --rm --stdin \
  --restart Never --image valkey/valkey:9 --command -- bash -c '
    try() {
      timeout 5 bash -c ": </dev/tcp/$0-$1/9000" 2>/dev/null &&
        echo -n open || echo -n closed
    }
    echo "stations $(try stations), gateway $(try gateway)"' "${release}"

echo "== Again, after an uninstall"
helm uninstall "${release}" --wait
check "$@"
[[ "${token}" == "${first}" ]] || fail "The new install has other secrets."

echo "The chart works."
