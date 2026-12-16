<?php
require getcwd().'/vendor/autoload.php';
$path = '/StressTest/EchoTestServer/EchoTestObj/EchoTestServant.php';
require 'Server'.$path;
require 'Client'.$path;
use Server\StressTest\EchoTestServer\EchoTestObj\EchoTestServant as Contract;
use Client\StressTest\EchoTestServer\EchoTestObj\EchoTestServant as Client;

class EchoImpl implements Contract {
    public function echo($sIn, &$sOut) {
        $sOut = $sIn;
        return 0;
    }
}

Tars\App::setLogger(new class {
    public function info($line) {}
});
function listenLocal() {
    $socket = stream_socket_server('tcp://127.0.0.1:0');
    return [$socket, (int) explode(':', stream_socket_get_name($socket, false))[1]];
}

[$socket, $port] = listenLocal();
fclose($socket);
$config = file_get_contents($argv[1].'/EchoTestServer.conf');
file_put_contents('peer.conf', str_replace(['12015', '12014', 'logpath=/tmp'],
    [$port, 0, 'logpath=.'], $config));
$server = proc_open([$argv[1].'/echo-server', '-config=peer.conf'], [], $pipes);
try {
    for ($i = 0; $i < 100; $i++) {
        if ($probe = @stream_socket_client("tcp://127.0.0.1:$port")) {
            fclose($probe);
            break;
        }
        usleep(50000);
    }
    if (!$probe) throw new RuntimeException('Go server unavailable');
    $cfg = new Tars\client\CommunicatorConfig();
    $cfg->setSocketMode(1);
    $cfg->setIVersion(1);
    $cfg->setAsyncInvokeTimeout(3000);
    $cfg->setRouteInfo([['sIp'=>'127.0.0.1','iPort'=>$port]]);
    $client = new Client($cfg);
    if ($client->echo('跨语言', $out) !== 0 || $out !== '跨语言') throw new RuntimeException('bad echo');
    echo "PHP -> Go passed\n";
} finally {
    proc_terminate($server);
    proc_close($server);
}

[$socket, $port] = listenLocal();
$protocol = new Tars\protocol\TARSProtocol();
$method = new ReflectionMethod(Contract::class, 'echo');
$info = $protocol->parseAnnotation($method->getDocComment());
$go = proc_open([$argv[1].'/echo-client', (string)$port], [1 => ['pipe', 'w']], $pipes);
$peer = stream_socket_accept($socket, 8);
if (!$peer) throw new RuntimeException('Go client unavailable');
$size = unpack('N', stream_get_contents($peer, 4))[1];
$req = $protocol->unpackReq(pack('N', $size).stream_get_contents($peer, $size - 4));
if ($req['sFuncName'] !== 'echo') throw new RuntimeException('unexpected method '.$req['sFuncName']);
$args = $protocol->convertToArgs($info, $req);
$ret = (new EchoImpl())->echo(...$args);
fwrite($peer, $protocol->packRsp($info, $req, $args, $ret));
fclose($peer);
$result = trim(stream_get_contents($pipes[1]));
fclose($pipes[1]);
if (proc_close($go) !== 0 || $result !== '0 跨语言') throw new RuntimeException($result);
echo "Go -> PHP passed\n";
