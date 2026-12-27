<?php
// Use the PHP SDK for routing, argument conversion, packet and response encoding.
// The test listener replaces the Swoole event loop, as in test/compat/php_rpc.php.
[$script, $mode, $host, $port, $root] = $argv;
spl_autoload_register(function ($class) use ($root) {
    foreach (['Tars\\client\\' => 'tars-client', 'Tars\\' => 'tars-server'] as $prefix => $module) {
        if (strpos($class, $prefix) === 0) {
            $path = str_replace('\\', '/', substr($class, strlen($prefix)));
            $file = "$root/$module/src/$path.php";
            if (is_file($file)) require_once $file;
            return;
        }
    }
});
require __DIR__.'/InteropCommon/common.php';
require __DIR__.'/InteropTest/complex.php';
const OBJ = 'InteropTest.ComplexServer.ComplexObj';

function check($actual, $expected) {
    if ($actual !== $expected) {
        throw new RuntimeException(var_export($actual, true).' != '.var_export($expected, true));
    }
}

use InteropTest\LeafDetail;
use InteropTest\MiddleRecord;
use InteropTest\RootEnvelope;
use InteropCommon\CommonMeta;
use InteropCommon\CommonResult;

// phptars returns arrays for decoded containers and expects typed wrappers on write.
function strings($items) {
    $v = new TARS_Vector(TARS::STRING);
    foreach ($items as $s) $v->pushBack($s);
    return $v;
}

function record($type, $values) {
    $obj = new $type();
    $children = [
        'extraLeaves' => LeafDetail::class, 'namedLeaves' => LeafDetail::class,
        'historyRecords' => MiddleRecord::class, 'recordIndex' => MiddleRecord::class,
    ];
    foreach ($values as $name => $value) {
        if (!property_exists($obj, $name) || strncmp($name, '__', 2) === 0) continue;
        // Omitted container fields retain the empty wrapper installed by the constructor.
        if ($value instanceof TARS_Vector || $value instanceof TARS_Map) continue;
        $field = $obj->$name;
        if ($field instanceof TARS_Struct) {
            $obj->$name = record(get_class($field), $value);
        } elseif ($field instanceof TARS_Vector || $field instanceof TARS_Map) {
            if ($name === 'binaryPayload') $value = str_split($value);
            foreach ($value as $key => $item) {
                if (isset($children[$name])) $item = record($children[$name], $item);
                if ($name === 'groupedLabels') $item = strings($item);
                $field->pushBack($field instanceof TARS_Map ? [$key => $item] : $item);
            }
        } else {
            $obj->$name = $value;
        }
    }
    return $obj;
}

