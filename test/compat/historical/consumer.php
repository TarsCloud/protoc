<?php
namespace Tars\Protocol {
    class TarsStruct { public function __construct() {} }
    class TarsOutputStream {
        public $data = [];
        public function write($value, $tag) { $this->data[$tag] = $value; }
    }
    class TarsInputStream {
        public $data = [];
        public function read($tag, $required, $default) { return $this->data[$tag] ?? $default; }
    }
}
namespace Tars\Client {
    class CommunicatorConfig {
        public $name;
        public function __construct($name) { $this->name = $name; }
    }
}
namespace {
    require __DIR__.'/Demo/Sample.php';
    $m = new Demo\Msg();
    $m->id = 42;
    $out = new Tars\Protocol\TarsOutputStream();
    $m->encode($out);
    $in = new Tars\Protocol\TarsInputStream();
    $in->data = $out->data;
    $copy = new Demo\Msg();
    $copy->decode($in);
    $proxy = new Demo\EchoProxy("Echo");
    $proxy->tarsSetInvoker(function ($name, $args) {
        if ($name !== "echo") throw new Exception("wrong method");
        $args[1] = "ok";
        return $args[0]->id;
    });
    if ($proxy->name !== "Echo" || $proxy->echo($copy, $reply) !== 42 || $reply !== "ok")
        throw new Exception("legacy proxy");
    echo "PHP consumer passed\n";
}
