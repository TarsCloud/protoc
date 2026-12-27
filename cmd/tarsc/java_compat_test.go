package main

import (
	"os"
	"strings"
	"testing"
)

func TestJavaCompatibilityOptions(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	projectFile(t, root, "Types.tars", `module Demo {
        enum State { Idle, Busy };
        struct Msg {
            0 require int id;
            1 optional int count = 5;
            2 optional string text = "a";
            3 optional State state = Busy;
            4 optional vector<byte> data;
        };
        interface Echo { int echo(Msg req); };
    };`)
	legacyRun(t, "tars2java", "--dir=base", "Types.tars")
	projectRun(t, "", "--java_out=check-default=true:on", "Types.tars")
	projectRun(t, "", "--java_out=check-default=false:off", "Types.tars")
	read := func(dir string) string { return projectRead(t, dir+"/demo/Msg.java") }
	if read("base") != read("on") {
		t.Fatal("Java default output changed")
	}
	for _, guard := range []string{"this.count != 5", `!this.text.equals("a")`, "this.state !="} {
		if !strings.Contains(read("base"), guard) || strings.Contains(read("off"), guard) {
			t.Errorf("wrong default guard %s", guard)
		}
	}
	for _, part := range []string{"if (null != this.text)", "if (null != this.data)", "_os.write(this.count, 1);", "_os.write(this.state, 3);"} {
		if !strings.Contains(read("off"), part) {
			t.Error(part)
		}
	}
	for _, flag := range []string{"--checkDefault=false", "--check-default=false"} {
		legacyRun(t, "tars2java", flag, "--dir=alias", "Types.tars")
		if read("alias") != read("off") {
			t.Error(flag)
		}
	}
	for _, tc := range []struct{ flag, mode, want, absent string }{
		{"--packagePrefixName=com.example.", "false", "EchoPrx", "EchoServant"},
		{"--package-prefix=com.example", "true", "EchoServant", "EchoPrx"},
	} {
		legacyRun(t, "tars2java", tc.flag, "--servant="+tc.mode, "--dir="+tc.mode, "Types.tars")
		path := tc.mode + "/com/example/demo/"
		projectRead(t, path+tc.want+".java")
		if _, err := os.Stat(path + tc.absent + ".java"); !os.IsNotExist(err) {
			t.Errorf("unexpected %s", tc.absent)
		}
	}
	for _, flag := range []string{"--checkDefault=bad", "--servant=bad", "--package-prefix=x,mode=all"} {
		if _, err := compatArgs("tars2java", []string{flag, "Types.tars"}); err == nil {
			t.Error(flag)
		}
	}
	projectRun(t, "check-default", "--java_out=check-default=bad:bad", "Types.tars")
}
