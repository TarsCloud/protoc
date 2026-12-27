<?php
require $argv[1].'/Config/Defaults.php';
require $argv[1].'/Config/More.php';
require $argv[1].'/Codec/Codec.php';
$opts = new Config\Opts();
if ($opts->count !== 42 || $opts->title !== 'good' || $opts->mode !== 1 || (new Config\Extra())->count !== 42) {
    throw new Exception('Invalid PHP defaults');
}
// Do not rely on version strings. Some ARM builds used unsigned plain char.
$negative = -99;
$wire = TUPAPI::putInt32(1, $negative, 1);
if (TUPAPI::getInt32(1, $wire, true, 1) !== -99) {
    throw new Exception('phptars corrupts negative bytes. Upgrade the extension or rebuild with -fsigned-char.');
}
$numbers = new TARS_Vector(TARS::INT32);
$numbers->pushBack(-2);
$numbers->pushBack(3);
$target = new TARS_Vector(TARS::INT32);
$wire = TUPAPI::putVector(1, $numbers, 1);
if (TUPAPI::getVector(1, $target, $wire, true, 1) !== [-2, 3]) {
    throw new Exception('phptars signed vector mismatch');
}
// An empty tag-1 struct has no explicit fields on the wire.
$defaults = TUPAPI::getStruct(1, new Config\Opts(), "\x1a\x0b", true, 1);
if (($defaults['count'] ?? null) !== 42 || ($defaults['title'] ?? null) !== 'good' || ($defaults['mode'] ?? null) !== 1) {
    throw new Exception('Upgrade phptars to preserve defaults of omitted fields');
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
