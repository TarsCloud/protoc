package compiler

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TarsCloud/protoc/pkg/ast"
	"github.com/TarsCloud/protoc/pkg/parser"
)

// TestMockPluginSubprocessHelper acts as a real external plugin binary when invoked
// with TARSC_MOCK_PLUGIN set by TestSubprocessMockPluginAndInsertionPoint.
func TestMockPluginSubprocessHelper(t *testing.T) {
	mode := os.Getenv("TARSC_MOCK_PLUGIN")
	if mode == "" {
		return
	}

	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed reading stdin: %v\n", err)
		os.Exit(2)
	}
	var req CodeGeneratorRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		fmt.Fprintf(os.Stderr, "invalid request json: %v\n", err)
		os.Exit(2)
	}

	if mode == "fail_exit" {
		fmt.Fprintln(os.Stderr, "simulated plugin crash")
		os.Exit(3)
	}

	var resp CodeGeneratorResponse
	resp.SupportedFeatures = FeatureInsertionPoints

	switch mode {
	case "fail_response":
		resp.Error = "simulated protocol error: invalid option"
	case "insert":
		resp.File = []*CodeGeneratorResponseFile{
			{
				Name:           "base.txt",
				InsertionPoint: "extra_methods",
				Content:        "// injected by plugin param=" + req.Parameter + "\nfunc Extra() {}\n",
			},
		}
	default:
		var names []string
		for _, f := range req.TarsFile {
			names = append(names, f.Name)
		}
		summary := fmt.Sprintf("files=%s;param=%s;ver=%d.%d.%d\n",
			strings.Join(names, ","),
			req.Parameter,
			req.CompilerVersion.Major,
			req.CompilerVersion.Minor,
			req.CompilerVersion.Patch,
		)
		resp.File = []*CodeGeneratorResponseFile{
			{
				Name:    "plugin_out.txt",
				Content: summary,
			},
		}
	}

	out, err := json.Marshal(&resp)
	if err != nil {
		fmt.Fprintf(os.Stderr, "marshal response: %v\n", err)
		os.Exit(2)
	}
	_, _ = os.Stdout.Write(out)
	os.Exit(0)
}

func makeMockPluginScript(t *testing.T, dir, binName, mode string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	scriptPath := filepath.Join(dir, binName)
	script := fmt.Sprintf("#!/bin/sh\nTARSC_MOCK_PLUGIN=%s exec %q -test.run=^TestMockPluginSubprocessHelper$\n", mode, exe)
	if err := os.WriteFile(scriptPath, []byte(script), 0755); err != nil {
		t.Fatalf("write mock plugin script: %v", err)
	}
	return scriptPath
}

func TestPrinter(t *testing.T) {
	p := NewBufferPrinter("  ")
	p.SetVar("pkg", "demo")
	p.Println("package $pkg$")
	p.BlankLine()
	p.Println("class $name$ {", "name", "User")
	p.WithIndent(func() {
		p.Println("val price = \"$$100\" // $comment$", "comment", "literal dollar")
		p.EmitInsertionPoint("//", "class_body")
	})
	p.Println("}")

	if err := p.Err(); err != nil {
		t.Fatalf("Printer.Err() = %v", err)
	}

	want := "package demo\n\nclass User {\n  val price = \"$100\" // literal dollar\n  // @@tarsc_insertion_point(class_body)\n}\n"
	if got := p.String(); got != want {
		t.Errorf("Printer output mismatch:\ngot:\n%q\nwant:\n%q", got, want)
	}

	// Undefined variable produces error
	p2 := NewBufferPrinter("  ")
	p2.Println("hello $missing$")
	if p2.Err() == nil || !strings.Contains(p2.Err().Error(), "undefined variable") {
		t.Errorf("expected undefined variable error, got %v", p2.Err())
	}
}

