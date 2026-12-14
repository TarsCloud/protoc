#!/usr/bin/env bash
# 4x4 Cross-Language Tars RPC Interoperability Test Runner
# Orchestrates C++ (:19101), Go (:19102), Rust (:19103), and Java (:19104)
# servers & clients built strictly from tarsc-generated code, executing all
# 16 client -> server combinations and reporting a 4x4 PASS/FAIL matrix.
#
# Compatible with macOS Bash 3.2+ and Linux Bash 4+.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
LOG_DIR="${SCRIPT_DIR}/.logs"

HOST="${INTEROP_HOST:-127.0.0.1}"
READY_TIMEOUT="${INTEROP_READY_TIMEOUT:-30}"

LANGS=(cpp go rust java)
PORTS=(
  "${INTEROP_CPP_PORT:-19101}"
  "${INTEROP_GO_PORT:-19102}"
  "${INTEROP_RUST_PORT:-19103}"
  "${INTEROP_JAVA_PORT:-19104}"
)

SERVER_PIDS=()
SERVER_LANGS=()
TMP_DIR=""
CLEANED_UP=0

now_ms() {
  if command -v perl >/dev/null 2>&1; then
    perl -MTime::HiRes=time -e 'printf "%d\n", time() * 1000'
  elif command -v python3 >/dev/null 2>&1; then
    python3 -c 'import time; print(int(time.time() * 1000))'
  else
    echo "$(( $(date +%s) * 1000 ))"
  fi
}

port_open() {
  local host="$1"
  local port="$2"
  if command -v nc >/dev/null 2>&1; then
    nc -z "${host}" "${port}" >/dev/null 2>&1
    return $?
  elif command -v python3 >/dev/null 2>&1; then
    python3 -c "import socket, sys; s = socket.socket(); s.settimeout(0.5); rc = s.connect_ex((sys.argv[1], int(sys.argv[2]))); s.close(); sys.exit(0 if rc == 0 else 1)" "${host}" "${port}"
    return $?
  else
    (exec 3<>"/dev/tcp/${host}/${port}") >/dev/null 2>&1
    return $?
  fi
}

kill_tree() {
  local pid="$1"
  local sig="${2:-TERM}"
  local children=""
  if command -v pgrep >/dev/null 2>&1; then
    children="$(pgrep -P "${pid}" 2>/dev/null || true)"
  fi
  local child
  for child in ${children}; do
    kill_tree "${child}" "${sig}"
  done
  kill "-${sig}" "${pid}" 2>/dev/null || true
}

tree_has_live_pid() {
  local pid="$1"
  if kill -0 "${pid}" 2>/dev/null; then
    return 0
  fi
  if command -v pgrep >/dev/null 2>&1; then
    local children
    children="$(pgrep -P "${pid}" 2>/dev/null || true)"
    if [[ -n "${children}" ]]; then
      return 0
    fi
  fi
  return 1
}

stop_servers() {
  if [[ "${#SERVER_PIDS[@]}" -eq 0 ]]; then
    return
  fi

  local pid
  for pid in "${SERVER_PIDS[@]}"; do
    kill_tree "${pid}" TERM
  done

  # Wait up to 3s for graceful shutdown before escalating to SIGKILL.
  local attempt=0
  while [[ "${attempt}" -lt 30 ]]; do
    local any_alive=0
    for pid in "${SERVER_PIDS[@]}"; do
      if tree_has_live_pid "${pid}"; then
        any_alive=1
        break
      fi
    done
    if [[ "${any_alive}" -eq 0 ]]; then
      break
    fi
    sleep 0.1
    attempt=$((attempt + 1))
  done

  for pid in "${SERVER_PIDS[@]}"; do
    if tree_has_live_pid "${pid}"; then
      kill_tree "${pid}" KILL
    fi
  done

  for pid in "${SERVER_PIDS[@]}"; do
    wait "${pid}" 2>/dev/null || true
  done
  SERVER_PIDS=()
}

cleanup() {
  if [[ "${CLEANED_UP}" -eq 1 ]]; then
    return
  fi
  CLEANED_UP=1
  stop_servers
  if [[ -n "${TMP_DIR}" && -d "${TMP_DIR}" ]]; then
    rm -rf "${TMP_DIR}"
  fi
}

trap 'exit 130' INT
trap 'exit 143' TERM
trap cleanup EXIT

