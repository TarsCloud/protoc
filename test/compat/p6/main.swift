import Foundation

let message = Msg(id: -300, text: "你好")
let data = try JSONEncoder().encode(message)
let copy = try JSONDecoder().decode(Msg.self, from: data)
precondition(copy.id == message.id && copy.text == message.text)
precondition(State.warm.rawValue == 1)
print("Swift Codable passed")
