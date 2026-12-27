import {Demo, SharedFunctionInfo} from "./SampleProxy";
import * as S from "@tars/stream";
import {strict as assert} from "assert";

const meta: SharedFunctionInfo<number, {reply: string}> = Demo.EchoProxy.echo;
const msg = new Demo.Msg();
msg.id = 42;
assert.equal(Demo.State._classname, "Demo.State");
const packet = Demo.EchoProxy.echo.tarsEncoder(msg);
assert.equal(new S.TarsInputStream(packet).readStruct(1, true, Demo.Msg).id, 42);
const out = new S.TarsOutputStream();
out.writeInt32(0, 12);
out.writeString(2, "ok");
const data: any = {request:{costtime:4}, response:{sBuffer:out.getBinBuffer()}};
assert.equal(meta.tarsDecoder(data).response.arguments.reply, "ok");
for (const v of [S.Tup.TUP_SIMPLE, S.Tup.TUP_COMPLEX]) {
    const tup = meta.tupEncoder(msg, v);
    assert.equal(tup.readStruct("req", Demo.Msg).id, 42);
    tup.writeInt32("", 12);
    tup.writeString("reply", "ok");
    data.response.tup = tup;
    assert.equal(meta.tupDecoder(data).response.return, 12);
}
assert.throws(() => meta.errorResponser({...data,error:{code:9,message:"failed"}}), /failed/);
