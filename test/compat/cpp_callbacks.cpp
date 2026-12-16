// Compile the same client against both the legacy and unified generators.
#include "ConfigF.h"
#include "StatF.h"
#include <cassert>

using namespace tars;

struct Normal : ConfigPrxCallback {
    int result = 0;
    void callback_loadConfig(Int32 ret, const std::string &config) override {
        assert(config == "value" && getResponseContext().at("key") == "context");
        result = ret;
    }
    void callback_loadConfig_exception(Int32 code) override { result = code; }
};

struct Coro : ConfigCoroPrxCallback {
    bool called = false;
    void callback_loadConfig(Int32 ret, const std::string &config) override {
        called = ret == 7 && config == "value";
    }
};

// Check proxy parameter types without requiring a network connection.
void checkProxy(ConfigProxy &proxy, ConfigPrxCallbackPtr cb, ConfigCoroPrxCallbackPtr coro) {
    Config::async_response_loadConfig(nullptr, 7, "value");
    Config::async_response_push_loadConfig(nullptr, 7, "value");
    proxy.async_loadConfig(cb, "app", "server", "file");
    proxy.coro_loadConfig(coro, "app", "server", "file");
    Future<ConfigPrxCallbackPromise::PromiseloadConfigPtr> f =
        proxy.promise_async_loadConfig("app", "server", "file", {});
}

int main() {
    StatMicMsgHead a, b;
    a.masterName = "a";
    b.masterName = "b";
    assert(a < b && b > a && a <= b && b >= a);

    ReqMessagePtr msg(new ReqMessage);
    msg->request.sFuncName = "loadConfig";
    msg->response = std::make_shared<ResponsePacket>();
    auto &rsp = *msg->response;
    rsp.iRet = TARSSERVERSUCCESS;
    rsp.context["key"] = "context";
    TarsOutputStream<BufferWriterVector> os;
    os.write(Int32(7), 0);
    os.write(std::string("value"), 4);
    os.swap(rsp.sBuffer);

    Normal normal;
    assert(normal.onDispatch(msg) == TARSSERVERSUCCESS && normal.result == 7);
    assert(!CallbackThreadData::getData()->getContextValid());
    Coro coro;
    assert(coro.onDispatch(msg) == TARSSERVERSUCCESS && coro.called);
    assert(coro.getResponseContext().at("key") == "context");

    using Callback = ConfigPrxCallbackPromise;
    Promise<Callback::PromiseloadConfigPtr> ok;
    Callback success(ok);
    assert(success.onDispatch(msg) == TARSSERVERSUCCESS);
    auto value = ok.getFuture().get();
    assert(value->_ret == 7 && value->config == "value");
    assert(value->_mRspContext.at("key") == "context");

    rsp.iRet = TARSSERVERNOFUNCERR;
    assert(normal.onDispatch(msg) == rsp.iRet && normal.result == rsp.iRet);
    rsp.iRet = TARSSERVERSUCCESS;
    rsp.sBuffer.clear();
    Promise<Callback::PromiseloadConfigPtr> bad;
    Callback failure(bad);
    assert(failure.onDispatch(msg) == TARSCLIENTDECODEERR);
    try {
        bad.getFuture().get();
        assert(false);
    } catch (const std::exception &) {}

    msg->request.sFuncName = "unknown";
    assert(normal.onDispatch(msg) == TARSSERVERNOFUNCERR);
    rsp.status["TARS_FUNC"] = "loadConfig";
    rsp.iRet = TARSCLIENTDECODEERR;
    assert(normal.onDispatch(msg) == rsp.iRet && normal.result == rsp.iRet);
}
