package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func enterProject(t *testing.T, dir string) {
	t.Helper()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(previous); err != nil {
			t.Error(err)
		}
	})
}

const localTypes = "module Local { struct Item { 0 require int id; }; };"

func TestPrimaryBeforeIncludeMapping(t *testing.T) {
	root := t.TempDir()
	enterProject(t, root)
	projectFile(t, root, "Types.tars", localTypes)
	projectFile(t, root, "v1/Types.tars", strings.Replace(localTypes, "Local", "Mapped", 1))
	projectRun(t, "", "-I", "v1", "--python_out=gen", "Types.tars")
	projectRead(t, "gen/Local/Types.py")
	projectFile(t, root, "Use.tars", "#include \"Types.tars\"\nmodule App { struct Ref { 0 require Mapped::Item item; }; };")
	projectRun(t, "", "-I", "v1", "--cpp_out=gen", "Use.tars")
	for _, kind := range []string{"descriptor_set", "manifest", "dependency"} {
		projectRun(t, "output path conflict", "-I", "v1", "--cpp_out=other", "--"+kind+"_out=Types.tars", "Types.tars")
	}
	if err := merge([]string{"-I", "v1", "--out=Types.tars", "Types.tars"}, io.Discard, "en"); err == nil {
		t.Fatal("merge accepted primary as output")
	}
	if projectRead(t, "Types.tars") != localTypes {
		t.Fatal("primary overwritten")
	}
	if err := os.Symlink("Types.tars", "alias"); err != nil {
		t.Skip(err)
	}
	projectRun(t, "output path conflict", "--descriptor_set_out=alias", "Types.tars")
	if err := merge([]string{"--out=alias", "Types.tars"}, io.Discard, "en"); err == nil {
		t.Fatal("merge followed output alias")
	}
}

func TestNestedResponseInputs(t *testing.T) {
	root := t.TempDir()
	enterProject(t, root)
	projectFile(t, root, "Types.tars", localTypes)
	projectFile(t, root, "build.args", "@parts/Types.h @./parts/Types.h")
	projectFile(t, root, "parts/Types.h", "Types.tars")
	projectRun(t, "", "--cpp_out=gen", "--dependency_out=gen.d", "@build.args")
	deps := projectRead(t, "gen.d")
	for _, input := range []string{"build.args", "parts/Types.h"} {
		if strings.Count(deps, input) != 1 {
			t.Fatal(deps)
		}
		for _, kind := range []string{"descriptor_set", "manifest", "dependency"} {
			projectRun(t, "output path conflict", "--cpp_out=other", "--"+kind+"_out="+input, "@build.args")
		}
	}
	projectRun(t, "output path conflict", "--cpp_out=parts", "@build.args")
	if _, err := os.Stat("other/Types.h"); !os.IsNotExist(err) {
		t.Fatal("partial output after conflict")
	}
	if projectRead(t, "parts/Types.h") != "Types.tars" {
		t.Fatal("response file overwritten")
	}
	projectFile(t, root, "consumer.args", "--descriptor_set_in=types.json")
	projectRun(t, "", "--descriptor_set_out=types.json", "Types.tars")
	projectRun(t, "", "--dependency_out=sdk.d", "--cpp_out=sdk", "@consumer.args")
	d := projectRead(t, "sdk.d")
	if !strings.Contains(d, "consumer.args") || !strings.Contains(d, "types.json") || strings.Contains(d, "Types.tars") {
		t.Fatal(d)
	}
}

