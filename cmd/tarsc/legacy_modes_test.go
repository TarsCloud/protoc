package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func legacyRun(t *testing.T, tool string, args ...string) {
	t.Helper()
	flags, err := compatArgs(tool, args)
	if err != nil {
		t.Fatal(err)
	}
	projectRun(t, "", flags...)
}

func TestStrictBuiltinOptions(t *testing.T) {
	src := projectFile(t, t.TempDir(), "Foo.tars", "module Foo { struct Msg { 0 require long id; }; };")
	for _, lang := range []string{"c", "cpp", "csharp", "go", "node", "typescript", "python", "objc", "java", "php", "swift", "rust", "android", "kotlin"} {
		out := t.TempDir()
		projectRun(t, "typo", "--"+lang+"_out="+out, "--"+lang+"_opt=typo=true", src)
		if entries, _ := os.ReadDir(out); len(entries) != 0 {
			t.Fatalf("partial output %v", entries)
		}
	}
	projectRun(t, "requires a matching output", "--go_out="+t.TempDir(), "--ts_opt=web", src)
	projectRun(t, "Empty option name", "--go_out="+t.TempDir(), "--go_opt==broken", src)
	for _, opt := range []string{"long-type=bigint", "runtime=tars,long_type=bad", "web=maybe", "long_type=bigint", "web=true,string-binary-encoding=true"} {
		projectRun(t, "option", "--ts_out="+t.TempDir(), "--ts_opt="+opt, src)
	}
}

func TestLegacyLayouts(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	projectFile(t, root, "Types.tars", "module Lib { enum Kind { One = 7, Two }; struct Item { 0 require int id; }; };")
	projectFile(t, root, "Api.tars", "#include \"Types.tars\"\nmodule Demo { struct Msg { 0 optional Lib::Kind kind; 1 require Lib::Item value; }; interface Echo { int echo(Msg req, out string reply); }; };")
	legacyRun(t, "tars2python", "--dir=py", "--base-package=com.example.", "Types.tars", "Api.tars")
	for _, path := range []string{"com", "com/example", "com/example/Lib", "com/example/Demo"} {
		projectRead(t, filepath.Join("py", path, "__init__.py"))
	}
	if !strings.Contains(projectRead(t, "py/com/example/Demo/Api.py"), "import com.example.Lib.Types") {
		t.Error("missing qualified import")
	}
	projectRun(t, "invalid Python package", "--python_out=py", "--python_opt=base-package=../invalid", "Types.tars")
	legacyRun(t, "tars2cs", "--runtime=wup", "--dir=cs", "Types.tars")
	projectRead(t, "cs/Com/QQ/Lib/Lib_const.cs")
	if !strings.Contains(projectRead(t, "cs/Com/QQ/Lib/Item.cs"), "Wup.Tars.TarsStruct") {
		t.Error("WUP base missing")
	}
	legacyRun(t, "tars2oc", "--header=SDK", "--dir=oc", "Api.tars")
	if !strings.Contains(projectRead(t, "oc/DemoMsg.h"), `#import "SDK/LibItem.h"`) {
		t.Error("missing dependency prefix")
	}
	legacyRun(t, "tars2android", "--agent", "--dir=android", "Api.tars")
	code := projectRead(t, "android/prx/Demo/EchoAgent.java")
	for _, part := range []string{"extends WupAgent", "class EchoResult", "IEchoCallback", "WupHandle async_echo", "WupOutWrapper<String>", `packet.put("req"`, `packet.get("reply"`} {
		if !strings.Contains(code, part) {
			t.Errorf("missing %s", part)
		}
	}
}

func TestLegacyResolutionAndTrace(t *testing.T) {
	root := t.TempDir()
	projectFile(t, root, "Types.tars", "module Lib { struct Local {0 require int id;}; };")
	projectFile(t, root, "other/Types.tars", "module Lib { struct Remote {0 require int id;}; };")
	projectFile(t, root, "Api.tars", "#include \"other/Types.tars\"\nmodule Demo {interface Echo { int echo(Lib::Local req, out string reply); };};")
	projectFile(t, root, "Service.tars", "#include \"missing/Types.tars\"\nmodule Demo {interface Echo {int echo(Lib::Local req);};};")
	legacyRun(t, "tars2node", "--base="+root, "--relative", "--client", "--r", "--dir=js", "Service.tars")
	projectRead(t, filepath.Join(root, "js", "ServiceProxy.js"))
	projectRead(t, filepath.Join(root, "js", "TypesTars.js"))
	t.Chdir(root)
	legacyRun(t, "tars2cpp", "--currentPriority", "--dir=cpp", "Api.tars")
	code := projectRead(t, "cpp/Api.h")
	for _, part := range []string{"TRACE_ANNOTATION_CS", "TRACE_ANNOTATION_CR", "TRACE_ANNOTATION_SR", "TRACE_ANNOTATION_SS", "newSpan()", "_current->setTrace", "_current->isTraced()", "needTraceParam"} {
		if !strings.Contains(code, part) {
			t.Error(part)
		}
	}
	legacyRun(t, "tars2cpp", "--currentPriority", "--without-trace", "--dir=no", "Api.tars")
	if strings.Contains(projectRead(t, "no/Api.h"), "TARS_TRACE(") {
		t.Error("trace not disabled")
	}
}

