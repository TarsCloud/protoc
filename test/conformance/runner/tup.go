package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// These compatibility targets generate codecs only. Link the actual TUP SDK.
func buildTup(tmp, workspace, lang string) ([]string, error) {
	root := os.Getenv("TARSTUP_DIR")
	if root == "" {
		root = filepath.Join(workspace, "tup")
	}
	dir := filepath.Join(tmp, lang)
	bin := filepath.Join(tmp, "adapter-"+lang)
	compiler := "cc"
	var flags, patterns, run []string
	switch lang {
	case "c":
		if cc := os.Getenv("CC"); cc != "" {
			compiler = cc
		}
		sdk := filepath.Join(root, "tup-c")
		flags = []string{"-std=c99", "-fsigned-char", "-I" + sdk, "-I" + dir, filepath.Join(sdk, "Tars_c.c"), base + "adapters/codec.c", "-o", bin}
		patterns = []string{filepath.Join(dir, "*.c")}
		run = []string{bin}
	case "objc":
		compiler = "clang"
		sdk := filepath.Join(root, "tup-oc/tup/tup/Serializable")
		flags = []string{"-framework", "Foundation", "-I" + sdk, "-I" + dir, base + "adapters/objc.m", "-o", bin}
		patterns = []string{filepath.Join(sdk, "Tars*.m"), filepath.Join(dir, "*.m")}
		run = []string{bin}
	case "csharp":
		compiler = "csc"
		if exe := os.Getenv("CSC_EXE"); exe != "" {
			compiler = "mono"
			flags = append(flags, exe)
		}
		bin += ".exe"
		flags = append(flags, "-nologo", "-out:"+bin, base+"adapters/CodecProbe.cs")
		patterns = []string{filepath.Join(dir, "Com/QQ/Conformance/*.cs"), filepath.Join(root, "tup-csharp/tars/*.cs"), filepath.Join(root, "tup-csharp/util/*.cs")}
		run = []string{"mono", bin}
	}
	for _, pattern := range patterns {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			return nil, fmt.Errorf("no sources matching %s", pattern)
		}
		flags = append(flags, files...)
	}
	if _, err := command(".", 2*time.Minute, compiler, flags...); err != nil {
		return nil, err
	}
	return run, nil
}

func buildSwift(tmp, workspace string) ([]string, error) {
	root := os.Getenv("TARSTUP_DIR")
	if root == "" {
		root = filepath.Join(workspace, "tup")
	}
	source := filepath.Join(root, "tup-swift/Sources/TarsKit/Streams.swift")
	obj := filepath.Join(tmp, "TarsKit.o")
	if _, err := command(".", 2*time.Minute, "swiftc", "-parse-as-library", "-emit-module", "-emit-object", "-module-name", "TarsKit", source, "-o", obj); err != nil {
		return nil, err
	}
	files, err := filepath.Glob(filepath.Join(tmp, "swift/Conformance/*.swift"))
	if err != nil || len(files) == 0 {
		return nil, fmt.Errorf("no Swift bindings in %s", tmp)
	}
	bin := filepath.Join(tmp, "adapter-swift")
	args := []string{"-I", tmp, obj, base + "adapters/main.swift", "-o", bin}
	if _, err := command(".", 2*time.Minute, "swiftc", append(args, files...)...); err != nil {
		return nil, err
	}
	return []string{bin}, nil
}
