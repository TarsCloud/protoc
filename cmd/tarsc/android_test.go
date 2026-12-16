package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAndroidCodecsOnly(t *testing.T) {
	root := t.TempDir()
	idl := filepath.Join(root, "Data.tars")
	if err := os.WriteFile(idl, []byte(`module Demo {
 const int Limit = 5;
 enum State { Cold = 3, Warm };
 struct Msg { 0 require int id; };
 struct Box {
  0 require vector<Msg> items;
  1 optional vector<byte> data;
  2 optional map<string,vector<int>> groups;
  3 optional State state = Warm;
  4 optional bool isValid;
 };
 interface Echo { int echo(Box req, out Msg reply); };
 };`), 0644); err != nil {
		t.Fatal(err)
	}
	run := func(name string, args ...string) {
		t.Helper()
		translated, err := compatArgs(name, append(args, idl))
		if err != nil {
			t.Fatal(err)
		}
		cli := NewCLI()
		var log bytes.Buffer
		cli.SetStdout(&log)
		cli.SetStderr(&log)
		if cli.Run(translated) != 0 {
			t.Fatal(log.String())
		}
	}
	native, alias, custom := filepath.Join(root, "native"), filepath.Join(root, "alias"), filepath.Join(root, "custom")
	run("tarsc", "--android_out="+native)
	run("tars2android", "--dir="+alias)
	run("tarsc", "--compat=tars2android", "--dir="+custom, "--not-force-array", "--base-package=org.demo.", "--extends-package=org.sdk", "--check-default=true")
	read := func(dir, file string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	for _, file := range []string{"Msg", "Box", "State", "cnst/Limit"} {
		path := "prx/Demo/" + file + ".java"
		src := read(native, path)
		if src != read(alias, path) || strings.Contains(src, "Echo") || strings.Contains(src, "Agent") {
			t.Errorf("unexpected output %s", path)
		}
	}
	for _, dir := range []string{native, alias} {
		entries, err := os.ReadDir(filepath.Join(dir, "prx", "Demo"))
		if err != nil || len(entries) != 4 {
			t.Fatalf("unexpected files %v: %v", entries, err)
		}
	}
	for path, parts := range map[string][]string{
		"native/prx/Demo/Box.java":      {"prx.Demo.Msg[] items", "byte[] data", "java.util.Map<String, int[]>", "prx.Demo.State._Warm", "out.write(this.items, 0)", "in.read(cache_groups, 2, false)"},
		"custom/org/demo/Demo/Box.java": {"java.util.ArrayList<org.demo.Demo.Msg> items", "byte[] data", "org.sdk.tup.tars.TarsStruct", "if (this.isValid != false)"},
		"native/prx/Demo/State.java":    {"_Warm = 4"},
	} {
		src := read(root, path)
		for _, part := range parts {
			if !strings.Contains(src, part) {
				t.Errorf("%s missing %q", path, part)
			}
		}
	}
}

func TestAndroidClientOptIn(t *testing.T) {
	root := t.TempDir()
	idl := filepath.Join(root, "Service.tars")
	if err := os.WriteFile(idl, []byte(`module Demo {
        struct Item { 0 require int id; };
        interface Service {
            int echo(Item item, out Item copy);
            vector<int> list();
            void notify(int id);
        };
    };`), 0600); err != nil {
		t.Fatal(err)
	}
	var first []byte
	for _, mode := range []string{"default", "native", "legacy"} {
		dir := filepath.Join(root, mode)
		args := []string{"--android_out=" + dir, idl}
		if mode == "native" {
			args[0] = "--android_out=client:" + dir
		}
		if mode == "legacy" {
			var err error
			args, err = compatArgs("tars2android", []string{"--client", "--dir=" + dir, idl})
			if err != nil {
				t.Fatal(err)
			}
		}
		cli := NewCLI()
		var log bytes.Buffer
		cli.SetStdout(&log)
		cli.SetStderr(&log)
		if cli.Run(args) != 0 {
			t.Fatal(log.String())
		}
		src, err := os.ReadFile(filepath.Join(dir, "prx/Demo/ServicePrx.java"))
		if mode == "default" {
			if !os.IsNotExist(err) {
				t.Fatal("default Android output should contain codecs only")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if first != nil && !bytes.Equal(first, src) {
			t.Fatal("native and legacy client output differs")
		}
		first = src
		for _, part := range []string{"Holder<prx.Demo.Item>", "Future<Integer> async_echo(", "Future<int[]> async_list(", "oneway_notify(", "_tars_os.write(_tars_p1, 1)", "_in.read(new prx.Demo.Item(), 2, true)"} {
			if !bytes.Contains(src, []byte(part)) {
				t.Errorf("missing %q", part)
			}
		}
	}
}