func TestNodeLongRoundTrip(t *testing.T) {
	root := t.TempDir()
	projectFile(t, root, "Model.tars", `module Probe {
 enum Kind { First = 7, Second };
 struct Data { 0 optional Kind kind; 1 optional Kind explicitKind = Second;
 2 optional long id = 9007199254740993; 3 optional vector<long> seq;
 4 optional map<long,vector<long> > groups; 5 optional string raw; 6 optional bool active; };
 interface Echo {long echo(long id, out long value);};
 };`)
	for _, mode := range []string{"string", "bigint"} {
		out := filepath.Join(root, mode)
		flags := []string{"--base=" + root, "--dir=" + mode, "--long-type=" + mode, "--enum-reverse-mappings", "--string-binary-encoding", "--bool-default=false", "Model.tars"}
		legacyRun(t, "tars2node", flags...)
		code := projectRead(t, filepath.Join(out, "ModelTars.js"))
		if strings.Contains(code, "@tars/rpc") {
			t.Fatal("model needs RPC")
		}
		legacyRun(t, "tars2node", append(flags, "--client", "--ts")...)
		ts := projectRead(t, filepath.Join(out, "ModelProxy.ts"))
		for _, part := range []string{"echo(id: " + mode, "return:" + mode, "value: " + mode, "Stream.List<" + mode + ">", "raw: Buffer"} {
			if !strings.Contains(ts, part) {
				t.Error(part)
			}
		}
		legacyRun(t, "tars2node", "--base="+root, "--long-type="+mode, "--ts", "--web", "--dir="+mode+"/web", "Model.tars")
		if !strings.Contains(projectRead(t, filepath.Join(out, "web/ModelTars.ts")), "groups: Map<"+mode+", "+mode+"[]>") {
			t.Error("web nested long")
		}
		t.Run(mode, func(t *testing.T) {
			stream, err := filepath.Abs("../../../nodejs/stream")
			if _, err2 := os.Stat(filepath.Join(stream, "tars.js")); err != nil || err2 != nil {
				t.Skip("requires sibling TarsStream")
			}
			node, err := exec.LookPath("node")
			if err != nil {
				t.Skip("node unavailable")
			}
			projectFile(t, out, "rpc.js", `exports.error={SUCCESS:0};`)
			local := append(flags, "--stream-path="+filepath.ToSlash(stream), "--rpc-path=./rpc")
			legacyRun(t, "tars2node", local...)
			legacyRun(t, "tars2node", append(local, "--client")...)
			legacyRun(t, "tars2node", append(local, "--server")...)
			cmd := exec.Command(node, "-e", `
const S=require(process.argv[1]), cast=process.argv[2]==="string"?String:BigInt;
const assert=require("assert").strict, {Probe}=require("./ModelTars");
assert.equal(Probe.Kind[7],"First");
const x=Probe.Data.create(new S.TarsInputStream(new S.BinBuffer()));
assert.equal(x.kind,7);assert.equal(x.explicitKind,8);assert.equal(x.active,false);
assert.equal(x.id,cast("9007199254740993"));
assert.equal(new S.TarsInputStream(x.toBinBuffer()).readInt32(0,true,0),7);
const low=cast("-9223372036854775808"), high=cast("9223372036854775807");
x.id=low;x.seq.push(high);x.seq.push(cast(42));x.groups.set(high,x.seq);
x.raw=Buffer.from([0,255,128]);
let y=x;
for(let n=0;n<2;++n){
 y=Probe.Data.create(new S.TarsInputStream(y.toBinBuffer()));
 assert.equal(y.id,low);assert.deepEqual(y.seq.value,[high,cast(42)]);
 assert.deepEqual(y.groups.get(high).value,y.seq.value);assert.deepEqual(y.raw,x.raw);
}
x.id=Number.MAX_SAFE_INTEGER+1;assert.throws(()=>x.toBinBuffer(),RangeError);
const server=new (require("./Model").Probe.EchoImp)();
server.echo=(current,id)=>{assert.equal(id,high);current.sendResponse(low,cast(13));};
const client=new (require("./ModelProxy").Probe.EchoProxy)();
let jsonReply;
server.onDispatch({getRequestVersion:()=>S.Tup.JSON_VERSION,doResponse:b=>{jsonReply=JSON.parse(b.toNodeBuffer().toString());}},
 "echo",new S.BinBuffer(Buffer.from(JSON.stringify({id:String(high)}))));
assert.equal(jsonReply.tars_ret,String(low));assert.equal(jsonReply.value,"13");
async function test(version){
 const tup=version!==1;
 function invoke(name,request){
  let response;
  const current={getRequestVersion:()=>version,doResponse:buf=>{response={sBuffer:buf}}};
  server.onDispatch(current,name,tup?request.encode():request);
  if(tup){
   const data=new S.UniAttribute();data.tupVersion=version;
   data.decode(response.sBuffer);response.tup=data;
  }
  return Promise.resolve({request:{costtime:0},response});
 }
 client._worker={version,tars_invoke:invoke,tup_invoke:invoke};
 const {response}=await client.echo(high);
 assert.equal(response.return,low);assert.equal(response.arguments.value,cast(13));
}
Promise.all([1,S.Tup.TUP_SIMPLE,S.Tup.TUP_COMPLEX].map(test)).catch(e=>{console.error(e);process.exitCode=1;});
`, stream, mode)
			cmd.Dir = out
			if log, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, log)
			}
		})
	}
}