function exercise($proxy, $cfg) {
    $ping = new Tars\client\RequestPacket();
    $ping->_iVersion = 1;
    $ping->_servantName = OBJ;
    $ping->_funcName = 'tars_ping';
    (new Tars\client\Communicator($cfg))->invoke($ping, 5000);
    $raw = "\0\x80\xff";
    $leaf = ['flag'=>true, 'bVal'=>"\x07", 'ubVal'=>200, 'sVal'=>-300, 'usVal'=>40000,
             'iVal'=>42, 'uiVal'=>3000000000, 'lVal'=>9000000000999, 'fVal'=>1.25, 'dVal'=>2.5,
             'strVal'=>'中文', 'binaryPayload'=>$raw];
    $echo = new LeafDetail();
    if (getenv('RPC_PUSH') === '1') {
        $pushes = [];
        $proxy->tarsSetTypedPushCallback(InteropTest\PushNotice::class, function ($notice) use (&$pushes) {
            $pushes[] = [$notice->seq, $notice->text];
        });
        $probe = record(LeafDetail::class, $leaf);
        $probe->strVal = 'interop-push-probe';
        $probeReply = new LeafDetail();
        check($proxy->echoScalars($probe, $probeReply), 42);
        if (!$pushes) $proxy->tarsPollPush(3000);
        check($pushes, [[42, 'push']]);
        echo "RPC_PUSH_OK\n";
    }
    check($proxy->echoScalars(record(LeafDetail::class, $leaf), $echo), 42);
    check([$echo->iVal, $echo->uiVal, $echo->lVal, $echo->strVal, $echo->binaryPayload],
          [43, 3000000001, 9000000000999, 'echo:中文', $raw]);
    $code = $proxy->processBinaryAndVectors(str_split($raw), [-2, 3], ['a', '中'],
        [record(LeafDetail::class, $leaf)], $data, $nums, $words, $items);
    check([$code, $data, $nums, $words, $items[0]['strVal']], [8, strrev($raw), [-4, 6], ['v:a','v:中'], '中文']);
    $code = $proxy->transformNestedMaps(['a'=>'b'], [5=>strings(['x','y'])],
        ['k'=>record(LeafDetail::class, $leaf)], $labels, $groups, $named);
    check([$code, $labels['a'], $labels['server_echo'], $groups[5], $named['k']['uiVal']],
          [3, 'b', 'ok', ['x','y'], 3000000000]);
    $meta = ['traceId'=>'T', 'sourceLang'=>'php', 'timestampMs'=>5000000000];
    $mid = ['recordId'=>1234, 'category'=>'c', 'status'=>10, 'commonMeta'=>$meta,
            'primaryLeaf'=>$leaf, 'groupedLabels'=>[5=>['x','y']]];
    $root = ['envelopeId'=>'R', 'schemaVersion'=>3, 'primaryRecord'=>$mid, 'historyRecords'=>[$mid],
             'recordIndex'=>['m'=>$mid], 'envelopeMeta'=>$meta, 'tags'=>['x']];
    $result = $proxy->processDeepStruct(record(RootEnvelope::class, $root), 'tag', $count);
    check([$count, $result->tags, $result->note, $result->primaryRecord->status, $result->recordIndex['m']['status'],
        $result->historyRecords[0]['primaryLeaf']['strVal']], [3, ['x','tag'], 'root-default|tag', 1, 10, '中文']);
    $record = new MiddleRecord();
    $result = new RootEnvelope();
    $text = $proxy->computeWithOutParams(5, 5000000000, 'sum', $sum, $seq, $record, $result);
    check([$text, $sum, $seq, $record->recordId, $result->primaryRecord->groupedLabels[5],
        $result->historyRecords[0]['primaryLeaf']['uiVal']],
        ['sum=5000000005', 5000000005, [5,6,7], 5000000005, ['sum','seq'], 3000000100]);
    $echoed = new MiddleRecord();
    $code = $proxy->routeByKey('key', record(MiddleRecord::class, $mid), $key, $echoed);
    check([$code, $key, $echoed->recordId, $echoed->primaryLeaf->strVal], [237, 'key', 1234, '中文']);
    foreach ([0=>1, 11=>10] as $status => $expected) {
        $other = ['traceId'=>'U', 'sourceLang'=>'php', 'timestampMs'=>99, 'status'=>$status];
        $latest = new CommonMeta();
        $result = $proxy->batchAggregateCommon([record(CommonMeta::class, $meta), record(CommonMeta::class, $other)],
            1, $latest, $overall);
        check([$overall, $result->status, $result->totalScore, $result->traceIds, $result->langCounts,
               $latest->traceId, $result->summary], [$expected, $expected, 1001, ['T','U'], ['php'=>2],
               'T', 'count=2,score=1001,tag=interop-common-v1']);
    }
}

function client($host, $port) {
    $cfg = new Tars\client\CommunicatorConfig();
    $cfg->setServantName(OBJ);
    $cfg->setSocketMode(1);
    $cfg->setIVersion(1);
    $cfg->setAsyncInvokeTimeout(5000);
    $cfg->setRouteInfo([['sIp' => $host, 'iPort' => (int)$port]]);
    $proxy = new InteropTest\ComplexServiceProxy($cfg);
    exercise($proxy, $cfg);
    foreach ([0, 1] as $step) {
        $ret = $proxy->handleEnumAndConst(2, $step, $next, $version, $name);
        check([$ret, $next, $version, $name], [$step ? 10 : 2, 10, 3, 'ComplexInteropService']);
    }
    $proxy->voidWithOutOnly('中文', 3, $text, $bytes);
    check([$text, bin2hex($bytes)], ['中文-中文-中文', '00037f80ff']);
    $p = new InteropTest\LeafDetail();
    $p->flag = false;
    $p->bVal = "\0";
    $p->ubVal = $p->sVal = $p->usVal = $p->uiVal = $p->lVal = 0;
    $p->iVal = 303;
    $p->fVal = $p->dVal = 0.0;
    $p->strVal = '';
    foreach ([[true, -42, 2.5, 'default-leaf', 2], [false, 0, 0.0, '', 0],
              [false, -99, 0.0, '-99', 0], [false, 999, -7.25, 'custom-opt', 11]] as $values) {
        if (!$values[0]) {
            [$p->optBool, $p->optNegInt, $p->optFloat, $p->optStr, $p->optStatus] = $values;
        }
        $ret = $proxy->checkOptionalDefaults($p, $flag, $num, $val, $text, $status);
        check($ret, 303);
        check([$flag, $num, $val, $text, $status], $values);
    }
}

