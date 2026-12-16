package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppleModelsAndCSharp(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join("..", "..", "test", "compat", "p6", "Sample.tars")
	gen := func(args ...string) {
		t.Helper()
		if NewCLI().Run(append(args, src)) != 0 {
			t.Fatalf("generation failed: %q", args)
		}
	}
	read := func(path string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	gen("--swift_out=models_only:"+root, "--objc_out="+root, "--objc_opt=models_only=true", "--csharp_out="+root)
	swift := read("Demo/DemoTypes.swift")
	objc := read("DemoSample.h") + read("DemoSample.m")
	if strings.Contains(swift, "TarsKit") || strings.Contains(swift, "TarsSerializable") || !strings.Contains(swift, "struct Msg: Codable") {
		t.Fatal("Swift model dependency")
	}
	for _, name := range []string{"Demo/DemoClient.swift", "Demo/DemoServer.swift"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatalf("unexpected %s", name)
		}
	}
	if strings.Contains(objc, "TarsObject") || strings.Contains(objc, "EchoProxy") || !strings.Contains(objc, "DemoMsg : NSObject") || !strings.Contains(objc, "DemoStateWarm") {
		t.Fatal("Objective-C model dependency")
	}
	proxy := read("Demo/EchoPrx.cs")
	ret, out := strings.Index(proxy, "var ret = ist.Read("), strings.Index(proxy, "reply = ist.Read(")
	if ret < 0 || out < ret || !strings.Contains(read("Demo/Sample.cs"), "using System.Threading.Tasks;") {
		t.Fatal("C# return must precede out fields")
	}
	full := filepath.Join(root, "full")
	gen("--swift_out="+full, "--objc_out="+full)
	if !strings.Contains(read("full/Demo/DemoClient.swift"), "import TarsKit") || !strings.Contains(read("full/DemoSample.h"), "DemoEchoProxy") {
		t.Fatal("default RPC output missing")
	}
	for _, tc := range []struct{ tool, flag, file, match string }{
		{"tars2cs", "--base-package=Legacy.", "Legacy/Demo/Msg.cs", "Tup.Tars.TarsStruct"},
		{"tars2cs", "--with-servant", "Com/QQ/Demo/Detail.cs", "public int status"},
		{"tars2oc", "--arc", "DemoMsg.h", "TarsObjectV2"},
		{"tars2oc", "--nonamespace", "Msg.h", "JV2_PROP_NM(r,0,id)"},
		{"tars2oc", "--with-namespace=ZZ", "ZZDetail.h", "ZZState"},
	} {
		dir := t.TempDir()
		args, err := compatArgs(tc.tool, []string{tc.flag, "--dir=" + dir, src})
		if err != nil || NewCLI().Run(args) != 0 {
			t.Fatalf("%s %v", tc.tool, err)
		}
		data, err := os.ReadFile(filepath.Join(dir, tc.file))
		if err != nil || !strings.Contains(string(data), tc.match) {
			t.Fatalf("%s: %v %s", tc.file, err, data)
		}
	}
}

func TestCCodecCompatibility(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join("..", "..", "test", "compat", "p6", "Codec.tars")
	args, err := compatArgs("tars2c", []string{"--dir=" + dir, "--header=api", "--check-default=false", src})
	if err != nil || NewCLI().Run(args) != 0 {
		t.Fatalf("tars2c failed with %q: %v", args, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "Codec.c"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`#include "api/Codec.h"`, "TarsInputStream_readVectorChar(is, obj->data, 6, false)", "Codec_Packet_writeTo"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(string(data), "Service") {
		t.Error("C codec unexpectedly contains RPC code")
	}
}

func TestCRejectsRecursiveAllocation(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "Loop.tars")
	if err := os.WriteFile(src, []byte("module Demo { struct Loop { 0 optional Loop next; }; };"), 0600); err != nil {
		t.Fatal(err)
	}
	if NewCLI().Run([]string{"--c_out=" + dir, src}) == 0 {
		t.Fatal("directly recursive allocation should fail")
	}
}

func TestSharedCodecFixtures(t *testing.T) {
	files := filepath.Join("..", "..", "test", "compat", "p6")
	for _, tc := range []struct {
		tool    string
		options []string
		checks  map[string][]string
	}{
		{"tars2cs", nil, map[string][]string{"Com/QQ/Config/Defaults_const.cs": {"enum Mode", "partial class Const"}, "Com/QQ/Config/More_const.cs": {"enum Size", "partial class Const"}}},
		{"tars2oc", nil, map[string][]string{"ConfigExtra.m": {"ConfigMode_Busy", "ConfigSize_Large", "= 42;"}}},
		{"tars2android", nil, map[string][]string{"prx/Config/Opts.java": {"count = 42;", `title = "good";`}}},
		{"tars2node", nil, map[string][]string{"CodecTars.js": {`kind:"UInt8"`, `kind:"UInt16"`, `kind:"UInt32"`}, "DefaultsTars.js": {"()=>42", `()=>"good"`}}},
		{"tars2php", nil, map[string][]string{"Codec/Codec.php": {`extends \TARS_Struct`, `\TARS::UINT8`, `\TARS::UINT16`, `\TARS::UINT32`, "class ServiceProxy implements ServiceServant"}, "Config/Defaults.php": {"$count = 42"}}},
		{"tars2php", []string{"--composer", "--appName=A", "--serverName=B", "--objName=C"}, map[string][]string{"A/B/C/classes/Packet.php": {`\TARS::UINT32`}, "A/B/C/classes/Opts.php": {"$count = 42", "$title = 'good'"}}},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			dir := t.TempDir()
			args := append([]string{"--dir=" + dir}, tc.options...)
			for _, name := range []string{"Codec", "Defaults", "More"} {
				args = append(args, filepath.Join(files, name+".tars"))
			}
			cmd, err := compatArgs(tc.tool, args)
			if err != nil || NewCLI().Run(cmd) != 0 {
				t.Fatalf("%v: %v", args, err)
			}
			for path, wants := range tc.checks {
				data, err := os.ReadFile(filepath.Join(dir, path))
				if err != nil {
					t.Fatal(err)
				}
				for _, want := range wants {
					if !strings.Contains(string(data), want) {
						t.Errorf("%s missing %s", path, want)
					}
				}
			}
		})
	}
}