func TestGeneratorContextInsertionPointsAndSecurity(t *testing.T) {
	ctx := NewGeneratorContext(false)

	// Path traversal & absolute path guards
	badPaths := []string{
		"",
		"../escape.txt",
		"sub/../../escape.txt",
		"/etc/passwd",
		"C:/Windows/System32/bad.txt",
	}
	for _, bp := range badPaths {
		if err := ctx.WriteFile(bp, []byte("x")); err == nil {
			t.Errorf("expected path %q to be rejected when allowPathEscape=false", bp)
		}
	}

	// Escape allowed when explicitly opted in
	unsafeCtx := NewGeneratorContext(true)
	if err := unsafeCtx.WriteFile("../allowed.txt", []byte("ok")); err != nil {
		t.Errorf("expected allowPathEscape=true to allow relative parent path, got: %v", err)
	}

	// Insertion point preserving indentation & multiple sequential inserts
	w, err := ctx.Open("pkg/model.kt")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	_, _ = w.Write([]byte("class Model {\n    // @@tarsc_insertion_point(members)\n}\n"))
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	ins1, err := ctx.OpenForInsert("pkg/model.kt", "members")
	if err != nil {
		t.Fatalf("OpenForInsert 1: %v", err)
	}
	_, _ = ins1.Write([]byte("val a: Int = 1\n"))
	if err := ins1.Close(); err != nil {
		t.Fatalf("Close insert 1: %v", err)
	}

	if err := ctx.Insert("pkg/model.kt", "members", []byte("val b: Int = 2")); err != nil {
		t.Fatalf("Insert 2: %v", err)
	}

	// Missing insertion point returns error
	if err := ctx.Insert("pkg/model.kt", "nonexistent", []byte("x")); err == nil {
		t.Errorf("expected error for missing insertion point")
	}

	got := string(ctx.Files()["pkg/model.kt"])
	want := "class Model {\n    val a: Int = 1\n    val b: Int = 2\n    // @@tarsc_insertion_point(members)\n}\n"
	if got != want {
		t.Errorf("insertion point mismatch:\ngot:\n%q\nwant:\n%q", got, want)
	}
	if ctx.FileCount() != 1 || ctx.FileList()[0] != "pkg/model.kt" {
		t.Errorf("unexpected file tracking: count=%d list=%v", ctx.FileCount(), ctx.FileList())
	}
}