class Service {
    public function echoScalars($req, &$rsp) {
        if ($req->strVal === 'interop-oneway-probe') fwrite(STDERR, "RPC_ONEWAY_EXECUTED\n");
        $code = $req->iVal++;
        $req->uiVal++;
        $req->strVal = 'echo:'.$req->strVal;
        $rsp = record(LeafDetail::class, $req);
        return $code;
    }

    public function processBinaryAndVectors($raw, $nums, $texts, $items, &$data, &$doubled, &$tagged, &$out) {
        foreach (str_split(strrev($raw)) as $b) $data->pushBack($b);
        foreach ($nums as $n) $doubled->pushBack(2 * $n);
        foreach ($texts as $text) $tagged->pushBack('v:'.$text);
        foreach ($items as $leaf) $out->pushBack(record(LeafDetail::class, $leaf));
        return strlen($raw) + count($nums) + count($texts) + count($items);
    }

    public function transformNestedMaps($labels, $groups, $items, &$outLabels, &$outGroups, &$outItems) {
        foreach ($labels as $k => $v) $outLabels->pushBack([$k=>$v]);
        $outLabels->pushBack(['server_echo'=>'ok']);
        foreach ($groups as $k => $v) $outGroups->pushBack([$k=>strings($v)]);
        foreach ($items as $k => $v) $outItems->pushBack([$k=>record(LeafDetail::class, $v)]);
        return count($labels) + count($groups) + count($items);
    }

    public function processDeepStruct($req, $tag, &$total) {
        $total = 0;
        foreach (array_merge([(array)$req->primaryRecord], is_array($req->historyRecords) ? $req->historyRecords : [],
                            is_array($req->recordIndex) ? $req->recordIndex : []) as $m) {
            ++$total;
            foreach (['extraLeaves', 'namedLeaves'] as $field) {
                if (is_array($m[$field] ?? null)) $total += count($m[$field]);
            }
        }
        $req->primaryRecord->status = 1;
        if (!is_array($req->tags)) $req->tags = [];
        $req->tags[] = $tag;
        $req->note .= '|'.$tag;
        return record(RootEnvelope::class, $req);
    }

    public function computeWithOutParams($base, $delta, $label, &$sum, &$seq, &$middle, &$root) {
        $sum = $base + $delta;
        foreach ([$base, $base+1, $base+2] as $n) $seq->pushBack($n);
        $leaf = ['flag'=>true, 'bVal'=>chr(7), 'ubVal'=>200, 'sVal'=>-300, 'usVal'=>40000,
                 'iVal'=>$base, 'uiVal'=>3000000100, 'lVal'=>$sum, 'fVal'=>1.25, 'dVal'=>2.5,
                 'strVal'=>$label, 'binaryPayload'=>"\x01\x02\x7f\x80\xff"];
        $meta = ['traceId'=>'out-'.$label, 'sourceLang'=>'server', 'timestampMs'=>$sum,
                 'status'=>1, 'priority'=>9, 'headers'=>['src'=>'compute']];
        $mid = ['recordId'=>$sum, 'category'=>$label, 'status'=>1, 'commonMeta'=>$meta, 'primaryLeaf'=>$leaf,
                'extraLeaves'=>[$leaf], 'namedLeaves'=>['primary'=>$leaf], 'groupedLabels'=>[$base=>[$label,'seq']]];
        $middle = record(MiddleRecord::class, $mid);
        $root = record(RootEnvelope::class, ['envelopeId'=>'root-'.$label, 'schemaVersion'=>3,
            'primaryRecord'=>$mid, 'historyRecords'=>[$mid], 'recordIndex'=>['main'=>$mid],
            'envelopeMeta'=>$meta, 'tags'=>[$label,'computed'], 'note'=>'computed:'.$label]);
        return "$label=$sum";
    }

    public function routeByKey($key, $mid, &$echoedKey, &$echoed) {
        $echoedKey = $key;
        $echoed = record(MiddleRecord::class, $mid);
        return strlen($key) + $mid->recordId % 1000;
    }

    public function batchAggregateCommon($batch, $target, &$latest, &$overall) {
        $score = 1;
        $counts = $ids = [];
        $overall = $batch ? $target : 11;
        $last = null;
        foreach ($batch as $m) {
            if (!$last || $m['timestampMs'] >= $last['timestampMs']) $last = $m;
            $score += 100 * ($m['priority'] ?? 5);
            $ids[] = $m['traceId'];
            $lang = $m['sourceLang'];
            $counts[$lang] = ($counts[$lang] ?? 0) + 1;
            if (!empty($m['status'])) $overall = 10;
        }
        $latest = record(CommonMeta::class, $last ?? ['traceId'=>'', 'sourceLang'=>'', 'timestampMs'=>0]);
        $n = count($batch);
        return record(CommonResult::class, ['status'=>$overall, 'processedCount'=>$n, 'totalScore'=>$score,
            'summary'=>"count=$n,score=$score,tag=interop-common-v1", 'traceIds'=>$ids, 'langCounts'=>$counts]);
    }

