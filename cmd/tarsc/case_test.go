package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCaseFormats(t *testing.T) {
	dir := t.TempDir()
	write := func(name, contents string) string {
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
		return file
	}
	write("common.tars", `module Common {
 enum State { Cold, Warm };
 struct Data { 1 require int id; 4 optional string msg = "你好"; 5 optional State state=Warm; };
 interface Other { void ignored(); };
 };`)
	file := write("input.tars", `#include "common.tars"
 module Test { interface Echo {
 void ping();
 int send(Common::Data item, out short reply, vector<int> ids, map<string,bool> flags);
 }; };`)
	out := filepath.Join(dir, "output path")
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	run := func(args ...string) string {
		var buf bytes.Buffer
		if err := generateCases(append([]string{file}, args...), &buf, "en"); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	run("--dir", out)
	if got := read("send.case"); got != "struct<1 require int,4 optional string,int>|vector<int>|map<string,bool>\n#### 隔离符 ####\n<0,key,19>\r\n<0,0>\r\n[key=true,key=true]\n" {
		t.Errorf("%q", got)
	}
	if got := read("ping.case"); got != "\n#### 隔离符 ####\n\n" {
		t.Errorf("%q", got)
	}
	if _, err := os.Stat(filepath.Join(out, "ignored.case")); !os.IsNotExist(err) {
		t.Fatal("generated included interface")
	}
	run("--json", "--dir="+out)
	if got := read("send.desc"); got != `{"1_item_struct":{"1_id_int":"0","4_msg_string":"你好","5_state_int":"0"},"3_ids_vector":{"0_vector_int":"0"},"4_flags_map":{"0_map_string":"","1_map_bool":"false"}}` {
		t.Error(got)
	}
	if got := read("send.case"); got != `{"flags":{"key":true},"ids":[32,32],"item":{"id":32,"msg":"string","state":"int32"}}` {
		t.Error(got)
	}
	stdout := run("--web")
	run("--web", "--json", "--out=custom", "--dir="+out)
	if stdout != read("custom.json")+"\n" {
		t.Fatal("web stdout differs from file")
	}
	var api map[string]map[string]any
	if err := json.Unmarshal([]byte(stdout), &api); err != nil {
		t.Fatal(err)
	}
	if api["ping"]["rettype"] != "void" || api["send"]["funoutpara"] != "short" || api["send"]["funintvals"] != "<0,key,19><br><0,0><br>[key=true,key=true]" {
		t.Error(stdout)
	}
}

func TestCaseErrors(t *testing.T) {
	for _, args := range [][]string{nil, {"--dir"}, {"--out=../escape", "x.tars"}, {"--bad"}, {"missing.tars"}} {
		if err := generateCases(args, &bytes.Buffer{}, "en"); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}
