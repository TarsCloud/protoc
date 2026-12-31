package main

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/TarsCloud/protoc/internal/i18n"
)

func TestBareInvocationShowsHelp(t *testing.T) {
	cli := NewCLI()
	var output bytes.Buffer
	cli.SetStdout(&output)
	cli.SetStderr(&output)
	if code := cli.Run([]string{"--help"}); code != 0 || output.Len() == 0 {
		t.Fatalf("--help returned %d with output %q", code, output.String())
	}
	help := output.String()
	output.Reset()
	if code := cli.Run(nil); code != 0 || output.String() != help {
		t.Fatalf("bare invocation returned %d with output %q", code, output.String())
	}
	for _, arg := range []string{"--cpp_out=.", "--lang=en"} {
		output.Reset()
		if code := cli.Run([]string{arg}); code != 1 {
			t.Errorf("%s without an input returned %d, want 1", arg, code)
		}
	}
}

func TestTarscCLIAllBuiltinLanguagesEndToEnd(t *testing.T) {
	tmpDir := t.TempDir()
	commonPath := filepath.Join(tmpDir, "common.tars")
	if err := os.WriteFile(commonPath, []byte(`module CommonNs {
    enum CommonCode {
        COMMON_OK = 0,
        COMMON_ERR = 1
    };
    struct CommonMeta {
        0 require string traceId;
        1 optional CommonCode code = COMMON_OK;
    };
};`), 0644); err != nil {
		t.Fatal(err)
	}

	svcPath := filepath.Join(tmpDir, "service.tars")
	if err := os.WriteFile(svcPath, []byte(`#include "common.tars"
module AppNs {
    struct Req {
        0 require CommonNs::CommonMeta meta;
        1 optional CommonNs::CommonCode status = COMMON_OK;
        2 optional int retries = 3;
    };
    interface AppSvc {
        CommonNs::CommonCode ping(Req req, out CommonNs::CommonMeta meta);
    };
};`), 0644); err != nil {
		t.Fatal(err)
	}

	cli := NewCLI()
	var stdout, stderr bytes.Buffer
	cli.SetStdout(&stdout)
	cli.SetStderr(&stderr)

	langs := cli.RegisteredLanguages()
	if len(langs) != 14 {
		t.Fatalf("expected 14 built-in languages, got %d: %v", len(langs), langs)
	}

	args := []string{
		"--no-color",
		"-I", tmpDir,
		"--go_opt=module=example.com/gen",
		"--java_opt=package_prefix=com.example.",
		"--kotlin_opt=package_prefix=com.example.",
	}
	outBase := filepath.Join(tmpDir, "out")
	for _, lang := range langs {
		args = append(args, "--"+lang+"_out="+filepath.Join(outBase, lang))
	}
	args = append(args, commonPath, svcPath)

	if code := cli.Run(args); code != 0 {
		t.Fatalf("CLI failed across 14 languages (code=%d):\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}

	// Verify Go cross-namespace import prefix worked end-to-end via --go_opt=module=...
	goSvc, err := os.ReadFile(filepath.Join(outBase, "go", "appns", "service.go"))
	if err != nil {
		t.Fatalf("read generated service.go: %v", err)
	}
	if !strings.Contains(string(goSvc), `"example.com/gen/commonns"`) ||
		!strings.Contains(string(goSvc), `commonns.CommonMeta`) ||
		!strings.Contains(string(goSvc), `commonns.CommonCode_COMMON_OK`) {
		t.Errorf("service.go missing expected cross-namespace Go output:\n%s", string(goSvc))
	}

	// Verify C++ included enum handling worked end-to-end
	cppSvc, err := os.ReadFile(filepath.Join(outBase, "cpp", "service.h"))
	if err != nil {
		t.Fatalf("read generated service.h: %v", err)
	}
	if !strings.Contains(string(cppSvc), `_os.write((tars::Int32)status, 1);`) ||
		!strings.Contains(string(cppSvc), `status = CommonNs::COMMON_OK;`) {
		t.Errorf("service.h missing expected cross-namespace C++ enum handling:\n%s", string(cppSvc))
	}

	// Verify Kotlin cross-namespace package prefix worked end-to-end via --kotlin_opt=package_prefix=...
	ktReq, err := os.ReadFile(filepath.Join(outBase, "kotlin", "com", "example", "appns", "Req.kt"))
	if err != nil {
		t.Fatalf("read generated Req.kt: %v", err)
	}
	if !strings.Contains(string(ktReq), "package com.example.appns") ||
		!strings.Contains(string(ktReq), "import com.example.commonns.CommonMeta") ||
		!strings.Contains(string(ktReq), "CommonCode.COMMON_OK.value()") {
		t.Errorf("Req.kt missing expected cross-namespace Kotlin output:\n%s", string(ktReq))
	}
}

func TestTarscCLIListLangsIncludesAllTwelve(t *testing.T) {
	cli := NewCLI()
	var stdout, stderr bytes.Buffer
	cli.SetStdout(&stdout)
	cli.SetStderr(&stderr)

	if code := cli.Run([]string{"--lang=zh", "--no-color", "--list-langs"}); code != 0 {
		t.Fatalf("--list-langs failed (code=%d): stderr=%s", code, stderr.String())
	}

	out := stdout.String()
	expectedLangs := []string{
		"go", "java", "cpp", "python", "typescript",
		"swift", "rust", "csharp", "node", "php", "objc", "kotlin",
	}
	for _, lang := range expectedLangs {
		if !strings.Contains(out, lang) {
			t.Errorf("--list-langs output missing language %q:\n%s", lang, out)
		}
	}
	for _, want := range []string{".kt", "kt", "Kotlin 代码 (data class/Prx/PrxProxy/Coroutines/Servant)"} {
		if !strings.Contains(out, want) {
			t.Errorf("--list-langs output missing %q:\n%s", want, out)
		}
	}
}

func TestTarscCLIKotlinOptionsAndAlias(t *testing.T) {
	tmpDir := t.TempDir()
	idlPath := filepath.Join(tmpDir, "demo.tars")
	if err := os.WriteFile(idlPath, []byte(`module DemoMod {
    const int MAX_ITEMS = 10;
    enum State {
        INIT = 0,
        READY = 1
    };
    struct Item {
        0 require int id;
        1 optional State state = INIT;
    };
    interface DemoService {
        Item fetch(int id, out string note);
    };
};`), 0644); err != nil {
		t.Fatal(err)
	}

	t.Run("kotlin_out and kotlin_opt client mode without coroutines", func(t *testing.T) {
		outDir := filepath.Join(tmpDir, "client_nocoro")
		cli := NewCLI()
		var stdout, stderr bytes.Buffer
		cli.SetStdout(&stdout)
		cli.SetStderr(&stderr)

		code := cli.Run([]string{
			"--no-color",
			"--kotlin_out=" + outDir,
			"--kotlin_opt=package_prefix=com.acme.,mode=client,coroutines=false",
			idlPath,
		})
		if code != 0 {
			t.Fatalf("CLI failed (code=%d): stdout=%s stderr=%s", code, stdout.String(), stderr.String())
		}

		pkgDir := filepath.Join(outDir, "com", "acme", "demomod")
		for _, f := range []string{
			"DemoModConsts.kt",
			"State.kt",
			"Item.kt",
			"DemoServicePrx.kt",
			"DemoServicePrxProxy.kt",
			"DemoServicePrxCallback.kt",
		} {
			if _, err := os.Stat(filepath.Join(pkgDir, f)); err != nil {
				t.Errorf("expected generated file %s: %v", f, err)
			}
		}
		for _, absent := range []string{
			"DemoServiceServant.kt",
			"DemoServiceServantDispatcher.kt",
		} {
			if _, err := os.Stat(filepath.Join(pkgDir, absent)); !os.IsNotExist(err) {
				t.Errorf("did not expect %s in mode=client", absent)
			}
		}

		prxBytes, err := os.ReadFile(filepath.Join(pkgDir, "DemoServicePrx.kt"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(prxBytes), "suspend fun") {
			t.Errorf("expected no suspend fun when coroutines=false:\n%s", string(prxBytes))
		}
	})

	t.Run("kotlin_out with inline opts all mode and coroutines", func(t *testing.T) {
		outDir := filepath.Join(tmpDir, "all_coro")
		cli := NewCLI()
		var stdout, stderr bytes.Buffer
		cli.SetStdout(&stdout)
		cli.SetStderr(&stderr)

		code := cli.Run([]string{
			"--no-color",
			"--kotlin_out=package_prefix=org.test.,mode=all,coroutines=true:" + outDir,
			idlPath,
		})
		if code != 0 {
			t.Fatalf("CLI failed (code=%d): stdout=%s stderr=%s", code, stdout.String(), stderr.String())
		}

		pkgDir := filepath.Join(outDir, "org", "test", "demomod")
		for _, f := range []string{
			"DemoServicePrx.kt",
			"DemoServicePrxProxy.kt",
			"DemoServicePrxCallback.kt",
			"DemoServiceServant.kt",
			"DemoServiceServantDispatcher.kt",
		} {
			if _, err := os.Stat(filepath.Join(pkgDir, f)); err != nil {
				t.Errorf("expected generated file %s: %v", f, err)
			}
		}

		prxBytes, err := os.ReadFile(filepath.Join(pkgDir, "DemoServicePrx.kt"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(prxBytes), "suspend fun") {
			t.Errorf("expected suspend fun when coroutines=true:\n%s", string(prxBytes))
		}
	})

	t.Run("kotlin_opt exact package and servant mode", func(t *testing.T) {
		outDir := filepath.Join(tmpDir, "servant_exact")
		cli := NewCLI()
		var stdout, stderr bytes.Buffer
		cli.SetStdout(&stdout)
		cli.SetStderr(&stderr)

		code := cli.Run([]string{
			"--no-color",
			"--kotlin_out=" + outDir,
			"--kotlin_opt=package=io.custom.srv,mode=servant",
			idlPath,
		})
		if code != 0 {
			t.Fatalf("CLI failed (code=%d): stdout=%s stderr=%s", code, stdout.String(), stderr.String())
		}

		pkgDir := filepath.Join(outDir, "io", "custom", "srv")
		for _, f := range []string{"DemoServiceServant.kt", "DemoServiceServantDispatcher.kt", "Item.kt"} {
			if _, err := os.Stat(filepath.Join(pkgDir, f)); err != nil {
				t.Errorf("expected %s in mode=servant: %v", f, err)
			}
		}
		if _, err := os.Stat(filepath.Join(pkgDir, "DemoServicePrx.kt")); !os.IsNotExist(err) {
			t.Errorf("did not expect DemoServicePrx.kt in mode=servant")
		}
	})

	t.Run("classic -o kt alias", func(t *testing.T) {
		outDir := filepath.Join(tmpDir, "alias_kt")
		cli := NewCLI()
		var stdout, stderr bytes.Buffer
		cli.SetStdout(&stdout)
		cli.SetStderr(&stderr)

		code := cli.Run([]string{
			"--no-color",
			"-o", "kt:package_prefix=net.alias.:" + outDir,
			idlPath,
		})
		if code != 0 {
			t.Fatalf("-o kt failed (code=%d): stdout=%s stderr=%s", code, stdout.String(), stderr.String())
		}

		itemPath := filepath.Join(outDir, "net", "alias", "demomod", "Item.kt")
		if _, err := os.Stat(itemPath); err != nil {
			t.Fatalf("expected %s via -o kt: %v", itemPath, err)
		}
	})

	t.Run("classic -o kt without inline opts", func(t *testing.T) {
		outDir := filepath.Join(tmpDir, "alias_kt_plain")
		cli := NewCLI()
		var stdout, stderr bytes.Buffer
		cli.SetStdout(&stdout)
		cli.SetStderr(&stderr)

		code := cli.Run([]string{
			"--no-color",
			"-o", "kt:" + outDir,
			idlPath,
		})
		if code != 0 {
			t.Fatalf("-o kt:<dir> failed (code=%d): stdout=%s stderr=%s", code, stdout.String(), stderr.String())
		}

		itemPath := filepath.Join(outDir, "demomod", "Item.kt")
		if _, err := os.Stat(itemPath); err != nil {
			t.Fatalf("expected %s via -o kt:<dir>: %v", itemPath, err)
		}
	})

	t.Run("invalid kotlin_opt returns error", func(t *testing.T) {
		t.Setenv("TARSC_LANG", "en")
		outDir := filepath.Join(tmpDir, "bad_opt")
		cli := NewCLI()
		var stdout, stderr bytes.Buffer
		cli.SetStdout(&stdout)
		cli.SetStderr(&stderr)

		code := cli.Run([]string{
			"--no-color",
			"--kotlin_out=" + outDir,
			"--kotlin_opt=mode=invalid",
			idlPath,
		})
		if code == 0 {
			t.Fatalf("expected non-zero exit code for invalid kotlin mode")
		}
		if !strings.Contains(stderr.String(), "unsupported kotlin mode") {
			t.Errorf("expected unsupported kotlin mode diagnostic, got stderr:\n%s", stderr.String())
		}
	})
}

func TestTarscCLIKotlinInteropIDL(t *testing.T) {
	interopDir := filepath.Join("..", "..", "test", "interop")
	commonPath := filepath.Join(interopDir, "common.tars")
	complexPath := filepath.Join(interopDir, "complex.tars")

	outDir := t.TempDir()
	cli := NewCLI()
	var stdout, stderr bytes.Buffer
	cli.SetStdout(&stdout)
	cli.SetStderr(&stderr)

	code := cli.Run([]string{
		"--no-color",
		"-I", interopDir,
		"--kotlin_out=" + outDir,
		"--kotlin_opt=package_prefix=com.qq.tars.interop.complex.",
		commonPath,
		complexPath,
	})
	if code != 0 {
		t.Fatalf("CLI failed generating Kotlin for interop IDL (code=%d):\nstdout:\n%s\nstderr:\n%s",
			code, stdout.String(), stderr.String())
	}

	expectedFiles := []string{
		"com/qq/tars/interop/complex/interopcommon/CommonMeta.kt",
		"com/qq/tars/interop/complex/interopcommon/CommonResult.kt",
		"com/qq/tars/interop/complex/interopcommon/CommonStatus.kt",
		"com/qq/tars/interop/complex/interopcommon/InteropCommonConsts.kt",
		"com/qq/tars/interop/complex/interoptest/ComplexServicePrx.kt",
		"com/qq/tars/interop/complex/interoptest/ComplexServicePrxCallback.kt",
		"com/qq/tars/interop/complex/interoptest/ComplexServicePrxProxy.kt",
		"com/qq/tars/interop/complex/interoptest/ComplexServiceServant.kt",
		"com/qq/tars/interop/complex/interoptest/ComplexServiceServantDispatcher.kt",
		"com/qq/tars/interop/complex/interoptest/InteropTestConsts.kt",
		"com/qq/tars/interop/complex/interoptest/LeafDetail.kt",
		"com/qq/tars/interop/complex/interoptest/MiddleRecord.kt",
		"com/qq/tars/interop/complex/interoptest/PushNotice.kt",
		"com/qq/tars/interop/complex/interoptest/RootEnvelope.kt",
		"com/qq/tars/interop/complex/interoptest/StatusCode.kt",
	}

	var gotFiles []string
	err := filepath.WalkDir(outDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(outDir, p)
		if err != nil {
			return err
		}
		gotFiles = append(gotFiles, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatalf("walk output dir: %v", err)
	}
	sort.Strings(gotFiles)
	sort.Strings(expectedFiles)

	if len(gotFiles) != len(expectedFiles) {
		t.Fatalf("expected %d Kotlin files, got %d:\nwant: %v\ngot:  %v",
			len(expectedFiles), len(gotFiles), expectedFiles, gotFiles)
	}
	for i := range expectedFiles {
		if gotFiles[i] != expectedFiles[i] {
			t.Errorf("file[%d] = %q, want %q", i, gotFiles[i], expectedFiles[i])
		}
	}

	// Spot-check cross-module imports, keyed Comparable, and coroutine suspend extensions.
	midBytes, err := os.ReadFile(filepath.Join(outDir, filepath.FromSlash("com/qq/tars/interop/complex/interoptest/MiddleRecord.kt")))
	if err != nil {
		t.Fatal(err)
	}
	midCode := string(midBytes)
	if !strings.Contains(midCode, "import com.qq.tars.interop.complex.interopcommon.CommonMeta") ||
		!strings.Contains(midCode, "Comparable<MiddleRecord>") {
		t.Errorf("MiddleRecord.kt missing cross-module import or Comparable:\n%s", midCode)
	}

	prxBytes, err := os.ReadFile(filepath.Join(outDir, filepath.FromSlash("com/qq/tars/interop/complex/interoptest/ComplexServicePrx.kt")))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(prxBytes), "suspend fun") {
		t.Errorf("ComplexServicePrx.kt missing coroutine suspend helpers")
	}
}

func TestTarscCLISemaUnsignedNegativeDefaultWording(t *testing.T) {
	t.Setenv("TARSC_LANG", "en")
	tmpDir := t.TempDir()
	badPath := filepath.Join(tmpDir, "bad_unsigned.tars")
	if err := os.WriteFile(badPath, []byte(`module BadNs {
    struct S {
        0 optional unsigned int count = -1;
    };
};`), 0644); err != nil {
		t.Fatal(err)
	}

	cli := NewCLI()
	var stdout, stderr bytes.Buffer
	cli.SetStdout(&stdout)
	cli.SetStderr(&stderr)

	code := cli.Run([]string{"--no-color", "--go_out=" + filepath.Join(tmpDir, "out"), badPath})
	if code == 0 {
		t.Fatalf("expected non-zero exit code for negative default on unsigned int")
	}
	errText := stderr.String()
	if !strings.Contains(errText, `negative default value "-1" for unsigned `) {
		t.Errorf("expected 'negative default value \"-1\" for unsigned ...' in stderr, got:\n%s", errText)
	}
	if strings.Contains(errText, "unsigned unsigned") {
		t.Errorf("found duplicate 'unsigned unsigned' wording in stderr:\n%s", errText)
	}
}

func TestToolVersionBanners(t *testing.T) {
	var want bytes.Buffer
	if err := NewCLI().WriteVersion(&want); err != nil {
		t.Fatal(err)
	}
	for name := range legacyTools {
		args, err := compatArgs(name, []string{"--version"})
		if err != nil {
			t.Fatal(err)
		}
		var got bytes.Buffer
		cli := NewCLI()
		cli.SetStdout(&got)
		if cli.Run(args) != 0 || got.String() != want.String() {
			t.Errorf("%s --version: %q", name, got.String())
		}
	}
	for name, run := range map[string]func([]string, io.Writer, i18n.Language) error{"tars2case": generateCases, "tarsmerge": merge} {
		var got bytes.Buffer
		if err := run([]string{"--version"}, &got, i18n.Detect()); err != nil || got.String() != want.String() {
			t.Errorf("%s --version: %q, %v", name, got.String(), err)
		}
	}
}
