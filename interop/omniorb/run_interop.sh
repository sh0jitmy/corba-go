#!/usr/bin/env bash
set -euo pipefail

TMPDIR="$(mktemp -d)"
PIDS=()

cleanup() {
  for pid in "${PIDS[@]:-}"; do
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  done
  rm -rf "$TMPDIR"
}
trap cleanup EXIT

wait_for_file() {
  local file="$1"
  for _ in $(seq 1 50); do
    if [[ -s "$file" ]]; then
      return 0
    fi
    sleep 0.1
  done
  echo "ERROR: timed out waiting for $file" >&2
  return 1
}

echo "=== 1. Starting corba-go interop server (with OTel /metrics) ==="
/app/bin/go_server \
  -port 0 \
  -host 127.0.0.1 \
  -ior-file "$TMPDIR/go_server.ior" \
  -metrics-addr 127.0.0.1:19090 &
PIDS+=($!)
wait_for_file "$TMPDIR/go_server.ior"
GO_IOR="$(cat "$TMPDIR/go_server.ior")"
echo "corba-go IOR: $GO_IOR"

echo "=== 2. Validating corba-go IOR with omniORB catior ==="
catior "$GO_IOR"

echo "=== 3. Running omniORB Python3 Client -> corba-go Server ==="
python3 /app/py_client.py "$GO_IOR"

echo "=== 4. Verifying OpenTelemetry Prometheus /metrics on corba-go Server ==="
METRICS="$(curl -fsS --noproxy '*' http://127.0.0.1:19090/metrics)"
echo "$METRICS" | grep -q "corba_iiop_requests"
echo "$METRICS" | grep -q "corba_iiop_request_duration_seconds"
echo "$METRICS" | grep -q "corba_iiop_errors"
curl -fsS --noproxy '*' http://127.0.0.1:19090/healthz | grep -q '"status":"ok"'
echo "PASS: OpenTelemetry /metrics and /healthz verified"

echo "=== 5. Starting omniORB Python3 Server ==="
python3 /app/py_server.py --ior-file "$TMPDIR/py_server.ior" &
PIDS+=($!)
wait_for_file "$TMPDIR/py_server.ior"
PY_IOR="$(cat "$TMPDIR/py_server.ior")"
echo "omniORB IOR: $PY_IOR"

echo "=== 6. Running corba-go Client -> omniORB Python3 Server ==="
/app/bin/go_client -ior "$PY_IOR"

echo "=== 7. Verifying omniORB connectivity with corba-go naming-service & event-service ==="
/app/bin/naming-service \
  -host 127.0.0.1 \
  -port 0 \
  -ior-host 127.0.0.1 \
  -ior-file "$TMPDIR/naming.ior" \
  -metrics-addr 127.0.0.1:19091 &
PIDS+=($!)

/app/bin/event-service \
  -host 127.0.0.1 \
  -port 0 \
  -ior-host 127.0.0.1 \
  -ior-file "$TMPDIR/event.ior" \
  -metrics-addr 127.0.0.1:19092 &
PIDS+=($!)

wait_for_file "$TMPDIR/naming.ior"
wait_for_file "$TMPDIR/event.ior"
NAMING_IOR="$(cat "$TMPDIR/naming.ior")"
EVENT_IOR="$(cat "$TMPDIR/event.ior")"

catior "$NAMING_IOR"
catior "$EVENT_IOR"
python3 /app/py_services_check.py --naming-ior "$NAMING_IOR" --event-ior "$EVENT_IOR"

curl -fsS --noproxy '*' http://127.0.0.1:19091/healthz | grep -q '"status":"ok"'
curl -fsS --noproxy '*' http://127.0.0.1:19091/metrics | grep -q "corba_iiop_requests"
curl -fsS --noproxy '*' http://127.0.0.1:19092/healthz | grep -q '"status":"ok"'
curl -fsS --noproxy '*' http://127.0.0.1:19092/metrics | grep -q "corba_iiop_requests"
echo "PASS: naming-service & event-service omniORB connectivity + OTel verified"

echo "=== 8. Verifying corba-go live GIOP connectivity against C++ omniNames ==="
omniNames -start 12809 -logdir "$TMPDIR" -errlog "$TMPDIR/omninames.log" &
PIDS+=($!)
for _ in $(seq 1 50); do
  if grep -q "IOR:" "$TMPDIR/omninames.log" 2>/dev/null; then
    break
  fi
  sleep 0.1
done
OMNINAMES_IOR="$(grep -o 'IOR:[0-9a-fA-F]\+' "$TMPDIR/omninames.log" | head -n 1)"
if [[ -z "$OMNINAMES_IOR" ]]; then
  echo "ERROR: failed to obtain omniNames IOR" >&2
  cat "$TMPDIR/omninames.log" >&2 || true
  exit 1
fi
/app/bin/go_client -check-non-existent -ior "$OMNINAMES_IOR"

echo "=== ALL OMNIORB INTEROP E2E CHECKS PASSED ==="
