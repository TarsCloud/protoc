package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
	if len(langs) != 11 {
		t.Fatalf("expected 11 built-in languages, got %d: %v", len(langs), langs)
	}

	args := []string{
		"--no-color",
		"-I", tmpDir,
		"--go_opt=module=example.com/gen",
		"--java_opt=package_prefix=com.example.",
	}
	outBase := filepath.Join(tmpDir, "out")
	for _, lang := range langs {
		args = append(args, "--"+lang+"_out="+filepath.Join(outBase, lang))
	}
	args = append(args, commonPath, svcPath)

	if code := cli.Run(args); code != 0 {
		t.Fatalf("CLI failed across 11 languages (code=%d):\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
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
}
