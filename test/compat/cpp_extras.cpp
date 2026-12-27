#include "Sample.h"
#include <cassert>

struct JsonCall : tars::Current {
    JsonCall() : tars::Current(nullptr) {
        _isTars = true;
        _request.iVersion = tars::JSONVERSION;
        _request.sFuncName = "echo";
        const std::string body = R"({"req":{"id":42,"text":"hello"}})";
        _request.sBuffer.assign(body.begin(), body.end());
    }
};

struct HistoricalService : Demo::Echo {
    void initialize() override {}
    void destroy() override {}
    bool moved = false;
    tars::Int32 echo(const Demo::Msg& msg, std::string& reply, tars::TarsCurrentPtr) override {
        reply = msg.text;
        return msg.id;
    }
    tars::Int32 echo(Demo::Msg&& msg, std::string& reply, tars::TarsCurrentPtr current) override {
        moved = true;
        return echo(msg, reply, current);
    }
};

int main() {
    HistoricalService service;
    std::vector<char> response;
    tars::TarsCurrentPtr call(new JsonCall());
    assert(service.onDispatch(call, response) == tars::TARSSERVERSUCCESS);
    assert(service.moved);
    auto obj = tars::JsonValueObjPtr::dynamicCast(tars::TC_Json::getValue(response));
    tars::Int32 ret = 0;
    std::string reply;
    tars::JsonInput::readJson(ret, obj->value["tars_ret"], true);
    tars::JsonInput::readJson(reply, obj->value["reply"], true);
    assert(ret == 42 && reply == "hello");

    Demo::Msg a, b;
    a.id = 42;
    a.text = "hello";
    a.setXmlFormat(true);
    b.readFromXmlString(a.writeToXmlString());
    assert(b.id == 42 && b.text == a.text);
    a.text.clear();
    assert(a.writeToXml()->value.count("text") == 0);
    b.readFromXml(a.writeToXml());
    assert(b.text.empty());
#ifdef TEST_TARS_SQL
    tars::TC_Mysql::RECORD_DATA cols;
    a.text = " hello ";
    assert(&a.toSql(cols) == &cols);
    assert(cols.at("id").first == tars::TC_Mysql::DB_INT);
    assert(cols.at("id").second == "42");
    assert(cols.at("text").first == tars::TC_Mysql::DB_STR);
    assert(cols.at("text").second == "hello");
#endif
}
