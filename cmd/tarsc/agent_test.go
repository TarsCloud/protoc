package main

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// The retired Android SDK isn't bundled. Compile against its public TUP
// signatures and exercise both callbacks and synchronous out parameters.
func TestLegacyAgentCalls(t *testing.T) {
	root := t.TempDir()
	src := projectFile(t, root, "Agent.tars", `module Demo { interface Test {
        void ping();
        string ask(int id, out long value);
    }; };`)
	legacyRun(t, "tars2android", "--agent", "--dir="+root, src)
	projectRun(t, "agent", "--android_out=agent,client:"+root, src)
	javac, err := exec.LookPath("javac")
	if err != nil {
		t.Skip("JDK unavailable")
	}
	java, err := exec.LookPath("java")
	if err != nil {
		t.Skip("JRE unavailable")
	}
	for name, body := range map[string]string{
		"WupAgent": `public class WupAgent {
            protected WupOption wupOption = new WupOption(null);
            public WupAgent(String s) {}
            public String getServantName(){return "Test";}
        }`,
		"WupConstants":  `public class WupConstants {public static class WUP_ERROR_CODE {public static final int WUP_INNER_ERROR=1;} }`,
		"WupException":  `public class WupException extends Exception {public WupException(int code,String msg){super(msg);} }`,
		"WupOption":     `public class WupOption {public WupOption(WupOption opt){} }`,
		"WupHandle":     `public class WupHandle {public WupHandle(AsyncWupMethod m){} }`,
		"WupOutWrapper": `public class WupOutWrapper<T> {public T value; public void setOut(T v){value=v;} }`,
		"WupBaseResult": `public class WupBaseResult {
            public int code;
            public WupBaseResult(){}
            public WupBaseResult(int code,String msg){this.code=code;}
            public void setRequestId(int id){}
        }`,
		"AsyncWupMethod": `import com.tars.wup.UniPacket;
        public abstract class AsyncWupMethod {
            protected AsyncWupMethod(String s,String name,WupOption opt){}
            protected abstract void fillReqUniPacket(UniPacket req);
            protected abstract void fillFieldsByUniPacket(UniPacket rsp);
            protected void onFinished(){}
            protected void onError(int code,String msg){}
            protected void handleFinished(){onFinished();}
            protected void handleError(int code,String msg){onError(code,msg);}
            public int getRequestId(){return 42;}
            public void start(){
                UniPacket packet=new UniPacket();
                fillReqUniPacket(packet);
                int id=packet.get("id",0);
                if(id<0){handleError(7,"bad id");return;}
                packet.put("", "ok");
                packet.put("value", (long)id+1);
                fillFieldsByUniPacket(packet);
                handleFinished();
            }
        }`,
	} {
		projectFile(t, root, "com/tars/wupagent/api/"+name+".java", "package com.tars.wupagent.api;\n"+body)
	}
	projectFile(t, root, "com/tars/wup/UniPacket.java", `package com.tars.wup;
        public class UniPacket {
            java.util.Map<String,Object> data=new java.util.HashMap<>();
            public void put(String key,Object value){data.put(key,value);}
            @SuppressWarnings("unchecked") public <T> T get(String k,T v){return (T)data.getOrDefault(k,v);}
        }`)
	projectFile(t, root, "Run.java", `import prx.Demo.TestAgent;
        import com.tars.wupagent.api.*;
        public class Run {
            public static void main(String[] args) throws Exception {
                TestAgent agent=new TestAgent("Example");
                WupOutWrapper<Long> value=new WupOutWrapper<>();
                agent.ping();
                if(!agent.ask(3,value).equals("ok")||value.value!=4)throw new AssertionError();
                try {agent.ask(-1,value);throw new AssertionError();}catch(WupException expected){}
                int[] seen={0};
                agent.async_ask(5,r->{if(r.getId()==5 && r.getValue()==6 && r.getRet().equals("ok"))seen[0]++;});
                agent.async_ask(-1,r->{if(r.code==7)seen[0]++;});
                if(seen[0]!=2)throw new AssertionError();
            }
        }`)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, cmd := range []*exec.Cmd{exec.CommandContext(ctx, javac, "-cp", root, filepath.Join(root, "Run.java")), exec.CommandContext(ctx, java, "-cp", root, "Run")} {
		cmd.Dir = root
		if log, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, log)
		}
	}
}
