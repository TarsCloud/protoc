package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWebModels(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"Types.tars": "module Common { struct Child { 0 require int id; }; };",
		"RPC.tars":   "module Service { interface Ping { int ping(); }; };",
		"Models.tars": `#include "Types.tars"
#include "RPC.tars"
module Demo {
 enum State { Ready = 5, Busy };
 const string Title = "hello";
 struct Msg {
 0 require string name = Title;
 1 optional vector<byte> data;
 2 optional map<string, vector<Common::Child> > items;
 3 optional State state;
 4 optional State other = Busy;
 5 optional Common::Child child;
 6 optional bool enabled = true;
 7 optional bool disabled;
 };
 interface Echo { int send(Msg input); };
};`,
	}
	var inputs []string
	for _, name := range []string{"Models.tars", "Types.tars", "RPC.tars"} {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte(files[name]), 0644); err != nil {
			t.Fatal(err)
		}
		inputs = append(inputs, path)
	}
	for _, tc := range []struct {
		name, tool string
		flags      []string
		js         bool
	}{
		{"legacy", "tars2node", []string{"--ts", "--web", "--dir=OUT"}, false},
		{"compat", "tarsc", []string{"--compat=tars2node", "--web", "--ts", "--dir=OUT"}, false},
		{"typescript", "tarsc", []string{"--web", "--ts_out=OUT"}, false},
		{"option", "tarsc", []string{"--ts_out=OUT", "--ts_opt=web=true"}, false},
		{"node", "tarsc", []string{"--node_out=OUT", "--node_opt=web=true,ts=true"}, false},
		{"declarations", "tars2node", []string{"--web", "--dts", "--dir=OUT"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := t.TempDir()
			var flags []string
			for _, flag := range tc.flags {
				flags = append(flags, strings.Replace(flag, "OUT", out, 1))
			}
			args, err := compatArgs(tc.tool, append(flags, inputs...))
			if err != nil || NewCLI().Run(args) != 0 {
				t.Fatalf("%v: %v", args, err)
			}
			entries, err := os.ReadDir(out)
			want := 2
			if tc.js {
				want = 4
			}
			if err != nil || len(entries) != want {
				t.Fatalf("outputs %v: %v", entries, err)
			}
			check := func(file string, parts ...string) {
				t.Helper()
				raw, err := os.ReadFile(filepath.Join(out, file))
				if err != nil {
					t.Fatal(err)
				}
				code := string(raw)
				for _, part := range parts {
					if !strings.Contains(code, part) {
						t.Errorf("%s missing %q\n%s", file, part, code)
					}
				}
				for _, bad := range []string{"@tars/", "Stream.", "Buffer", "_write", "_read", "RPCTars", "Echo", "_classname"} {
					if strings.Contains(code, bad) {
						t.Errorf("%s contains %q", file, bad)
					}
				}
			}
			if tc.js {
				check("ModelsTars.js", "this.data = []", "this.items = new Map()", "toObject()")
				check("ModelsTars.d.ts", "export class Msg", "items: Map<string, Common.Child[]>;")
			} else {
				check("ModelsTars.ts", "export namespace Demo", "export enum State", "export class Msg",
					`export const Title: string = "hello"`, `name: string = "hello"`,
					"data: number[] = []", "items: Map<string, Common.Child[]> = new Map()",
					"state: Demo.State = Demo.State.Ready", "other: Demo.State = Demo.State.Busy",
					"child: Common.Child = new Common.Child()", "enabled: boolean = true", "disabled: boolean = false")
			}
			if tc.name != "compat" && !tc.js {
				return
			}
			if tsc, err := exec.LookPath("tsc"); err == nil {
				file := "ModelsTars.ts"
				if tc.js {
					file = "ModelsTars.d.ts"
				}
				cmd := exec.Command(tsc, "--strict", "--target", "es2018", "--module", "commonjs", file)
				cmd.Dir = out
				if log, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, log)
				}
			} else if !tc.js {
				t.Log("tsc unavailable, skipping runtime check")
				return
			}
			if node, err := exec.LookPath("node"); err == nil {
				cmd := exec.Command(node, "-e", `
const {Demo} = require("./ModelsTars.js");
const a = new Demo.Msg(), b = new Demo.Msg();
a.items.set("x", [a.child]);
a.data.push(1);
a.child.id = 42;
if (b.disabled || !b.enabled || b.items.size || b.data.length || b.child.id || b.state !== 5 || b.other !== 6) throw Error("invalid defaults");
`)
				cmd.Dir = out
				if log, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, log)
				}
			}
		})
	}
}

func TestWebRejectsIncompatibleOutput(t *testing.T) {
	for _, flags := range [][]string{{"--web", "--go_out=" + t.TempDir()}, {"--web", "--ts_out=" + t.TempDir(), "--ts_opt=server"}, {"--node_out=" + t.TempDir(), "--node_opt=web,client"}} {
		if NewCLI().Run(append(flags, "../../hello.tars")) == 0 {
			t.Errorf("accepted %v", flags)
		}
	}
}

func TestWebOptionScope(t *testing.T) {
	const src = "../../test/compat/p6/WebModels.tars"
	for _, tc := range []struct {
		name, tsOpt, nodeOpt     string
		tsFile, tsText, nodeText string
	}{
		{"disabled", "web=false", "web=false", "browser/types.ts", "interface ISettings", "@tars/stream"},
		{"typescript-only", "web=true", "web=false", "WebModelsTars.ts", "export class Settings", "@tars/stream"},
		{"node-only", "web=false", "web=true", "browser/types.ts", "interface ISettings", "this.groups = new Map()"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ts, node := t.TempDir(), t.TempDir()
			args := []string{"--ts_out=" + ts, "--ts_opt=" + tc.tsOpt, "--node_out=" + node, "--node_opt=runtime=tars," + tc.nodeOpt, src}
			if NewCLI().Run(args) != 0 {
				t.Fatal(args)
			}
			for file, want := range map[string]string{
				filepath.Join(ts, tc.tsFile):            tc.tsText,
				filepath.Join(node, "WebModelsTars.js"): tc.nodeText,
			} {
				data, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(string(data), want) {
					t.Errorf("%s missing %q", file, want)
				}
			}
		})
	}
}
