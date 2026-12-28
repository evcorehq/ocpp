#!/usr/bin/env bash
# Installs the Helm chart on the current cluster and checks it with a
# simulated station: first the default install, then an upgrade that adds
# ocpp-proxy.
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

echo "== The default install"
check "$@"
first="${token}"

echo "== With ocpp-proxy"
check "$@" --set proxy.enabled=true

if [[ "${token}" != "${first}" ]]; then
  echo "The upgrade changed the API token." >&2
  exit 1
fi

echo "The chart works."
