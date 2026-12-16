#!/bin/sh
# Run from the workspace root. Composer is only used for local autoloading.
set -eu
: "$TARSC_EXECUTABLE"
root=$PWD
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
"$TARSC_EXECUTABLE" --compat=tars2php --dir="$work/standalone" \
    protoc/test/compat/p6/Codec.tars protoc/test/compat/p6/Defaults.tars protoc/test/compat/p6/More.tars
php protoc/test/compat/p6/php_codec.php "$work/standalone"
cp -R php/examples/tars-tcp-server "$work/tcp"
cp -R php/examples/tars-http-server "$work/http"
cd "$work"
for example in tcp http; do
    mkdir -p "$example/src/vendor/phptars"
    ln -s "$root/php/tars2php" "$example/src/vendor/phptars/tars2php"
    (cd "$example/scripts" && bash -e tars2php.sh)
done
ln -s "$root/php/tars-client/src" client
ln -s "$root/php/tars-server/src" server
cat >composer.json <<'JSON'
{"autoload":{"psr-4":{"Server\\":"tcp/src","HttpServer\\":"http/src","Tars\\client\\":"client","Tars\\":"server"}}}
JSON
composer dump-autoload --no-plugins --no-scripts
# The original HTTP demo invokes the generator twice. Exercise a single
# multi-input invocation as well, with a space in the destination.
cd http/tars
cat >multi.php <<'PHP'
<?php
$config = require 'tarsclient.proto.php';
$config['tarsFiles'][] = './hello.tars';
$config['dstPath'] = '../two inputs';
return $config;
PHP
if TARSC_EXECUTABLE=/missing/tarsc php ../src/vendor/phptars/tars2php/src/tars2php.php multi.php 2>/dev/null >/dev/null; then
    echo "Invalid compiler accepted" >&2
    exit 1
fi
mkdir -p '../two inputs/PHPTest/PHPServer/obj'
echo keep >'../two inputs/PHPTest/PHPServer/obj/manual.txt'
php ../src/vendor/phptars/tars2php/src/tars2php.php multi.php
grep -qx keep '../two inputs/PHPTest/PHPServer/obj/manual.txt'
test -f '../two inputs/PHPTest/PHPServer/obj/HelloServant.php'
test -f '../two inputs/PHPTest/PHPServer/obj/TestTafServiceServant.php'
cd "$work"
find tcp/src/servant http/src/servant 'http/two inputs' -name '*.php' -exec php -l {} \; > lint.log
if grep -v 'No syntax errors detected' lint.log; then exit 1; fi
php "$root/protoc/test/compat/php_rpc.php"
"$TARSC_EXECUTABLE" --php_out="$work/direct" http/tars/example.tars
php "$root/protoc/test/compat/php_rpc.php" "$work/direct/testtafserviceservant/example.php"
echo "Standalone PHP proxy passed"

if [ "${P7_MIXED:-0}" = 1 ]; then
    # Use the pinned original source even after removal from the working tree.
    if [ -n "${LEGACY_PHP_DIR:-}" ]; then
        old="$LEGACY_PHP_DIR"
    else
        old="$work/original"
        mkdir "$old"
        git -C "$root/php/tars2php" archive 578fdba9578883665a5e15ce6d7a2c18efc3a37d | tar -x -C "$old"
    fi
    test -f "$old/src/tars2php.php"
    grep -q 'class FileConverter' "$old/src/tars2php.php"
    legacy() (
        unset TARSC_EXECUTABLE TARSC_BIN
        vendor="$work/$1/src/vendor/phptars/tars2php"
        unlink "$vendor"
        ln -s "$old" "$vendor"
        trap 'unlink "$vendor"; ln -s "$root/php/tars2php" "$vendor"' EXIT
        cd "$1/scripts"
        bash -e tars2php.sh
    )
    # Discard previous output so a missing legacy file cannot pass unnoticed.
    rm -rf tcp/src/servant
    legacy tcp
    php "$root/protoc/test/compat/php_rpc.php"
    echo "PHP new client -> old contract passed"
    rm -rf tcp/src/servant http/src/servant
    (cd tcp/scripts && bash -e tars2php.sh)
    legacy http
    php "$root/protoc/test/compat/php_rpc.php"
    echo "PHP old client -> new contract passed"
fi

if [ -n "${GO_PEER_DIR:-}" ]; then
    for side in Client Server; do
        servant=false
        if [ "$side" = Server ]; then servant=true; fi
        "$TARSC_EXECUTABLE" --compat=tars2php --composer --appName=StressTest \
            --serverName=EchoTestServer --objName=EchoTestObj --namespacePrefix="$side" \
            --withServant="$servant" --dir="$side" "$root/protoc/test/compat/peers/EchoTest.tars"
    done
    php "$root/protoc/test/compat/peers/echo.php" "$GO_PEER_DIR"
fi

if [ -n "${TARSC_TEST_SDK:-}" ]; then
    cp -R "$root/php/tars2php" "$work/package"
    rm -rf "$work/package/tarsc-sdk"
    cp -R "$TARSC_TEST_SDK" "$work/package/tarsc-sdk"
    for example in tcp http; do
        rm -rf "$example/src/servant"
        unlink "$example/src/vendor/phptars/tars2php"
        ln -s "$work/package" "$example/src/vendor/phptars/tars2php"
        (unset TARSC_EXECUTABLE TARSC_BIN; cd "$example/scripts" && bash -e tars2php.sh)
    done
    php "$root/protoc/test/compat/php_rpc.php"
    echo 'PHP offline SDK passed'
fi
