<?php
// TUPAPI exposes structures as a tagged value. The matrix exchanges just
// their field bytes. Verify the enclosing tag and preserve every inner byte.
require $argv[1].'/Conformance/fields.php';
require $argv[1].'/Conformance/optional.php';

function valueFor($name, $raw) {
    switch ($name) {
        case 'Boolean': return $raw === 'true';
        case 'Text':
        case 'Text1':
        case 'Binary': return hex2bin($raw);
        case 'F32': return unpack('G', hex2bin($raw))[1];
        case 'F64': return unpack('E', hex2bin($raw))[1];
        default: return (int)$raw;
    }
}

$name = $argv[2];
$class = 'Conformance\\'.$name;
if ($name === 'OptionalDefaults') {
    $values = ['marker'=>0, 'tail'=>0];
    foreach (['priority', 'count', 'label'] as $i => $key) {
        $raw = $argv[$i+3];
        if ($raw !== '-') $values[$key] = valueFor($key === 'label' ? 'Text' : 'I32', $raw);
    }
    $wires = array_slice($argv, 6);
} else {
    $values = ['data'=>valueFor($name, $argv[3])];
    $wires = array_slice($argv, 4);
}

if ($wires) {
    $schema = new $class();
    foreach ($wires as $wire) {
        $decoded = TUPAPI::getStruct(0, $schema, "\x0a".hex2bin($wire)."\x0b", true, 1);
    }
    ksort($decoded);
    ksort($values);
    if ($decoded !== $values) {
        throw new Exception("expected ".var_export($values,true)." got ".var_export($decoded,true));
    }
    $values = $decoded;
}
$record = new $class();
foreach ($values as $key => $value) {
    if ($name === 'Binary') {
        foreach (str_split($value) as $byte) $record->data->pushBack($byte);
    } else {
        $record->$key = $value;
    }
}
$bytes = TUPAPI::putStruct(0, $record, 1);
if (substr($bytes, 0, 1) !== "\x0a" || substr($bytes, -1) !== "\x0b") {
    throw new Exception('Invalid structure envelope');
}
echo bin2hex(substr($bytes, 1, -1));
