package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMobileCodecOptions(t *testing.T) {
	root := t.TempDir()
	idl := filepath.Join(root, "Sample.tars")
	if err := os.WriteFile(idl, []byte(`module Demo {
        struct Msg {
            0 require unsigned byte id;
            1 optional int count = 5;
            2 optional string text = "a";
            3 optional vector<byte> bytes;
        };
        interface Echo { int echo(Msg req); };
    };`), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(options ...string) bool {
		t.Helper()
		cli := NewCLI()
		var log bytes.Buffer
		cli.SetStdout(&log)
		cli.SetStderr(&log)
		if cli.Run(append(options, idl)) != 0 {
			t.Log(log.String())
			return false
		}
		return true
	}
	if !run("--swift_out=codec_only:"+root, "--android_out=runtime=tarsjava:"+root) {
		t.Fatal("failed to generate mobile codecs")
	}
	check := func(path string, fragments ...string) {
		t.Helper()
		src, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		for _, part := range fragments {
			if !strings.Contains(string(src), part) {
				t.Errorf("%s missing %q", path, part)
			}
		}
	}
	check("Demo/SampleTypes.swift", "id: UInt8", "count != 5", "readOptional(tag: 1) ?? 5", "readOptional(tag: 3)")
	check("prx/Demo/Msg.java", "com.qq.tars.protocol.tars.TarsStructBase", "this.count != 5", `!this.text.equals("a")`, `if (this.text == null) this.text = "a";`)
	if !run("--android_out=check-default=false:" + root) {
		t.Fatal("legacy mode failed")
	}
	check("prx/Demo/Msg.java", "com.tars.tup.tars.TarsStruct", "\n        out.write(this.count, 1);")
	if run("--swift_out=codec_only,models_only:"+root) || run("--android_out=runtime=tarsjava,extends-package=org.sdk:"+root) {
		t.Fatal("incompatible options accepted")
	}
}