dump_server_log() {
  local lang="$1"
  local log_file="${LOG_DIR}/${lang}-server.log"
  echo "--- ${lang} server log (${log_file}) ---" >&2
  if [[ -f "${log_file}" ]]; then
    tail -n 60 "${log_file}" >&2 || true
  else
    echo "(log file not found)" >&2
  fi
  echo "----------------------------------------" >&2
}

run_script() {
  local script="$1"
  shift
  if [[ -x "${script}" ]]; then
    "${script}" "$@"
  else
    bash "${script}" "$@"
  fi
}

# 1. Verify required language scripts exist.
for lang in "${LANGS[@]}"; do
  for script_name in build.sh run_server.sh run_client.sh; do
    script_path="${SCRIPT_DIR}/${lang}/${script_name}"
    if [[ ! -f "${script_path}" ]]; then
      echo "[ERROR] Missing required interop script: ${script_path}" >&2
      exit 1
    fi
  done
done

mkdir -p "${LOG_DIR}"
RUN_START_MS="$(now_ms)"

# 2. Build fresh tarsc binary into a temp directory and export TARSC_BIN.
TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/tarsc-4x4.XXXXXX")"
TARSC_BIN="${TMP_DIR}/tarsc"
export TARSC_BIN

echo "=== [1/4] Building tarsc compiler ==="
(cd "${REPO_ROOT}" && go build -o "${TARSC_BIN}" ./cmd/tarsc)
echo "Built tarsc -> ${TARSC_BIN}"

# 3. Build all 4 language servers & clients (fail fast on any build error).
echo ""
echo "=== [2/4] Building all 4 interop implementations (cpp, go, rust, java) ==="
for lang in "${LANGS[@]}"; do
  build_log="${LOG_DIR}/${lang}-build.log"
  echo "--- Building ${lang} ---"
  t0="$(now_ms)"
  if ! (cd "${REPO_ROOT}" && run_script "${SCRIPT_DIR}/${lang}/build.sh") 2>&1 | tee "${build_log}"; then
    echo "[ERROR] Build failed for ${lang}. See ${build_log}" >&2
    exit 1
  fi
  t1="$(now_ms)"
  echo "--- Built ${lang} in $((t1 - t0)) ms ---"
done

# 4. Ensure target ports are free before launching servers.
for i in 0 1 2 3; do
  lang="${LANGS[$i]}"
  port="${PORTS[$i]}"
  if port_open "${HOST}" "${port}"; then
    echo "[ERROR] Port ${HOST}:${port} (assigned to ${lang}) is already in use. Stop existing process and retry." >&2
    exit 1
  fi
done

# 5. Launch all 4 standalone servers in background and wait until TCP ports are ready.
echo ""
echo "=== [3/4] Starting all 4 servers ==="
for i in 0 1 2 3; do
  lang="${LANGS[$i]}"
  port="${PORTS[$i]}"
  srv_script="${SCRIPT_DIR}/${lang}/run_server.sh"
  srv_log="${LOG_DIR}/${lang}-server.log"
  : > "${srv_log}"

  if [[ -x "${srv_script}" ]]; then
    (cd "${REPO_ROOT}" && exec "${srv_script}") </dev/null >"${srv_log}" 2>&1 &
  else
    (cd "${REPO_ROOT}" && exec bash "${srv_script}") </dev/null >"${srv_log}" 2>&1 &
  fi
  pid=$!
  SERVER_PIDS+=("${pid}")
  SERVER_LANGS+=("${lang}")
  echo "Started ${lang} server (pid=${pid}, port=${HOST}:${port}, log=${srv_log})"
done

echo "Waiting for TCP readiness on ports ${PORTS[*]} (timeout=${READY_TIMEOUT}s)..."
deadline=$(( $(date +%s) + READY_TIMEOUT ))
for i in 0 1 2 3; do
  lang="${LANGS[$i]}"
  port="${PORTS[$i]}"
  pid="${SERVER_PIDS[$i]}"

  while true; do
    if ! kill -0 "${pid}" 2>/dev/null; then
      echo "[ERROR] ${lang} server (pid=${pid}) exited prematurely before listening on ${HOST}:${port}" >&2
      dump_server_log "${lang}"
      exit 1
    fi
    if port_open "${HOST}" "${port}"; then
      echo "  [READY] ${lang} listening on ${HOST}:${port}"
      break
    fi
    if [[ "$(date +%s)" -ge "${deadline}" ]]; then
      echo "[ERROR] Timed out after ${READY_TIMEOUT}s waiting for ${lang} server on ${HOST}:${port}" >&2
      dump_server_log "${lang}"
      exit 1
    fi
    sleep 0.2
  done
