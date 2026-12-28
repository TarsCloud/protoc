#!/usr/bin/env bash
# Default: full suite for the original four runtimes. --extended adds
# Python, PHP, Node.js and TypeScript using the same ten methods and ping.
# --kotlin adds a client and server. --android adds only an ART client.
# --push runs a generated PushNotice probe in every cell plus the Go mixed-traffic suite.
# Compatible with macOS Bash 3.2+ and Linux Bash 4+.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
source "$SCRIPT_DIR/env.sh"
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

source "$SCRIPT_DIR/extended/clients.sh"
ANDROID_REMOTE=""
extended=0
kotlin=0
android=0
android_jvm=0
behavior=0
protocols=0
push=0
for arg in "$@"; do
  case "$arg" in
    --extended) extended=1 ;;
    --kotlin) kotlin=1 ;;
    --android) android=1 ;;
    --android-jvm) android_jvm=1 ;;
    --behavior) behavior=1 ;;
    --protocols) protocols=1; extended=1 ;;
    --push) push=1 ;;
    *) echo "Usage: $0 [--extended] [--kotlin] [--android | --android-jvm] [--behavior] [--push] [--protocols]" >&2; exit 2 ;;
  esac
done
export RPC_PUSH="$push"
if (( extended )); then
  LANGS+=(python php node typescript)
  PORTS+=("${INTEROP_PYTHON_PORT:-19105}" "${INTEROP_PHP_PORT:-19106}"
          "${INTEROP_NODE_PORT:-19107}" "${INTEROP_TYPESCRIPT_PORT:-19108}")
  NODE_TEST_ROOT="$(cd "${NODE_TEST_ROOT:-$REPO_ROOT}" && pwd)"
  TARSPHP_DIR="$(cd "${TARSPHP_DIR:-$WORKSPACE/php}" && pwd)"
  if (( push || protocols )); then
    NODE_RPC_ROOT="${NODE_RPC_ROOT:-$WORKSPACE/nodejs/rpc}"
    export NODE_RPC_ROOT
  fi
  export NODE_TEST_ROOT TARSPHP_DIR
fi
if (( kotlin )); then
  LANGS+=(kotlin)
  PORTS+=("${INTEROP_KOTLIN_PORT:-19109}")