func TestGeneratorContextFlushDirAndZip(t *testing.T) {
	ctx := NewGeneratorContext(false)
	if err := ctx.WriteFile("a/one.txt", []byte("hello one")); err != nil {
		t.Fatal(err)
	}
	if err := ctx.WriteFile("b/two.txt", []byte("hello two")); err != nil {
		t.Fatal(err)
	}

	// Flush to directory
	outDir := filepath.Join(t.TempDir(), "gen")
	if err := ctx.Flush(outDir); err != nil {
		t.Fatalf("FlushToDir failed: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(outDir, "a", "one.txt"))
	if err != nil || string(data) != "hello one" {
		t.Fatalf("unexpected dir file: %q, err=%v", string(data), err)
	}

	// Flush to .zip and .jar
	for _, ext := range []string{".zip", ".jar"} {
		archivePath := filepath.Join(t.TempDir(), "bundle"+ext)
		if err := ctx.Flush(archivePath); err != nil {
			t.Fatalf("Flush(%s) failed: %v", ext, err)
		}
		zr, err := zip.OpenReader(archivePath)
		if err != nil {
			t.Fatalf("zip.OpenReader(%s): %v", archivePath, err)
		}
		entries := make(map[string]string)
		for _, f := range zr.File {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			entries[f.Name] = string(b)
		}
		_ = zr.Close()

		if len(entries) != 2 || entries["a/one.txt"] != "hello one" || entries["b/two.txt"] != "hello two" {
			t.Errorf("unexpected %s archive contents: %+v", ext, entries)
		}
	}
}

func TestDescriptorPoolTopologicalOrderAndLinking(t *testing.T) {
	mem := parser.NewMemorySourceTree(map[string]string{
		"base.tars": `module Base {
    enum Code { OK = 0, FAIL = 1 };
    struct Meta {
        0 require string id;
        1 optional Code code = OK;
    };
};`,
		"mid.tars": `#include "base.tars"
module Mid {
    struct Envelope {
        0 require Base::Meta meta;
        1 optional vector<Base::Code> codes;
    };
};`,
		"app.tars": `#include "mid.tars"
#include "base.tars"
module App {
    struct Request {
        0 require Mid::Envelope env;
        1 optional map<string, Base::Meta> extras;
    };
    interface AppSvc {
        Base::Code submit(Request req, out Base::Meta meta);
    };
};`,
	})

	collector := parser.NewListErrorCollector()
	im := NewImporter(mem, collector)
	pool, primaries, err := im.Import("app.tars")
	if err != nil {
		t.Fatalf("Import failed: %v", err)
	}
	if len(primaries) != 1 || primaries[0].Name != "app.tars" {
		t.Fatalf("unexpected primaries: %+v", primaries)
	}
	if len(pool.Files) != 3 {
		t.Fatalf("expected 3 files in pool, got %d", len(pool.Files))
	}
	// Topological order: base.tars before mid.tars before app.tars
	order := []string{pool.Files[0].Name, pool.Files[1].Name, pool.Files[2].Name}
	if order[0] != "base.tars" || order[1] != "mid.tars" || order[2] != "app.tars" {
		t.Errorf("unexpected topological order: %v", order)
	}

	// Verify resolved pointers on CustomType fields & operations
	reqStruct := pool.FindStruct("App::Request")
	if reqStruct == nil {
		t.Fatal("App::Request not indexed")
	}
	envCT := reqStruct.Fields[0].Type.(*ast.CustomType)
	if envCT.ResolvedKind != ast.ResolvedStruct || envCT.ResolvedStruct == nil || envCT.ResolvedSID != "Mid::Envelope" {
		t.Errorf("env CustomType not resolved properly: %+v", envCT)
	}
	mapValCT := reqStruct.Fields[1].Type.(*ast.MapType).ValueType.(*ast.CustomType)
	if mapValCT.ResolvedKind != ast.ResolvedStruct || mapValCT.ResolvedSID != "Base::Meta" {
		t.Errorf("map value CustomType not resolved: %+v", mapValCT)
	}

	svc := pool.FindInterface("App::AppSvc")
	retCT := svc.Operations[0].ReturnType.(*ast.CustomType)
	if retCT.ResolvedKind != ast.ResolvedEnum || retCT.ResolvedEnum == nil || retCT.ResolvedSID != "Base::Code" {
		t.Errorf("operation return CustomType not resolved to enum: %+v", retCT)
	}
}

func TestSemanticValidation(t *testing.T) {
	cases := []struct {
		name    string
		idl     string
		wantErr string
	}{
		{
			name: "duplicate field tags",
			idl: `module M {
                struct S {
                    0 require int a;
                    0 optional string b;
                };
            };`,
			wantErr: "duplicate field tag 0",
		},
		{
			name: "duplicate symbol names in namespace",
			idl: `module M {
                struct Dup { 0 require int x; };
                enum Dup { A = 0 };
            };`,
			wantErr: `duplicate symbol "Dup"`,
		},
		{
			name: "undefined type",
			idl: `module M {
                struct S {
                    0 require DoesNotExist missing;
                };
            };`,
			wantErr: `undefined type "DoesNotExist"`,
		},
		{
			name: "key references missing struct",
			idl: `module M {
                struct S { 0 require int id; };
                key[MissingStruct, id];
            };`,
			wantErr: `references undefined struct "MissingStruct"`,
		},
		{
			name: "key references missing field",
			idl: `module M {
                struct S { 0 require int id; };
                key[S, id, ghostField];
            };`,
			wantErr: `references undefined field "ghostField"`,
		},
		{
			name: "duplicate enum member name",
			idl: `module M {
                enum E {
                    A = 0,
                    A = 1
                };
            };`,
			wantErr: `duplicate enum member "A"`,
		},
		{
			name: "incompatible int default string",
			idl: `module M {
                struct S {
                    0 optional int count = "not_a_number";
                };
            };`,
			wantErr: "incompatible default value",
		},
		{
			name: "incompatible bool default number",
			idl: `module M {
                struct S {
                    0 optional bool ok = 123;
                };
            };`,
			wantErr: "incompatible default value",
		},
		{
			name: "negative unsigned default",
			idl: `module M {
                struct S {
                    0 optional unsigned int u = -5;
                };
            };`,
			wantErr: "negative default value",
		},
		{
			name: "incompatible enum default",
			idl: `module M {
                enum E { ONE = 1 };
                struct S {
                    0 optional E e = NO_SUCH_MEMBER;
                };
            };`,
			wantErr: "incompatible default value",
		},
		{
			name: "default value on container",
			idl: `module M {
                struct S {
                    0 optional vector<int> v = 0;
                };
            };`,
			wantErr: "cannot have a default value",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mem := parser.NewMemorySourceTree(map[string]string{"bad.tars": tc.idl})
			im := NewImporter(mem, nil)
			_, _, err := im.Import("bad.tars")
			if err == nil {
				t.Fatalf("expected validation error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %q, want substring %q", err.Error(), tc.wantErr)
			}
		})
	}
}

func TestFileDescriptorSetRoundTrip(t *testing.T) {
	mem := parser.NewMemorySourceTree(map[string]string{
		"common.tars": `// Common header
module Common {
    // Status doc
    enum Status { OK = 0, ERR = 1 };
};`,
		"svc.tars": `#include "common.tars"
module Svc {
    // Request doc
    struct Req {
        0 require int id; // id doc
        2 optional Common::Status status = OK;
        5 optional vector<byte> payload;
    };
    key[Req, id];
};`,
	})

	im := NewImporter(mem, nil)
	pool, primaries, err := im.Import("svc.tars")
	if err != nil {
		t.Fatalf("Import failed: %v", err)
	}

	// Without imports & without source info
	dsMinimal := pool.BuildFileDescriptorSet(primaries, false, false)
	if len(dsMinimal.Files) != 1 {
		t.Fatalf("expected 1 file when includeImports=false, got %d", len(dsMinimal.Files))
	}
	if dsMinimal.Files[0].Namespaces[0].Structs[0].Source != nil {
		t.Errorf("expected nil Source when includeSourceInfo=false")
	}

	// With imports & with source info -> JSON round-trip -> reload pool
	dsFull := pool.BuildFileDescriptorSet(primaries, true, true)
	if len(dsFull.Files) != 2 {
		t.Fatalf("expected 2 files when includeImports=true, got %d", len(dsFull.Files))
	}

	dsFile := filepath.Join(t.TempDir(), "schema.json")
	if err := WriteDescriptorSetFile(dsFile, dsFull); err != nil {
		t.Fatalf("WriteDescriptorSetFile: %v", err)
	}
	reloadedSet, err := ReadDescriptorSetFile(dsFile)
	if err != nil {
		t.Fatalf("ReadDescriptorSetFile: %v", err)
	}

	reloadedPool, reloadedFDs, err := LoadFromDescriptorSet(reloadedSet, nil)
	if err != nil {
		t.Fatalf("LoadFromDescriptorSet: %v", err)
	}
	if len(reloadedFDs) != 2 {
		t.Fatalf("expected 2 reloaded files, got %d", len(reloadedFDs))
	}
	reqStruct := reloadedPool.FindStruct("Svc::Req")
	if reqStruct == nil {
		t.Fatal("Svc::Req missing after round-trip")
	}
	if reqStruct.LeadingComments != "Request doc" {
		t.Errorf("Struct LeadingComments lost after round-trip: %q", reqStruct.LeadingComments)
	}
	if reqStruct.Fields[0].TrailingComments != "id doc" {
		t.Errorf("Field TrailingComments lost after round-trip: %q", reqStruct.Fields[0].TrailingComments)
	}
	statusCT := reqStruct.Fields[1].Type.(*ast.CustomType)
	if statusCT.ResolvedKind != ast.ResolvedEnum || statusCT.ResolvedEnum == nil {
		t.Errorf("ResolvedEnum not re-linked after DescriptorSet reload: %+v", statusCT)
	}
	if len(reqStruct.Keys) != 1 || reqStruct.Keys[0] != "id" {
		t.Errorf("Keys lost after round-trip: %v", reqStruct.Keys)
	}
}

func TestSubprocessMockPluginAndInsertionPoint(t *testing.T) {
	tmpDir := t.TempDir()
	idlPath := filepath.Join(tmpDir, "demo.tars")
	if err := os.WriteFile(idlPath, []byte(`module Demo { struct S { 0 require int id; }; };`), 0644); err != nil {
		t.Fatal(err)
	}

	pluginDir := filepath.Join(tmpDir, "bin")
	if err := os.MkdirAll(pluginDir, 0755); err != nil {
		t.Fatal(err)
	}
	explicitPlugin := makeMockPluginScript(t, pluginDir, "custom-plugin", "ok")
	_ = makeMockPluginScript(t, pluginDir, "tarsc-gen-autopkg", "ok")
	insertPlugin := makeMockPluginScript(t, pluginDir, "tarsc-gen-ins", "insert")
	failRespPlugin := makeMockPluginScript(t, pluginDir, "tarsc-gen-failresp", "fail_response")
	failExitPlugin := makeMockPluginScript(t, pluginDir, "tarsc-gen-failexit", "fail_exit")

	// 1. Explicit --plugin=mock=<path> + --mock_out=k=v:<dir>
	outExplicit := filepath.Join(tmpDir, "out-explicit")
	cli := NewCommandLineInterface("2.0.0", "2026-04")
	var stdout, stderr bytes.Buffer
	cli.SetStdout(&stdout)
	cli.SetStderr(&stderr)

	code := cli.Run([]string{
		"--no-color",
		"--plugin=mock=" + explicitPlugin,
		"--mock_out=foo=bar:" + outExplicit,
		idlPath,
	})
	if code != 0 {
		t.Fatalf("explicit plugin Run failed (code=%d): stderr=%s", code, stderr.String())
	}
	got, err := os.ReadFile(filepath.Join(outExplicit, "plugin_out.txt"))
	if err != nil {
		t.Fatalf("read plugin_out.txt: %v", err)
	}
	if !strings.Contains(string(got), "param=foo=bar;ver=2.0.0") {
		t.Errorf("unexpected plugin output: %q", string(got))
	}

	// 2. Auto-discovery of tarsc-gen-autopkg from PATH
	t.Setenv("PATH", pluginDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	outAuto := filepath.Join(tmpDir, "out-auto")
	stdout.Reset()
	stderr.Reset()
	code = cli.Run([]string{
		"--no-color",
		"--autopkg_out=" + outAuto,
		"--autopkg_opt=env=prod",
		idlPath,
	})
	if code != 0 {
		t.Fatalf("PATH auto-discovered plugin failed (code=%d): stderr=%s", code, stderr.String())
	}
	gotAuto, err := os.ReadFile(filepath.Join(outAuto, "plugin_out.txt"))
	if err != nil {
		t.Fatalf("read auto plugin output: %v", err)
	}
	if !strings.Contains(string(gotAuto), "param=env=prod") {
		t.Errorf("unexpected auto plugin output: %q", string(gotAuto))
	}

	// 3. Built-in generator + plugin sharing same output dir via @@tarsc_insertion_point
	cliWithBase := NewCommandLineInterface("2.0.0", "2026-04")
	cliWithBase.SetStdout(&stdout)
	cliWithBase.SetStderr(&stderr)
	cliWithBase.RegisterGenerator(&FuncGenerator{
		LangName:        "base",
		LangDescription: "Base emitter with insertion point",
		LangFileExt:     ".txt",
		Features:        FeatureInsertionPoints,
		GenerateFunc: func(req *GenerateRequest, ctx *GeneratorContext) error {
			p := NewBufferPrinter("    ")
			p.Println("package main")
			p.WithIndent(func() {
				p.EmitInsertionPoint("//", "extra_methods")
			})
			return ctx.WriteFile("base.txt", p.Bytes())
		},
	})
	outShared := filepath.Join(tmpDir, "out-shared")
	stdout.Reset()
	stderr.Reset()
	code = cliWithBase.Run([]string{
		"--no-color",
		"--base_out=" + outShared,
		"--plugin=ins=" + insertPlugin,
		"--ins_out=tag=v1:" + outShared,
		idlPath,
	})
	if code != 0 {
		t.Fatalf("shared insertion-point plugin failed (code=%d): stderr=%s", code, stderr.String())
	}
	mergedData, err := os.ReadFile(filepath.Join(outShared, "base.txt"))
	if err != nil {
		t.Fatalf("read base.txt: %v", err)
	}
	wantMerged := "package main\n    // injected by plugin param=tag=v1\n    func Extra() {}\n    // @@tarsc_insertion_point(extra_methods)\n"
	if string(mergedData) != wantMerged {
		t.Errorf("insertion point merged output mismatch:\ngot:\n%q\nwant:\n%q", string(mergedData), wantMerged)
	}

	// 4. Plugin returning protocol error or non-zero exit code
	for _, tc := range []struct {
		name   string
		plugin string
		want   string
	}{
		{"protocol error", failRespPlugin, "simulated protocol error"},
		{"nonzero exit", failExitPlugin, "simulated plugin crash"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout.Reset()
			stderr.Reset()
			c := cli.Run([]string{
				"--no-color",
				"--plugin=bad=" + tc.plugin,
				"--bad_out=" + filepath.Join(tmpDir, "bad-"+tc.name),
				idlPath,
			})
			if c == 0 {
				t.Fatalf("expected non-zero exit for %s", tc.name)
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Errorf("stderr = %q, want substring %q", stderr.String(), tc.want)
			}
		})
	}
}

func TestCommandLineInterfaceFlagsArgFileDepsFreeTagsAndWarnings(t *testing.T) {
	tmpDir := t.TempDir()
	incDir := filepath.Join(tmpDir, "inc")
	if err := os.MkdirAll(incDir, 0755); err != nil {
		t.Fatal(err)
	}
	commonPath := filepath.Join(incDir, "common.tars")
	if err := os.WriteFile(commonPath, []byte(`module Common {
    enum Err { OK = 0, FAIL = 1 };
    struct Header { 0 require string trace; };
};`), 0644); err != nil {
		t.Fatal(err)
	}
	mainPath := filepath.Join(tmpDir, "service.tars")
	if err := os.WriteFile(mainPath, []byte(`#include "common.tars"
module Svc {
    struct Body {
        0 require Common::Header hdr;
        1 optional int a;
        2 optional int b;
        5 optional Common::Err err = OK;
    };
};`), 0644); err != nil {
		t.Fatal(err)
	}

	// Register a tiny mock built-in language generator that captures options
	var capturedOpts map[string]string
	makeCLI := func() (*CommandLineInterface, *bytes.Buffer, *bytes.Buffer) {
		cli := NewCommandLineInterface("2.0.0", "2026-04")
		var out, errBuf bytes.Buffer
		cli.SetStdout(&out)
		cli.SetStderr(&errBuf)
		cli.RegisterGenerator(&FuncGenerator{
			LangName:        "java",
			LangAliases:     []string{"jvm"},
			LangDescription: "Mock Java",
			LangFileExt:     ".java",
			GenerateFunc: func(req *GenerateRequest, ctx *GeneratorContext) error {
				capturedOpts = req.Options
				return ctx.WriteFile(req.BaseName+".java", []byte("// opts="+req.Parameter+"\n"))
			},
		})
		return cli, &out, &errBuf
	}

	// 1. @argfile + --dependency_out + --print_free_tags + --descriptor_set_out + legacy java flags
	outDir := filepath.Join(tmpDir, "java-out")
	depFile := filepath.Join(tmpDir, "service.d")
	dsFile := filepath.Join(tmpDir, "service.desc.json")
	argFile := filepath.Join(tmpDir, "flags.args")
	argContent := strings.Join([]string{
		"--no-color",
		"-I", incDir,
		"--java-package-prefix=com.demo.",
		"--java-servant",
		"-o", "java:" + outDir,
		"--dependency_out=" + depFile,
		"--descriptor_set_out=" + dsFile,
		"--include_imports",
		"--include_source_info",
		"--print_free_tags",
		mainPath,
	}, "\n")
	if err := os.WriteFile(argFile, []byte(argContent), 0644); err != nil {
		t.Fatal(err)
	}

	cli, stdout, stderr := makeCLI()
	if code := cli.Run([]string{"@" + argFile}); code != 0 {
		t.Fatalf("CLI @argfile failed (code=%d): stderr=%s", code, stderr.String())
	}

	// Verify legacy Java flags were mapped into options
	if capturedOpts["package_prefix"] != "com.demo." || capturedOpts["mode"] != "servant" {
		t.Errorf("legacy Java flags not mapped: %+v", capturedOpts)
	}

	// Verify --print_free_tags output (used tags 0, 1, 2, 5 -> free: 3-4 6-max)
	if !strings.Contains(stdout.String(), "Svc::Body") || !strings.Contains(stdout.String(), "free: 3-4 6-max") {
		t.Errorf("unexpected --print_free_tags stdout:\n%s", stdout.String())
	}

	// Verify --dependency_out contains both mainPath and commonPath
	depBytes, err := os.ReadFile(depFile)
	if err != nil {
		t.Fatalf("read depFile: %v", err)
	}
	depStr := string(depBytes)
	if !strings.Contains(depStr, "service.java "+dsFile+":") || !strings.Contains(depStr, "service.tars") || !strings.Contains(depStr, "common.tars") {
		t.Errorf("unexpected dependency_out contents:\n%s", depStr)
	}

	// 2. Round-trip generate from --descriptor_set_in into a .jar archive
	jarOut := filepath.Join(tmpDir, "models.jar")
	cli2, _, stderr2 := makeCLI()
	if code := cli2.Run([]string{
		"--no-color",
		"--descriptor_set_in=" + dsFile,
		"--java_out=package=com.override:" + jarOut,
		"service.tars",
	}); code != 0 {
		t.Fatalf("CLI --descriptor_set_in -> .jar failed (code=%d): %s", code, stderr2.String())
	}
	if capturedOpts["package"] != "com.override" {
		t.Errorf("expected --java_out inline option package=com.override, got %+v", capturedOpts)
	}
	zr, err := zip.OpenReader(jarOut)
	if err != nil {
		t.Fatalf("open generated jar: %v", err)
	}
	if len(zr.File) != 1 || zr.File[0].Name != "service.java" {
		t.Errorf("unexpected jar entries: %+v", zr.File)
	}
	_ = zr.Close()

	// 3. --fatal_warnings turns a warning (non-.tars extension) into exit code 1
	weirdPath := filepath.Join(tmpDir, "schema.idl")
	if err := os.WriteFile(weirdPath, []byte("module W { struct S { 0 require int id; }; };"), 0644); err != nil {
		t.Fatal(err)
	}
	cli3, _, stderr3 := makeCLI()
	if code := cli3.Run([]string{"--no-color", "--fatal_warnings", "--print_free_tags", weirdPath}); code == 0 {
		t.Errorf("expected non-zero exit code with --fatal_warnings on warning")
	}
	if !strings.Contains(stderr3.String(), "warning") {
		t.Errorf("expected warning in stderr, got: %s", stderr3.String())
	}

	// 4. --list-langs, --version, --help
	for _, flag := range []string{"--list-langs", "--version", "--help"} {
		cliInfo, outBuf, errBuf := makeCLI()
		if code := cliInfo.Run([]string{"--no-color", flag}); code != 0 {
			t.Errorf("%s failed with code %d: %s", flag, code, errBuf.String())
		}
		if outBuf.Len() == 0 && errBuf.Len() == 0 {
			t.Errorf("%s produced no output", flag)
		}
		if flag == "--version" && (strings.Count(outBuf.String(), "ruanshudong@qq.com") != 1 || strings.Contains(outBuf.String(), "Tencent company")) {
			t.Errorf("unexpected version banner: %s", outBuf.String())
		}
	}
}

func TestWireTagLimit(t *testing.T) {
	t.Setenv("TARSC_LANG", "en")
	file := filepath.Join(t.TempDir(), "Limit.tars")
	for _, tag := range []int{255, 256} {
		input := fmt.Sprintf("module M { struct T { %d require int n; }; };", tag)
		if err := os.WriteFile(file, []byte(input), 0644); err != nil {
			t.Fatal(err)
		}
		cli := NewCommandLineInterface("test", "")
		var out, diagnostic bytes.Buffer
		cli.SetStdout(&out)
		cli.SetStderr(&diagnostic)
		status := cli.Run([]string{"--print_free_tags", file})
		if tag == 255 {
			if status != 0 || !strings.HasSuffix(strings.TrimSpace(out.String()), "free: 0-254") {
				t.Fatalf("unexpected free tags: %s %s", out.String(), diagnostic.String())
			}
		} else if status == 0 || !strings.Contains(diagnostic.String(), "tag 256 outside Tars range 0-255") {
			t.Fatalf("expected tag range error, got %s %s", out.String(), diagnostic.String())
		}
	}
	full := &ast.Struct{}
	for tag := 0; tag <= 255; tag++ {
		full.Fields = append(full.Fields, &ast.Field{Tag: tag})
	}
	if free := ComputeFreeTags(full); len(free) != 0 {
		t.Fatalf("full struct has free tags: %v", free)
	}
}

func TestOperationWireTagLimit(t *testing.T) {
	t.Setenv("TARSC_LANG", "en")
	for _, direction := range []string{"in", "out", "mixed"} {
		for _, count := range []int{255, 256} {
			t.Run(fmt.Sprintf("%s-%d", direction, count), func(t *testing.T) {
				args := make([]string, count)
				for i := range args {
					prefix := ""
					if direction == "out" || (direction == "mixed" && i%2 == 1) {
						prefix = "out "
					}
					args[i] = fmt.Sprintf("%sint p%d", prefix, i)
				}
				tmp := t.TempDir()
				src := filepath.Join(tmp, "Limit.tars")
				data := "module M {interface Service {int f(" + strings.Join(args, ",") + ");};};"
				if err := os.WriteFile(src, []byte(data), 0644); err != nil {
					t.Fatal(err)
				}
				cli := NewCommandLineInterface("test", "")
				var diagnostic bytes.Buffer
				cli.SetStderr(&diagnostic)
				cli.SetStdout(io.Discard)
				dst := filepath.Join(tmp, "api.json")
				status := cli.Run([]string{"--descriptor_set_out=" + dst, src})
				_, err := os.Stat(dst)
				if count == 255 {
					if status != 0 || err != nil {
						t.Fatalf("valid parameters rejected: %s %v", diagnostic.String(), err)
					}
				} else if status == 0 || !os.IsNotExist(err) || !strings.Contains(diagnostic.String(), "256 parameters, maximum is 255") {
					t.Fatalf("expected range error without output, got %s %v", diagnostic.String(), err)
				}
			})
		}
	}
}

func TestResolvedDocumentLiteralIsolation(t *testing.T) {
	tree := parser.NewMemorySourceTree(map[string]string{
		"base.tars": `module Base {const string TEXT = "你好\n\"Tars\"\\folder\t"; const string COPY=TEXT;};`,
		"use.tars": `#include "base.tars"
 module App {const string LABEL = Base::COPY; struct Row {0 optional string text = LABEL;};};`,
	})
	pool, files, err := NewImporter(tree, parser.NewListErrorCollector()).Import("use.tars")
	if err != nil {
		t.Fatal(err)
	}
	req := GenerateRequest{Pool: pool, File: files[0], Document: files[0].Document}
	for _, quote := range []bool{true, false, true} {
		doc, err := req.ResolvedDocument(quote)
		if err != nil {
			t.Fatal(err)
		}
		want := "\"你好\n\"Tars\"\\folder\t\""
		if quote {
			want = `"你好\n\"Tars\"\\folder\t"`
		}
		ns := doc.Namespaces[0]
		if ns.Consts[0].Value != want || ns.Structs[0].Fields[0].DefaultValue != want {
			t.Fatalf("quote=%v got %q and %q", quote, ns.Consts[0].Value, ns.Structs[0].Fields[0].DefaultValue)
		}
		if req.Document.Namespaces[0].Structs[0].Fields[0].DefaultValue != "LABEL" {
			t.Fatal("shared syntax tree changed")
		}
	}
}