done

# Brief settle pause and liveness check after all ports bind.
sleep 0.2
for i in 0 1 2 3; do
  lang="${LANGS[$i]}"
  pid="${SERVER_PIDS[$i]}"
  if ! kill -0 "${pid}" 2>/dev/null; then
    echo "[ERROR] ${lang} server (pid=${pid}) crashed shortly after startup" >&2
    dump_server_log "${lang}"
    exit 1
  fi
done

# 6. Execute all 16 client -> server combinations.
echo ""
echo "=== [4/4] Running 4x4 (16-pair) cross-language RPC interop matrix ==="
CELL_STATUS=()
CELL_MS=()
PASS_COUNT=0
FAIL_COUNT=0
TOTAL_COUNT=16

for ci in 0 1 2 3; do
  client="${LANGS[$ci]}"
  client_script="${SCRIPT_DIR}/${client}/run_client.sh"
  for si in 0 1 2 3; do
    server="${LANGS[$si]}"
    port="${PORTS[$si]}"
    idx=$((ci * 4 + si))
    client_log="${LOG_DIR}/client-${client}-to-${server}.log"

    t0="$(now_ms)"
    if (cd "${REPO_ROOT}" && run_script "${client_script}" "${HOST}" "${port}") >"${client_log}" 2>&1; then
      t1="$(now_ms)"
      elapsed=$((t1 - t0))
      CELL_STATUS[$idx]="PASS"
      CELL_MS[$idx]="${elapsed}"
      PASS_COUNT=$((PASS_COUNT + 1))
      printf "  [PASS] %-4s -> %-4s (%s:%s) [%dms]\n" "${client}" "${server}" "${HOST}" "${port}" "${elapsed}"
    else
      rc=$?
      t1="$(now_ms)"
      elapsed=$((t1 - t0))
      CELL_STATUS[$idx]="FAIL"
      CELL_MS[$idx]="${elapsed}"
      FAIL_COUNT=$((FAIL_COUNT + 1))
      printf "  [FAIL] %-4s -> %-4s (%s:%s) [%dms] (exit=%d, log=%s)\n" "${client}" "${server}" "${HOST}" "${port}" "${elapsed}" "${rc}" "${client_log}" >&2
      tail -n 25 "${client_log}" >&2 || true
    fi
  done
done

RUN_END_MS="$(now_ms)"
TOTAL_ELAPSED_MS=$((RUN_END_MS - RUN_START_MS))

# 7. Print 4x4 results matrix table.
echo ""
echo "======================================================================================="
echo "4x4 Cross-Language Tars RPC Interop Results Matrix"
echo "======================================================================================="
printf "%-15s | %-16s | %-16s | %-16s | %-16s\n" \
  "Client \\ Server" \
  "cpp (:${PORTS[0]})" \
  "go (:${PORTS[1]})" \
  "rust (:${PORTS[2]})" \
  "java (:${PORTS[3]})"
echo "----------------+------------------+------------------+------------------+-----------------"

for ci in 0 1 2 3; do
  client="${LANGS[$ci]}"
  cells=()
  for si in 0 1 2 3; do
    idx=$((ci * 4 + si))
    cells+=("${CELL_STATUS[$idx]} (${CELL_MS[$idx]}ms)")
  done
  printf "%-15s | %-16s | %-16s | %-16s | %-16s\n" \
    "${client}" "${cells[0]}" "${cells[1]}" "${cells[2]}" "${cells[3]}"
done

echo "======================================================================================="
echo "Summary: ${PASS_COUNT}/${TOTAL_COUNT} PASSED, ${FAIL_COUNT} FAILED (total: ${TOTAL_ELAPSED_MS} ms)"
echo "Logs:    ${LOG_DIR}"
echo "======================================================================================="

if [[ "${PASS_COUNT}" -eq "${TOTAL_COUNT}" && "${FAIL_COUNT}" -eq 0 ]]; then
  exit 0
fi

echo "Server logs available in ${LOG_DIR}/{cpp,go,rust,java}-server.log" >&2
exit 1
