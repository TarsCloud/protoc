# TARS v1 Push Callback

服务端通过客户端已经建立的 TCP 连接主动发送通知。客户端先注册回调，再用业务方法订阅。通知和普通 RPC 响应独立分发。订阅方法、权限、断线后的续传游标和去重策略由应用定义。

## 运行

从 protoc 根目录执行。基础工具链和 Android 模拟器配置见[互通环境](extended/README.md#环境)。

```bash
./build.sh test-interop --push
./build.sh test-interop --extended --kotlin --push
./build.sh test-interop --extended --kotlin --android --push --behavior
```

使用当前工作区的 tarsc 重新生成代理。Java 在 TarsJava 根目录执行 `./gradlew :examples:tars-native-server:installDist :tars-codec:jar :tars-android:jar`。Node.js 与 TypeScript 使用 runtime=tars，测试脚本在临时目录加载相邻的 nodejs/rpc 源码，可指定 NODE_RPC_ROOT。现有 npm 安装只提供依赖。PHP 需要当前 phptars、tars-client 和 tars-server，使用 socket 模式 1。未发布的工作区改动不会自动进入已安装的 SDK。

## 线上约定

| 字段 | 值 |
| --- | --- |
| 帧 | 4 字节网络序总长度，随后为 ResponsePacket |
| iVersion、cPacketType、iMessageType | 1、0、0 |
| iRequestId | 0，普通请求使用正数 |
| iRet | 0 |
| sBuffer | 原始字节，或按 tag 写入的一个 IDL 结构体的字段，外层不添加结构体标记 |
| status["TARS_FUNC"] | 可选，供按方法名分发的旧回调使用。跨语言结构体回调不依赖它 |
| sResultDesc | 普通通知为空。保留值 `_reconnect_` 用于连接控制 |

示例使用 [complex.tars](complex.tars) 中的结构体。

```cpp
struct PushNotice {
    0 require int seq;
    1 require string text;
};
```

当 seq 为 42、text 为 push 时，字段编码为 `00 2a 16 04 70 75 73 68`。同一订阅绑定一种消息类型。多类消息可以在 IDL 中定义带类型字段的统一结构。已有 C++ 方法级回调仍可用，带返回值和 out 参数的旧方法包体需按原有 tag 解码。

## 各语言如何使用

下表中的变量表示已创建的代理、当前请求上下文和生成的 PushNotice。回调可直接处理业务对象，原始字节接口仍可使用。

| 语言 | 客户端 | 服务端 |
| --- | --- | --- |
| C++ | 继承 `ComplexServicePushCallback<PushNotice>`，实现 onPush，通过 `prx->tars_set_push_callback(cb)` 注册 | `notice.writeTo(os)` 后调用 `current->sendPushResponse(0, "onNotice", os)` |
| Go | `client.TarsSetPushCallback(interoptest.NewPushNoticePushCallback(handler))`，handler 接收结构体指针和 error | 保留请求 context，`notice.WriteTo(buf)` 后调用 `push.Send(ctx, buf.ToBytes())` |
| Java | `((ServantProxy) proxy).setPushCallback(PushCallback.typed(PushNotice::new, this::onNotice))` | `PushHelper.pushAsync(PushHelper.currentChannel(), notice.toByteArray())` |
| Kotlin/JVM | `(proxy as ServantProxy).setPushCallback(PushCallback.typed({ PushNotice() }, { onNotice(it) }))` | 与 Java 共用 PushHelper |
| Android | `client.setPushCallback(PushCallback.typed(PushNotice::new, this::onNotice))` | 仅客户端 |
| Rust | `proxy.set_typed_push_callback::<PushNotice, _>(handler)`，handler 接收 Result | 调用 TarsStruct 的 write_to，再调用 `PushServer::send_current(ctx, &buf.into_bytes())` |
| Python | `proxy.tars_set_push_callback(on_notice, PushNotice)`，省略类型时收到 bytes | `current.sendPushResponse(0, "onNotice", notice.toBuffer())` |
| Node.js、TypeScript | `proxy.setTypedPushCallback(api.PushNotice, onNotice)`，原始模式用 setPushCallback | `current.sendPushResponse(notice.toBinBuffer().toNodeBuffer(), "onNotice")` |
| PHP | `$proxy->tarsSetTypedPushCallback(PushNotice::class, $handler)`，原始模式用 tarsSetPushCallback | `$protocol->packPush($notice, 'onNotice')` 返回完整帧，由应用写入订阅者的 TCP 连接 |

实现示例可查看 [C++](cpp/client.cpp)、[Go](go/cmd/client/main.go)、[Rust](rust/src/bin/client.rs)、[Java](java/src/com/qq/tars/interop/complex/ComplexInteropClient.java)、[Kotlin](extended/KotlinClient.kt)、[Android](extended/AndroidClient.java)、[Python](extended/rpc.py)、[JS 与 TS](extended/rpc.cjs) 和 [PHP](extended/rpc.php)。

## 连接与交付

- 注册后先发起一次调用建立连接。普通 RPC、心跳和 Push 共用连接。注册本地回调不会自动向服务端发送业务订阅。重连后应用应重新鉴权并显式订阅。
- PHP 客户端启用回调后使用同步 TCP 长连接。RPC 等待期间自动分发推送，空闲时由应用调用 `$proxy->tarsPollPush(1000)`，单位为毫秒。回调中不要重入同一代理。测试采用 CLI 监听器，未验证 Swoole 事件循环。
- Node.js、TypeScript 对同一连接池共享一个订阅。Android 在独立的有界串行队列执行回调，队列满时丢弃新通知。各语言的回调执行顺序和背压策略有差异。业务需要可靠交付时应自行设计确认与补发。
- 服务端只应保留已经授权的连接，并在断线时清理。不要将不同用户的回调放在同一共享连接上。

## 如何判定通过

`--push` 在正常 RPC 矩阵的每个方向加入通知检查。客户端通过 echoScalars 发送测试专用字符串 interop-push-probe，服务端独立发送通知并返回普通结果。脚本同时要求进程成功、RPC_PUSH_OK 和目标地址的正常成功标记。完整运行有 90 个方向，写入 `test/interop/.logs/push.tsv`。与 matrix.tsv 对应相同进程，不能把两者相加做独立用例计数。

[混合流量测试](go/behavior/push_test.go)另由 Go 客户端对每种服务端执行。在单连接收齐 32 个请求、32 条真实推送和 32 个响应后，转发器交错交付通知和逆序响应，核对全部序号、请求 ID 和业务结果。接着验证 tars_ping、注入重连通知、在新连接显式重发探针及注销。结果见 `test/interop/.logs/push.log`。该检查未覆盖每个客户端的重连和持续高负载。

`--behavior` 另行运行异常、迟到、单向、重复回包和协议演进检查。所有已选测试中任一失败都会使脚本返回非零。