func TestDescriptorPublisherAcrossDirectories(t *testing.T) {
	root := t.TempDir()
	enterProject(t, root)
	for _, version := range []string{"v1", "v2"} {
		projectFile(t, root, version+"/Types.tars", strings.Replace(localTypes, "Item", "Item"+version, 1))
		projectRun(t, "", "--descriptor_set_out="+version+".json", version+"/Types.tars")
	}
	if err := os.Mkdir("consumer", 0755); err != nil {
		t.Fatal(err)
	}
	for lang, path := range map[string]string{"cpp": "Types.h", "python": "Local/Types.py"} {
		t.Run(lang, func(t *testing.T) {
			projectRun(t, "", "--descriptor_set_in=v1.json", "--"+lang+"_out=sdk")
			before := projectRead(t, "sdk/"+path)
			projectRun(t, "", "--descriptor_set_in=v2.json", "--"+lang+"_out=sdk")
			if !strings.Contains(projectRead(t, "sdk/"+path), "Itemv2") {
				t.Fatal("publisher change did not update output")
			}
			enterProject(t, "consumer")
			projectRun(t, "", "--descriptor_set_in=../v1.json", "--"+lang+"_out=../sdk")
			if projectRead(t, "../sdk/"+path) != before {
				t.Fatal("marker depends on cwd")
			}
			projectRun(t, "", "--descriptor_set_out=../v1.json", "../v2/Types.tars")
			projectRun(t, "", "--descriptor_set_in=../v1.json", "--"+lang+"_out=../sdk")
			if !strings.Contains(projectRead(t, "../sdk/"+path), "Itemv2") {
				t.Fatal("update not applied")
			}
			projectRun(t, "", "--descriptor_set_out=../v1.json", "../v1/Types.tars")
		})
	}
}

func TestPortableSiblingDescriptors(t *testing.T) {
	for _, explicit := range []bool{true, false} {
		var previous string
		for i := 0; i < 2; i++ {
			root := t.TempDir()
			projectFile(t, root, "shared/Common.tars", localTypes)
			entry := projectFile(t, root, "api/Orders.tars", "#include \"../shared/Common.tars\"\nmodule App { struct Order { 0 require Local::Item item; }; };")
			out := filepath.Join(root, "orders.json")
			args := []string{"--descriptor_set_out=" + out, "--include_source_info", "--include_imports", entry}
			if explicit {
				args = append([]string{"-I", root}, args...)
			}
			projectRun(t, "", args...)
			data := projectRead(t, out)
			if strings.Contains(data, filepath.ToSlash(root)) || i > 0 && previous != data || explicit && !strings.Contains(data, "shared/Common.tars") {
				t.Fatal(data)
			}
			projectRun(t, "", "--descriptor_set_in="+out, "--python_out="+t.TempDir())
			previous = data
		}
	}
}

func TestPortableGeneratorNames(t *testing.T) {
	root := t.TempDir()
	for _, base := range []string{"job_test", "job_linux", "job_windows", "job_arm64", "job_linux_amd64", "_common", ".hidden"} {
		src := projectFile(t, root, base+".tars", localTypes)
		projectRun(t, "Go build may ignore", "--go_out="+root, src)
	}
	for _, base := range []string{"user-model", "user.service", "123order", "payment api"} {
		src := projectFile(t, root, base+".tars", localTypes)
		use := projectFile(t, root, "Use.tars", "#include \""+base+".tars\"\nmodule App { struct Use { 0 require Local::Item item; }; };")
		for _, lang := range []string{"python", "rust", "cpp"} {
			for _, input := range []string{src, use} {
				projectRun(t, "IDL basename", "--"+lang+"_out="+root, input)
			}
		}
	}
	a := projectFile(t, root, "Base.tars", localTypes)
	b := projectFile(t, root, "Ref.tars", "#include \"Base.tars\"\nmodule local { struct Item { 0 require string name; }; };")
	projectRun(t, "differ only in case", "--go_out="+root, a, b)
	ds := filepath.Join(root, "models.json")
	projectRun(t, "", "--descriptor_set_out="+ds, "--include_imports", b)
	projectRun(t, "differ only in case", "--go_out="+root, "--descriptor_set_in="+ds, "Ref.tars")
	projectRun(t, "", "--go_out="+root, "--descriptor_set_in="+ds, "Base.tars")
}
