<?php
// Test the real PHP protocol and example implementation over loopback without Swoole.
require getcwd().'/vendor/autoload.php';

use Server\servant\PHPTest\PHPServer\obj\TestTafServiceServant as Contract;
use HttpServer\servant\PHPTest\PHPServer\obj\TestTafServiceServant as Client;
use HttpServer\servant\PHPTest\PHPServer\obj\classes\SimpleStruct;
use HttpServer\servant\PHPTest\PHPServer\obj\classes\OutStruct;

$standalone = isset($argv[1]);
if ($standalone) require $argv[1];

Tars\App::setLogger(new class {
    public function info($line) {}
});
$impl = new Server\impl\PHPServerServantImpl();
$protocol = new Tars\protocol\TARSProtocol();
$metadata = [];
foreach ((new ReflectionClass(Contract::class))->getMethods() as $method) {
    $metadata[$method->name] = $protocol->parseAnnotation($method->getDocComment());
}
$socket = stream_socket_server('tcp://127.0.0.1:0');
$port = (int) explode(':', stream_socket_get_name($socket, false))[1];
$pid = pcntl_fork();
if ($pid < 0) throw new RuntimeException('fork failed');
if ($pid === 0) {
    for ($i = 0; $i < 4; ++$i) {
        $peer = stream_socket_accept($socket, 8);
        if (!$peer) exit(1);
        $buf = stream_get_contents($peer, 4);
        $size = unpack('N', $buf)[1];
        $req = $protocol->unpackReq($buf.stream_get_contents($peer, $size - 4));
        $name = $req['sFuncName'];
        $info = $metadata[$name];
        $args = $protocol->convertToArgs($info, $req);
        $ret = $impl->$name(...$args);
        fwrite($peer, $protocol->packRsp($info, $req, $args, $ret));
        fclose($peer);
    }
    exit(0);
}
fclose($socket);
pcntl_alarm(20);
foreach ([1, 3] as $version) {
    $cfg = new Tars\client\CommunicatorConfig();
    $cfg->setSocketMode(1);
    $cfg->setIVersion($version);
    $cfg->setAsyncInvokeTimeout(3000);
    $cfg->setRouteInfo([['sIp'=>'127.0.0.1','iPort'=>$port]]);
    if ($standalone) {
        $cfg->setServantName('PHPTest.PHPServer.obj');
        $client = new testtafserviceservant\TestTafServiceProxy($cfg);
    } else {
        $client = new Client($cfg);
    }
    $ret = $client->testBasic(true, 42, '中文', $d, $e, $f);
    if ([$ret, $d, $e, $f] !== [-99, false, 111, 'here i am']) {
        var_dump($version, $ret, $d, $e, $f);
        throw new RuntimeException('bad output parameters');
    }
    $in = $standalone ? new testtafserviceservant\SimpleStruct() : new SimpleStruct();
    $out = $standalone ? new testtafserviceservant\OutStruct() : new OutStruct();
    $ret = $client->testStruct(1, $in, $out);
    if ($ret !== 'hahaha' || $out->id != 10000) throw new RuntimeException('bad struct');
}
pcntl_waitpid($pid, $status);
if ($status !== 0) throw new RuntimeException('server failed');
echo "PHP TARS and TUP RPC passed\n";
