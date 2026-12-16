#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
lang="$1"
mode="$2"
dest="$RPC_WORK/$lang"
php="${TARSPHP_BIN:-php}"
python="${TARSPYTHON_BIN:-python3}"
if [[ "$mode" == build ]]; then
    mkdir -p "$dest"
    cd "$here/.."
    case "$lang" in
        python)
            "$python" -c 'from tars.kernel import Application'
            "$TARSC_BIN" --python_out="$dest" common.tars complex.tars
            cp "$here/rpc.py" "$dest/" ;;
        php)
            "$php" -r 'if (PHP_INT_SIZE < 8 || !class_exists("TUPAPI") || !extension_loaded("sockets")) {
                fwrite(STDERR, "64-bit PHP CLI with phptars and sockets required\n"); exit(1);
            }'
            for module in tars-client tars-server; do
                test -d "$TARSPHP_DIR/$module/src" || { echo "Missing $TARSPHP_DIR/$module/src" >&2; exit 1; }
            done
            "$TARSC_BIN" --php_out="$dest" common.tars complex.tars
            cp "$here/rpc.php" "$dest/" ;;
        node|typescript)
            if [[ -n "${NODE_RPC_ROOT:-}" ]]; then
                # Overlay the workspace RPC package without touching npm's installation.
                deps="$NODE_TEST_ROOT/node_modules"
                mkdir -p "$dest/node_modules/@tars/rpc"
                for entry in "$deps"/* "$deps"/@tars/*; do
                    rel="${entry#"$deps"/}"
                    [[ "$rel" == @tars || "$rel" == @tars/rpc ]] && continue
                    ln -s "$entry" "$dest/node_modules/$rel"
                done
                cp -R "$NODE_RPC_ROOT"/{core,package.json,protal.js,tars-rpc.d.ts} "$dest/node_modules/@tars/rpc/"
            else
                ln -s "$NODE_TEST_ROOT/node_modules" "$dest/node_modules"
            fi
            opts=runtime=tars,long_type=string
            "$TARSC_BIN" "--${lang}_out=$dest" "--${lang}_opt=$opts" common.tars
            for role in client server; do
                "$TARSC_BIN" "--${lang}_out=$dest" "--${lang}_opt=$opts,$role=true" complex.tars
            done
            cp "$here/rpc.cjs" "$dest/"
            cd "$dest"
            node -e 'require("@tars/rpc"); require("@tars/stream")'
            if [[ "$lang" == typescript ]]; then
                node node_modules/typescript/bin/tsc --strict --skipLibCheck --target ES2020 \
                    --module commonjs --types node *.ts
            fi ;;
        *) exit 2 ;;
    esac
    exit 0
fi

cd "$dest"
case "$lang" in
    python) exec "$python" "$dest/rpc.py" "$mode" "$3" "$4" ;;
    php) exec "$php" "$dest/rpc.php" "$mode" "$3" "$4" "$TARSPHP_DIR" ;;
    node|typescript) exec node "$dest/rpc.cjs" "$mode" "$3" "$4" "$lang" ;;
    *) exit 2 ;;
esac
