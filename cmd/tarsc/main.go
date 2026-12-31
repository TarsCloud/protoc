/**
 * Tencent is pleased to support the open source community by making Tars available.
 *
 * Copyright (C) 2016THL A29 Limited, a Tencent company. All rights reserved.
 *
 * Licensed under the BSD 3-Clause License (the "License"); you may not use this file except
 * in compliance with the License. You may obtain a copy of the License at
 *
 * https://opensource.org/licenses/BSD-3-Clause
 */

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/TarsCloud/protoc/internal/distribution"
	"github.com/TarsCloud/protoc/internal/i18n"
	"github.com/TarsCloud/protoc/pkg/compiler"
	"github.com/TarsCloud/protoc/pkg/generator/c"
	"github.com/TarsCloud/protoc/pkg/generator/cpp"
	"github.com/TarsCloud/protoc/pkg/generator/csharp"
	"github.com/TarsCloud/protoc/pkg/generator/golang"
	"github.com/TarsCloud/protoc/pkg/generator/java"
	"github.com/TarsCloud/protoc/pkg/generator/kotlin"
	"github.com/TarsCloud/protoc/pkg/generator/node"
	"github.com/TarsCloud/protoc/pkg/generator/objc"
	"github.com/TarsCloud/protoc/pkg/generator/php"
	"github.com/TarsCloud/protoc/pkg/generator/python"
	"github.com/TarsCloud/protoc/pkg/generator/rust"
	"github.com/TarsCloud/protoc/pkg/generator/swift"
	"github.com/TarsCloud/protoc/pkg/generator/typescript"
)

var (
	Version   = "2.0.0-dev"
	Commit    = "unknown"
	BuildDate = "unknown"
)

// NewCLI constructs the CommandLineInterface with all built-in language generators registered,
// mirroring Google Protobuf's google::protobuf::compiler::ProtobufMain.
func NewCLI() *compiler.CommandLineInterface {
	cli := compiler.NewCommandLineInterface(Version, BuildDate+" ("+Commit+")")

	cli.RegisterGenerator(golang.NewCodeGenerator())
	cli.RegisterGenerator(java.NewCodeGenerator())
	cli.RegisterGenerator(java.NewAndroidCodeGenerator())
	cli.RegisterGenerator(c.NewCodeGenerator())
	cli.RegisterGenerator(cpp.NewCodeGenerator())
	cli.RegisterGenerator(python.NewCodeGenerator())
	cli.RegisterGenerator(typescript.NewCodeGenerator())
	cli.RegisterGenerator(swift.NewCodeGenerator())
	cli.RegisterGenerator(rust.NewCodeGenerator())
	cli.RegisterGenerator(csharp.NewCodeGenerator())
	cli.RegisterGenerator(node.NewCodeGenerator())
	cli.RegisterGenerator(php.NewCodeGenerator())
	cli.RegisterGenerator(objc.NewCodeGenerator())
	cli.RegisterGenerator(kotlin.NewCodeGenerator())

	return cli
}

func main() {
	name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	lang, toolArgs, err := i18n.Detect().Extract(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "tarsc:", err)
		os.Exit(1)
	}
	tools := map[string]func([]string, io.Writer, i18n.Language) error{"tarsmerge": merge, "tars2case": generateCases}
	if tools[name] == nil && legacyTools[name] == "" && len(toolArgs) > 0 {
		switch toolArgs[0] {
		case "case", "--compat=tars2case":
			name, toolArgs = "tars2case", toolArgs[1:]
		case "merge", "--compat=tarsmerge":
			name, toolArgs = "tarsmerge", toolArgs[1:]
		}
	}
	if run := tools[name]; run != nil {
		if err := run(toolArgs, os.Stdout, lang); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", name, lang.Error(err))
			os.Exit(1)
		}
		return
	}
	if len(toolArgs) > 0 && legacyTools[name] == "" {
		switch toolArgs[0] {
		case "resolve", "install", "uninstall", "bundle", "share", "list", "use", "rollback", "upgrade", "check-update", "update-lock":
			if err := distribution.CommandIn(lang, toolArgs[0], toolArgs[1:], Version); err != nil {
				fmt.Fprintln(os.Stderr, "tarsc:", lang.Error(err))
				os.Exit(1)
			}
			return
		}
	}
	args, err := compatArgs(name, toolArgs)
	if err != nil {
		fmt.Fprintln(os.Stderr, lang.Error(err))
		os.Exit(1)
	}
	// Preserve a bare invocation instead of turning it into a language-only command.
	if len(os.Args) > 1 {
		args = append([]string{"--lang=" + string(lang)}, args...)
	}
	os.Exit(NewCLI().Run(args))
}
