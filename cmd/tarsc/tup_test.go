package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestTUPHelp(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		var buf bytes.Buffer
		cli := NewCLI()
		cli.SetStdout(&buf)
		cli.SetStderr(&buf)
		if cli.Run([]string{"--lang=" + lang, "--help"}) != 0 ||
			!strings.Contains(buf.String(), "--compat=tars2php --tup") ||
			!strings.Contains(buf.String(), "--compat=tars2cs --runtime=tup") ||
			strings.Contains(strings.ToLower(buf.String()), "wup") {
			t.Fatalf("unexpected %s help: %s", lang, buf.String())
		}
	}
}

func TestTUPCompatibility(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	projectFile(t, root, "Types.tars", "module Demo { enum State { First, Last }; struct Msg { 0 require int id; 1 optional vector<byte> data; }; };")
	legacyRun(t, "tars2php", "--tup", "--dir=php", "Types.tars")
	want := projectRead(t, "php/Types_wup.php")
	if !strings.Contains(want, "class Msg extends c_struct") || !strings.Contains(want, "require_once('tars.php')") {
		t.Fatal("missing tars.php codec")
	}
	for _, flag := range []string{"--tup", "--wup", "--runtime=tup", "--runtime=wup"} {
		t.Run(flag, func(t *testing.T) {
			legacyRun(t, "tars2php", flag, "--dir=alias", "Types.tars")
			if projectRead(t, "alias/Types_wup.php") != want {
				t.Fatal("PHP output differs")
			}
			for _, other := range []string{"--composer", "--runtime=protocol"} {
				if _, err := compatArgs("tars2php", []string{other, flag, "Types.tars"}); err == nil {
					t.Errorf("accepted %s with %s", flag, other)
				}
			}
		})
	}
	for _, profile := range []string{"tup", "wup"} {
		projectRun(t, "", "--php_out=compat="+profile+":native", "Types.tars")
		if projectRead(t, "native/Types_wup.php") != want {
			t.Fatal("native PHP output differs")
		}
		legacyRun(t, "tars2cs", "--runtime="+profile, "--dir="+profile, "Types.tars")
		projectRun(t, "", "--csharp_out=compat=tars2cs,runtime="+profile+":native-"+profile, "Types.tars")
		sdk, stem := "Tup.Tars", "Types"
		if profile == "wup" {
			sdk, stem = "Wup.Tars", "Demo"
		}
		if !strings.Contains(projectRead(t, profile+"/Com/QQ/Demo/Msg.cs"), sdk+".TarsStruct") {
			t.Fatal("wrong SDK", profile)
		}
		for _, file := range []string{"Msg.cs", stem + "_const.cs"} {
			path := "/Com/QQ/Demo/" + file
			if projectRead(t, profile+path) != projectRead(t, "native-"+profile+path) {
				t.Error("C# output differs", profile, file)
			}
		}
	}
	legacyRun(t, "tars2cs", "--dir=default", "Types.tars")
	for _, file := range []string{"Msg.cs", "Types_const.cs"} {
		path := "/Com/QQ/Demo/" + file
		if projectRead(t, "default"+path) != projectRead(t, "tup"+path) {
			t.Error("C# default changed", file)
		}
	}
}