fi
N=${#LANGS[@]}
CLIENTS=("${LANGS[@]}")
if (( android && android_jvm )); then
  echo "Choose --android or --android-jvm" >&2
  exit 2
fi
if (( android )); then CLIENTS+=(android); fi
if (( android_jvm )); then CLIENTS+=(android_jvm); fi
M=${#CLIENTS[@]}
MATRIX="${M}x${N}"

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
  if [[ -n "$ANDROID_REMOTE" ]]; then
    adb -s "$TARS_ANDROID_SERIAL" shell rm -f "$ANDROID_REMOTE" || true
  fi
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
for lang in "${LANGS[@]:0:4}"; do
  for script_name in build.sh run_server.sh run_client.sh; do
    script_path="${SCRIPT_DIR}/${lang}/${script_name}"
    if [[ ! -f "${script_path}" ]]; then
      echo "[ERROR] Missing required interop script: ${script_path}" >&2
      exit 1
    fi
  done
done

mkdir -p "${LOG_DIR}"
if (( N > 4 )); then
  printf 'client\tserver\tresult\tms\tprofile\n' > "$LOG_DIR/matrix.tsv"
else
  printf 'client\tserver\tresult\tms\n' > "$LOG_DIR/matrix.tsv"
fi
: > "$LOG_DIR/compiler.log"
RUN_START_MS="$(now_ms)"

# Resolve before changing directory so a caller can pass a relative executable.
TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/tarsc-rpc.XXXXXX")"
export RPC_WORK="$TMP_DIR"
echo "=== [1/4] Checking compiler and runtimes ==="
resolve_compiler "$TMP_DIR/tarsc"
resolve_cpp
resolve_java
for tool in go cargo "${CXX:-c++}" "$JAVA_BIN" "$JAVAC_BIN" python3; do
  command -v "$tool" >/dev/null || { echo "Missing tool: $tool" >&2; exit 1; }
done
for file in go/go.mod rust/tars-rpc/Cargo.toml; do
  [[ -f "$WORKSPACE/$file" ]] || { echo "Missing runtime: $WORKSPACE/$file" >&2; exit 1; }
done
{
  echo "Host: $(uname -sm)"
  echo "Compiler: $TARSC_BIN"
  "$TARSC_BIN" --version
  python3 -c 'import hashlib,sys; print("SHA256:",hashlib.sha256(open(sys.argv[1],"rb").read()).hexdigest())' "$TARSC_BIN"
  echo "C++: $TARS_LIBDIR"
  echo "Java: $TARSJAVA_CP"
} | tee "$LOG_DIR/compiler.log"

# 3. Build native language servers & clients (fail fast on any build error).
echo ""
echo "=== [2/4] Building ${LANGS[*]} ==="
for lang in "${LANGS[@]:0:4}"; do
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

for ((i=4; i<N; i++)); do
  lang="${LANGS[$i]}"
  if [[ "$lang" == kotlin ]]; then
    echo "--- Building Kotlin client and server (see $LOG_DIR/kotlin-build.log) ---"
    build_kotlin > "$LOG_DIR/kotlin-build.log" 2>&1
  else
    bash "$SCRIPT_DIR/extended/run.sh" "$lang" build 2>&1 | tee "$LOG_DIR/$lang-build.log"
  fi
done
if (( android || android_jvm )); then
  build_android_client > "$LOG_DIR/android-build.log" 2>&1
fi

if (( behavior || push )); then
  (
    cd "$SCRIPT_DIR/go"
    GOWORK=off go test -c -o "$RPC_WORK/behavior.test" ./behavior
  ) > "$LOG_DIR/behavior-build.log" 2>&1
fi

# 4. Ensure target ports are free before launching servers.
for ((i=0; i<N; i++)); do
  lang="${LANGS[$i]}"
  port="${PORTS[$i]}"
  for ((j=0; j<i; j++)); do
    if [[ "$port" == "${PORTS[$j]}" ]]; then
      echo "[ERROR] ${LANGS[$j]} and $lang share port $port" >&2
      exit 1
    fi
  done
  if port_open "${HOST}" "${port}"; then
    echo "[ERROR] Port ${HOST}:${port} (assigned to ${lang}) is already in use. Stop existing process and retry." >&2
    exit 1
  fi
done

# 5. Launch standalone servers in background and wait until TCP ports are ready.
echo ""
echo "=== [3/4] Starting $N servers ==="
for ((i=0; i<N; i++)); do
  lang="${LANGS[$i]}"
  port="${PORTS[$i]}"
  srv_script="${SCRIPT_DIR}/${lang}/run_server.sh"
  srv_log="${LOG_DIR}/${lang}-server.log"
  : > "${srv_log}"

  if [[ "$lang" == kotlin ]]; then
    "$JAVA_BIN" -cp "$RPC_WORK/kotlin/classes:$TARSJAVA_CP" KotlinServerKt "$HOST" "$port" </dev/null >"$srv_log" 2>&1 &
  elif (( i >= 4 )); then
    bash "$SCRIPT_DIR/extended/run.sh" "$lang" server "$HOST" "$port" </dev/null >"$srv_log" 2>&1 &
  elif [[ -x "${srv_script}" ]]; then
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
for ((i=0; i<N; i++)); do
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
for ((i=0; i<N; i++)); do
  lang="${LANGS[$i]}"
  pid="${SERVER_PIDS[$i]}"
  if ! kill -0 "${pid}" 2>/dev/null; then
    echo "[ERROR] ${lang} server (pid=${pid}) crashed shortly after startup" >&2
    dump_server_log "${lang}"
    exit 1
  fi
done

# 6. Execute all client -> server combinations.
echo ""
echo "=== [4/4] Running $MATRIX cross-language RPC interop matrix ==="
CELL_STATUS=()
CELL_MS=()
PASS_COUNT=0
FAIL_COUNT=0
TOTAL_COUNT=$((M*N))

if (( push )); then printf 'client\tserver\tresult\n' > "$LOG_DIR/push.tsv"; fi
for ((ci=0; ci<M; ci++)); do
  client="${CLIENTS[$ci]}"
  target_host="$HOST"
  if [[ "$client" == android ]]; then target_host=10.0.2.2; fi
  client_script="${SCRIPT_DIR}/${client}/run_client.sh"
  for ((si=0; si<N; si++)); do
    server="${LANGS[$si]}"
    port="${PORTS[$si]}"
    idx=$((ci * N + si))
    client_log="${LOG_DIR}/client-${client}-to-${server}.log"

    t0="$(now_ms)"
    if (
      cd "$REPO_ROOT" || exit 1
      if [[ "$client" == kotlin ]]; then
        "$JAVA_BIN" -cp "$RPC_WORK/kotlin/classes:$TARSJAVA_CP" KotlinClientKt "$HOST" "$port"
      elif [[ "$client" == android_jvm ]]; then
        "$JAVA_BIN" -cp "$ANDROID_JVM_CP" AndroidClient "$HOST" "$port"
      elif [[ "$client" == android ]]; then
        [[ "$port" =~ ^[0-9]{1,5}$ ]] || exit 2
        adb -s "$TARS_ANDROID_SERIAL" shell RPC_PUSH="$push" CLASSPATH="$ANDROID_REMOTE" app_process / AndroidClient "$target_host" "$port"
      elif (( ci >= 4 )); then
        bash "$SCRIPT_DIR/extended/run.sh" "$client" client "$HOST" "$port"
      else
        run_script "$client_script" "$HOST" "$port"
      fi
    ) >"${client_log}" 2>&1 &&
        grep -Fxq "$(echo "${client%_jvm}" | tr '[:lower:]' '[:upper:]')_CLIENT_OK ${target_host}:${port}" "$client_log" &&
        { (( ! push )) || grep -Fxq RPC_PUSH_OK "$client_log"; }; then
      t1="$(now_ms)"
      elapsed=$((t1 - t0))
      CELL_STATUS[$idx]="PASS"
      CELL_MS[$idx]="${elapsed}"
      PASS_COUNT=$((PASS_COUNT + 1))
      printf "  [PASS] %-4s -> %-4s (%s:%s) [%dms]\n" "${client}" "${server}" "${target_host}" "${port}" "${elapsed}"
    else
      rc=$?
      t1="$(now_ms)"
      elapsed=$((t1 - t0))
      CELL_STATUS[$idx]="FAIL"
      CELL_MS[$idx]="${elapsed}"
      FAIL_COUNT=$((FAIL_COUNT + 1))
      printf "  [FAIL] %-4s -> %-4s (%s:%s) [%dms] (exit=%d, log=%s)\n" "${client}" "${server}" "${target_host}" "${port}" "${elapsed}" "${rc}" "${client_log}" >&2
      tail -n 25 "${client_log}" >&2 || true
    fi
    if (( push )); then
      printf '%s\t%s\t%s\n' "$client" "$server" "${CELL_STATUS[$idx]}" >> "$LOG_DIR/push.tsv"
    fi
    row=("$client" "$server" "${CELL_STATUS[$idx]}" "$elapsed")
    if (( N > 4 )); then row+=(full); fi
    (IFS=$'\t'; echo "${row[*]}") >> "$LOG_DIR/matrix.tsv"
  done
done

if (( protocols )); then
  if [[ -n ${TARS_LEGACY_PYTHON_BIN:-} || -n ${TARS_LEGACY_PYTHON_PATH:-} ]]; then
    : "${TARS_LEGACY_PYTHON_BIN:?set Python 2.7 executable}" "${TARS_LEGACY_PYTHON_PATH:?set tup-python directory}"
    "$TARSC_BIN" --compat=tars2python --legacy-sdk --dir="$RPC_WORK/legacy-py" \
      "$SCRIPT_DIR/common.tars" "$SCRIPT_DIR/complex.tars"
  fi
  echo "=== Testing named protocols against $N servers ==="
  for ((i=0; i<N; i++)); do
    lang="${LANGS[$i]}"
    port="${PORTS[$i]}"
    (
      "${TARSPYTHON_BIN:-python3}" "$SCRIPT_DIR/extended/protocols.py" "$lang" "$HOST" "$port" || exit 1
      if [[ -n ${TARS_LEGACY_PYTHON_BIN:-} ]]; then
        (cd "$RPC_WORK" && PYTHONPATH="$RPC_WORK/legacy-py:$TARS_LEGACY_PYTHON_PATH" \
          "$TARS_LEGACY_PYTHON_BIN" -B "$SCRIPT_DIR/extended/legacy_python.py" "$HOST" "$port") || exit 1
      fi
      if [[ "$lang" == php && -n "${TARSPHP_LEGACY_DIR:-}" ]]; then
        RPC_PUSH=0 TARSPHP_DIR="$TARSPHP_LEGACY_DIR" bash "$SCRIPT_DIR/extended/run.sh" php client "$HOST" "$port" || exit 1
      fi
      RPC_PUSH=0 bash "$SCRIPT_DIR/extended/run.sh" node tup "$HOST" "$port"
    ) 2>&1 | tee "$LOG_DIR/protocols-$lang.log"
    grep -Fxq "$lang TUP v2/v3 and JSON v5 passed" "$LOG_DIR/protocols-$lang.log"
    grep -Fxq "NODE_CLIENT_OK $HOST:$port" "$LOG_DIR/protocols-$lang.log"
  done
fi

push_status=0
if (( push )); then
  echo "Push matrix: $PASS_COUNT/$TOTAL_COUNT (Push probe and normal calls)"
  targets=()
  for ((i=0; i<N; i++)); do targets+=("${LANGS[$i]}=${PORTS[$i]}"); done
  if ! (cd "$RPC_WORK" && RPC_HOST="$HOST" RPC_TARGETS="${targets[*]}" \
      ./behavior.test -test.run '^TestPushMixed$' -test.v -test.timeout=2m) > "$LOG_DIR/push.log" 2>&1; then
    push_status=1
    tail -24 "$LOG_DIR/push.log" >&2
  fi
  mixed=$(grep -c -- '--- PASS: TestPushMixed/' "$LOG_DIR/push.log" || true)
  echo "Concurrent Push with Go client: $mixed/$N"
  if [[ "$mixed" -ne "$N" ]]; then push_status=1; fi
fi

behavior_status=0
if (( behavior )); then
  targets=()
  for ((i=0; i<N; i++)); do targets+=("${LANGS[$i]}=${PORTS[$i]}"); done
  : > "$LOG_DIR/behavior.tsv"
  echo "=== Testing RPC behavior with Go proxies against $N servers ==="
  if ! (cd "$RPC_WORK" && RPC_HOST="$HOST" RPC_TARGETS="${targets[*]}" RPC_LOG_DIR="$LOG_DIR" \
      ./behavior.test -test.run '^Test(Behavior|DispatchErrors|Schema|OptionalPresence)$' -test.v -test.timeout=3m) > "$LOG_DIR/behavior.log" 2>&1; then
    behavior_status=1
    grep -E 'FAIL|panic|_test.go:' "$LOG_DIR/behavior.log" | tail -30 >&2 || true
  fi
  passed=$(awk -F '\t' 'NR>1 && $4=="PASS" {n++} END {print n+0}' "$LOG_DIR/behavior.tsv")
  expected=$((6 * N))
  echo "Behavior summary: $passed/$expected PASSED (Go client)"
  grep -E "^--- (PASS|FAIL): Test(Schema|DispatchErrors|OptionalPresence) " "$LOG_DIR/behavior.log" || true
  if [[ "$passed" -ne "$expected" ]]; then behavior_status=1; fi
  echo "Behavior report: $LOG_DIR/behavior.tsv"
fi

RUN_END_MS="$(now_ms)"
TOTAL_ELAPSED_MS=$((RUN_END_MS - RUN_START_MS))

if (( N > 4 )); then
  echo "All $TOTAL_COUNT pairs run tars_ping and all 10 RPC methods."
fi
echo "$MATRIX Cross-Language Tars RPC Interop Results Matrix"
printf "%-16s" "Client / Server"
for ((i=0; i<N; i++)); do printf " | %-16s" "${LANGS[$i]}:${PORTS[$i]}"; done
echo
for ((ci=0; ci<M; ci++)); do
  printf "%-16s" "${CLIENTS[$ci]}"
  for ((si=0; si<N; si++)); do
    idx=$((ci * N + si))
    printf " | %-16s" "${CELL_STATUS[$idx]} (${CELL_MS[$idx]}ms)"
  done
  echo
done

echo "======================================================================================="
echo "Summary: ${PASS_COUNT}/${TOTAL_COUNT} PASSED, ${FAIL_COUNT} FAILED (total: ${TOTAL_ELAPSED_MS} ms)"
echo "Logs:    ${LOG_DIR}"
echo "======================================================================================="

if [[ "${PASS_COUNT}" -eq "${TOTAL_COUNT}" && "${FAIL_COUNT}" -eq 0 && "$behavior_status" -eq 0 && "$push_status" -eq 0 ]]; then
  exit 0
fi

echo "Server logs available in ${LOG_DIR}/*-server.log" >&2
exit 1
