#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SERVER_BIN="$SCRIPT_DIR/build/complex_server"

if [[ ! -x "$SERVER_BIN" ]]; then
    echo "error: $SERVER_BIN not found; run $SCRIPT_DIR/build.sh first" >&2
    exit 1
fi

RUNTIME_DIR="$SCRIPT_DIR/build/runtime"
DATA_DIR="$RUNTIME_DIR/data"
LOG_DIR="$RUNTIME_DIR/logs"
CONF_FILE="$RUNTIME_DIR/go_server.conf"

mkdir -p "$DATA_DIR" "$LOG_DIR"

cat > "$CONF_FILE" <<EOF
<tars>
    <application>
        <server>
            app=InteropTest
            server=ComplexServer
            local=tcp -h 127.0.0.1 -p 19202 -t 10000
            basepath=$DATA_DIR
            datapath=$DATA_DIR
            logpath=$LOG_DIR
            <InteropTest.ComplexServer.ComplexObjAdapter>
                allow
                endpoint=tcp -h 127.0.0.1 -p 19102 -t 60000
                handlegroup=InteropTest.ComplexServer.ComplexObjAdapter
                maxconns=1000
                protocol=tars
                queuecap=10000
                queuetimeout=60000
                servant=InteropTest.ComplexServer.ComplexObj
                shmcap=0
                shmkey=0
                threads=4
            </InteropTest.ComplexServer.ComplexObjAdapter>
        </server>
    </application>
</tars>
EOF

exec "$SERVER_BIN" --config="$CONF_FILE"
