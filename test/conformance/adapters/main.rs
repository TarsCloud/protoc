mod fields;
mod optional;

use fields::conformance::*;
use optional::conformance::OptionalDefaults;
use tars_core::codec::{Buffer, Reader, TarsStruct};

fn unhex(s: &str) -> Vec<u8> {
    assert_eq!(s.len() % 2, 0);
    (0..s.len())
        .step_by(2)
        .map(|i| u8::from_str_radix(&s[i..i + 2], 16).unwrap())
        .collect()
}

fn text(s: &str) -> String {
    String::from_utf8(unhex(s)).unwrap()
}

fn check<T: TarsStruct + PartialEq + std::fmt::Debug>(want: T, wires: &[String]) {
    // The bare-field API returns a new value on every read.
    let mut decoded = None;
    for wire in wires {
        let bytes = unhex(wire);
        decoded = Some(T::read_from(&mut Reader::new(&bytes)).unwrap());
    }
    let got = decoded.as_ref().unwrap_or(&want);
    assert_eq!(got, &want);
    let mut out = Buffer::new();
    got.write_to(&mut out).unwrap();
    for byte in out.into_bytes() {
        print!("{byte:02x}");
    }
}

fn main() {
    let args: Vec<String> = std::env::args().collect();
    let v = &args[2];
    let wires = &args[3..];
    macro_rules! number {
        ($name:ident) => {
            check(
                $name {
                    data: v.parse().unwrap(),
                },
                wires,
            )
        };
    }
    match args[1].as_str() {
        "I32" => number!(I32),
        "Tag14" => number!(Tag14),
        "Tag15" => number!(Tag15),
        "Tag255" => number!(Tag255),
        "I64" => number!(I64),
        "U8" => number!(U8),
        "U16" => number!(U16),
        "U32" => number!(U32),
        "Boolean" => number!(Boolean),
        "F32" => check(
            F32 {
                data: f32::from_bits(u32::from_str_radix(v, 16).unwrap()),
            },
            wires,
        ),
        "F64" => check(
            F64 {
                data: f64::from_bits(u64::from_str_radix(v, 16).unwrap()),
            },
            wires,
        ),
        "Text" => check(Text { data: text(v) }, wires),
        "Text1" => check(Text1 { data: text(v) }, wires),
        "Binary" => check(Binary { data: unhex(v) }, wires),
        "OptionalDefaults" => {
            let mut x = OptionalDefaults::default();
            if v != "-" {
                x.priority = v.parse().unwrap();
            }
            if wires[0] != "-" {
                x.count = wires[0].parse().unwrap();
            }
            if wires[1] != "-" {
                x.label = text(&wires[1]);
            }
            check(x, &wires[2..]);
        }
        other => panic!("unknown binding {other}"),
    }
}
