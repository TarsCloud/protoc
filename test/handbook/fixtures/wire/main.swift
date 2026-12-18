import Foundation
import TarsKit

for path in CommandLine.arguments.dropFirst() {
    let url = URL(fileURLWithPath: path)
    let data = try Data(contentsOf: url)
    var user = User()
    try user.readFrom(TarsInputStream(data))
    precondition(user.no == Int32(url.deletingPathExtension().lastPathComponent) && user.name == "Tars", path)
    let output = TarsOutputStream()
    try user.writeTo(output)
    precondition(output.data == data, path)
}
print("PASS Swift")
