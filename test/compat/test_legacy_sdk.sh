#!/usr/bin/env bash
# Explicit real SDK tests. No signature stubs or implicit skips.
set -euo pipefail
unset PYTHONOPTIMIZE
here=$(cd "$(dirname "$0")" && pwd)
source "$here/../interop/env.sh"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
resolve_compiler "$tmp/tarsc"
cp "$here/p6/Sample.tars" "$tmp/"
cd "$tmp"
if [[ $# -eq 0 ]]; then set -- python php csharp android; fi
for lang in "$@"; do
    case "$lang" in
    python)
        "$TARSC_BIN" --compat=tars2python --legacy-sdk Sample.tars
        PYTHONPATH="$tmp:${TARS_LEGACY_PYTHON_PATH:?set tup-python directory}" \
            "${TARS_LEGACY_PYTHON_BIN:-python2.7}" -B - <<'PY'
from com.qq.Demo.Sample import Msg
for n, wire in [(42, '002a'), (-99, '009d'), (-300, '01fed4'), (-65537, '02fffeffff')]:
    msg = Msg()
    msg.id, msg.text = n, 'hello'
    data = msg.toBuffer()
    assert data.encode('hex') == wire + '160568656c6c6f', repr(data)
    decoded = Msg()
    decoded.fromBuffer(data)
    assert (decoded.id, decoded.text) == (n, 'hello'), decoded
PY
        ;;
    php)
        "$TARSC_BIN" --compat=tars2php --legacy-sdk Sample.tars
        "${TARS_LEGACY_PHP_BIN:-php7.4}" -d "include_path=.:${TARS_LEGACY_PHP_PATH:?set tup-php directory}" <<'PHP'
<?php
require 'Sample_wup.php';
foreach ([42=>'002a', -99=>'009d', -300=>'01fed4', -65537=>'02fffeffff'] as $n=>$wire) {
    $msg = new Msg();
    $msg->id->val = $n;
    $msg->text->val = 'hello';
    $buf = '';
    $msg->write($buf, 0);
    if (bin2hex($buf) !== '0a'.$wire.'160568656c6c6f0b') throw new Exception(bin2hex($buf));
    $decoded = new Msg();
    $decoded->read($buf, 0);
    if ($decoded->id->val !== $n || $decoded->text->val !== 'hello') throw new Exception("decode $n");
}
PHP
        ;;
    csharp)
        "$TARSC_BIN" --compat=tars2cs --legacy-sdk --dir=cs Sample.tars
        (
            cd cs
            if [[ -n ${WUP_SDK_DLL:-} ]]; then
                cp "$WUP_SDK_DLL" Wup.dll
                ref='<ItemGroup><Reference Include="Wup"><HintPath>Wup.dll</HintPath></Reference></ItemGroup>'
            else
                echo "Testing Wup namespace alias with real Tup.Tars sources"
                cp "${TARS_TUP_DIR:-$WORKSPACE/tup}/tup-csharp"/{tars,util}/*.cs .
                echo 'global using Wup = Tup;' >Alias.cs
                ref=''
            fi
            cat >Caller.csproj <<XML
<Project Sdk="Microsoft.NET.Sdk">
  <PropertyGroup><OutputType>Exe</OutputType><TargetFramework>net8.0</TargetFramework></PropertyGroup>
  $ref
</Project>
XML
            cat >Caller.cs <<'CS'
var msg = new Demo.Msg { id = -300, text = "你好" };
var output = new Wup.Tars.TarsOutputStream();
msg.WriteTo(output);
var data = output.toByteArray();
if (System.Convert.ToHexString(data) != "01FED41606E4BDA0E5A5BD") throw new System.Exception("wire");
var decoded = new Demo.Msg();
decoded.ReadFrom(new Wup.Tars.TarsInputStream(data));
if (decoded.id != msg.id || decoded.text != msg.text) throw new System.Exception("round trip");
CS
            dotnet run --project Caller.csproj
        )
        ;;
    android)
        cp "$here/historical/"{Keyed.tars,Caller.java} .
        "$TARSC_BIN" --compat=tars2android --legacy-sdk Sample.tars Keyed.tars
        cat >AgentCaller.java <<'JAVA'
import com.tars.wupagent.api.*;
import prx.Demo.*;
class AgentCaller {
    int request(Msg msg, WupOutWrapper<String> reply) throws WupException {
        return new EchoAgent("Demo.EchoObj").echo(msg, reply);
    }
}
JAVA
        javac -proc:none -cp "${ANDROID_AGENT_CP:?set Agent SDK classpath}" AgentCaller.java Caller.java prx/Demo/*.java
        java -cp ".:$ANDROID_AGENT_CP" Caller
        ;;
    *) echo "Unknown SDK $lang" >&2; exit 2 ;;
    esac
    echo "$lang legacy SDK passed"
done