    public function handleEnumAndConst($status, $step, &$next, &$version, &$name) {
        $next = [0 => 1, 1 => 2, 2 => 10, 10 => 11, 11 => 99][$status] ?? 0;
        $version = 3;
        $name = 'ComplexInteropService';
        return $step > 0 ? $next : $status;
    }

    public function voidWithOutOnly($key, $count, &$text, &$bytes) {
        $text = implode('-', array_fill(0, $count, $key));
        foreach ([0, $count & 127, 127, 128, 255] as $b) $bytes->push_back(chr($b));
    }

    public function checkOptionalDefaults($p, &$flag, &$num, &$val, &$text, &$status) {
        [$flag, $num, $val, $text, $status] = [$p->optBool, $p->optNegInt, $p->optFloat, $p->optStr, $p->optStatus];
        return $p->iVal;
    }
}

function server($host, $port) {
    $protocol = new Tars\protocol\TARSProtocol();
    $service = new Service();
    $contract = new ReflectionClass(InteropTest\ComplexServiceServant::class);
    foreach (get_class_methods($service) as $name) {
        $metadata[$name] = $protocol->parseAnnotation($contract->getMethod($name)->getDocComment());
    }
    if (function_exists('pcntl_async_signals')) {
        pcntl_async_signals(true);
        pcntl_signal(SIGTERM, static function () { exit(0); });
    }
    $socket = stream_socket_server("tcp://$host:$port");
    // Java opens multiple persistent connections and distributes requests across them.
    $streams = [(int)$socket => $socket];
    while (true) {
        $ready = $streams;
        $write = $except = null;
        if (@stream_select($ready, $write, $except, null) === false) {
            throw new RuntimeException('Listener stopped');
        }
        foreach ($ready as $peer) {
            if ($peer === $socket) {
                $accepted = stream_socket_accept($socket, 1);
                if (!$accepted) throw new RuntimeException('Accept failed');
                stream_set_timeout($accepted, 5);
                $streams[(int)$accepted] = $accepted;
                continue;
            }
            $header = stream_get_contents($peer, 4);
            if ($header === '' && feof($peer)) {
                unset($streams[(int)$peer]);
                fclose($peer);
                continue;
            }
            check(strlen($header), 4);
            $size = unpack('N', $header)[1];
            if ($size <= 4 || $size > 10485760) throw new RuntimeException('Invalid frame size');
            $body = stream_get_contents($peer, $size - 4);
            if (strlen($body) !== $size - 4) throw new RuntimeException('Truncated frame');
            $req = $protocol->unpackReq($header.$body);
            check($req['sServantName'], OBJ);
            $name = $req['sFuncName'];
            $oneway = ($req['cPacketType'] ?? 0) === 1;
            if ($req['iVersion'] === 2) {
                $request = new \Tars\core\Request();
                $request->reqBuf = $header.$body;
                $request->paramInfos = $metadata;
                $response = new class extends \Tars\core\Response {
                    public function send($data) { $this->rspBuf = $data; }
                };
                check($protocol->route($request, $response), null);
                if (!$oneway) check(fwrite($peer, $response->rspBuf), strlen($response->rspBuf));
                continue;
            }
            if ($name === 'tars_ping') {
                if ($oneway) continue;
                $reply = $protocol->packRsp(['return'=>['type'=>'void'], 'inParams'=>[], 'outParams'=>[]], $req, [], null);
                check(fwrite($peer, $reply), strlen($reply));
                continue;
            }
            if (!isset($metadata[$name])) {
                if (!$oneway) {
                    $reply = $protocol->packErrRsp($req, -3, 'Unknown method');
                    check(fwrite($peer, $reply), strlen($reply));
                }
                continue;
            }
            $info = $metadata[$name];
            $args = $protocol->convertToArgs($info, $req);
            if ($name === 'echoScalars' && $args[0]->strVal === 'interop-push-probe') {
                $notice = record(InteropTest\PushNotice::class, ['seq'=>$args[0]->iVal, 'text'=>'push']);
                $push = $protocol->packPush($notice, 'onNotice');
                check(fwrite($peer, $push), strlen($push));
            }
            $ret = $service->$name(...$args);
            if ($oneway) continue;
            $reply = $protocol->packRsp($info, $req, $args, $ret);
            check(fwrite($peer, $reply), strlen($reply));
        }
    }
}

if ($mode === 'server') server($host, $port);
else {
    client($host, $port);
    echo "PHP_CLIENT_OK $host:$port\n";
}
