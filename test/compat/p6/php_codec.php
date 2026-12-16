<?php
require $argv[1].'/Config/Defaults.php';
require $argv[1].'/Config/More.php';
require $argv[1].'/Codec/Codec.php';
$opts = new Config\Opts();
if ($opts->count !== 42 || $opts->title !== 'good' || $opts->mode !== 1 || (new Config\Extra())->count !== 42) {
    throw new Exception('Invalid PHP defaults');
}
$p = new Codec\Packet();
$p->item->id = 12;
$p->small = 255;
$p->medium = 65535;
$p->large = 4294967295;
$p->stamp = 1234;
$raw = TUPAPI::putStruct(1, $p, 1);
$copy = new Codec\Packet();
$decoded = TUPAPI::getStruct(1, $copy, $raw, true, 1);
if ($decoded['large'] != $p->large || $decoded['medium'] != $p->medium || $decoded['small'] != $p->small) {
    throw new Exception('Unsigned field mismatch');
}
echo "PHP defaults and unsigned codecs passed\n";
