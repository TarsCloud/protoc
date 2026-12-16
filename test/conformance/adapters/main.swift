import Foundation
import TarsKit

let args = CommandLine.arguments
let value = args[2]

func bytes(_ s: String) -> Data {
    precondition(s.count % 2 == 0)
    var result = Data()
    var index = s.startIndex
    while index < s.endIndex {
        let next = s.index(index, offsetBy: 2)
        result.append(UInt8(s[index..<next], radix: 16)!)
        index = next
    }
    return result
}

func text(_ s: String) -> String { String(data: bytes(s), encoding: .utf8)! }

func check<T: TarsSerializable, V: Equatable>(_ want: T, start: Int = 3,
                                              _ fields: (T) -> V) throws {
    var got = args.count == start ? want : T()
    for hex in args.dropFirst(start) {
        try got.readFrom(TarsInputStream(bytes(hex)))
    }
    guard fields(got) == fields(want) else {
        fatalError("expected \(fields(want)), got \(fields(got))")
    }
    let out = TarsOutputStream()
    try got.writeTo(out)
    print(out.data.map { String(format: "%02x", $0) }.joined(), terminator: "")
}

extension OptionalDefaults: Equatable {
    public static func == (a: Self, b: Self) -> Bool {
        a.marker == b.marker && a.priority == b.priority && a.count == b.count &&
        a.label == b.label && a.tail == b.tail
    }
}

switch args[1] {
case "I32": try check(I32(data: Int32(value)!)) { $0.data }
case "Tag14": try check(Tag14(data: Int32(value)!)) { $0.data }
case "Tag15": try check(Tag15(data: Int32(value)!)) { $0.data }
case "Tag255": try check(Tag255(data: Int32(value)!)) { $0.data }
case "U8": try check(U8(data: UInt8(value)!)) { $0.data }
case "U16": try check(U16(data: UInt16(value)!)) { $0.data }
case "U32": try check(U32(data: UInt32(value)!)) { $0.data }
case "I64": try check(I64(data: Int64(value)!)) { $0.data }
case "Boolean": try check(Boolean(data: Bool(value)!)) { $0.data }
case "F32": try check(F32(data: Float(bitPattern: UInt32(value, radix: 16)!))) { $0.data.bitPattern }
case "F64": try check(F64(data: Double(bitPattern: UInt64(value, radix: 16)!))) { $0.data.bitPattern }
case "Text": try check(Text(data: text(value))) { $0.data }
case "Text1": try check(Text1(data: text(value))) { $0.data }
case "Binary": try check(Binary(data: bytes(value))) { $0.data }
case "OptionalDefaults":
    var want = OptionalDefaults()
    if value != "-" { want.priority = Int32(value)! }
    if args[3] != "-" { want.count = Int32(args[3])! }
    if args[4] != "-" { want.label = text(args[4]) }
    try check(want, start: 5) { $0 }
default: fatalError(args[1])
}
