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
	"os"

	"github.com/TarsCloud/TarsCpp/tools/tarsc-go/pkg/compiler"
	"github.com/TarsCloud/TarsCpp/tools/tarsc-go/pkg/generator/cpp"
	"github.com/TarsCloud/TarsCpp/tools/tarsc-go/pkg/generator/csharp"
	"github.com/TarsCloud/TarsCpp/tools/tarsc-go/pkg/generator/golang"
	"github.com/TarsCloud/TarsCpp/tools/tarsc-go/pkg/generator/java"
	"github.com/TarsCloud/TarsCpp/tools/tarsc-go/pkg/generator/node"
	"github.com/TarsCloud/TarsCpp/tools/tarsc-go/pkg/generator/objc"
	"github.com/TarsCloud/TarsCpp/tools/tarsc-go/pkg/generator/php"
	"github.com/TarsCloud/TarsCpp/tools/tarsc-go/pkg/generator/python"
	"github.com/TarsCloud/TarsCpp/tools/tarsc-go/pkg/generator/rust"
	"github.com/TarsCloud/TarsCpp/tools/tarsc-go/pkg/generator/swift"
	"github.com/TarsCloud/TarsCpp/tools/tarsc-go/pkg/generator/typescript"
	// Ready for post-merge integration with @kotlin-gen:
	// "github.com/TarsCloud/TarsCpp/tools/tarsc-go/pkg/generator/kotlin"
)

const (
	VERSION   = "2.0.0"
	BuildDate = "2026-04"
)

// NewCLI constructs the CommandLineInterface with all built-in language generators registered,
// mirroring Google Protobuf's google::protobuf::compiler::ProtobufMain.
func NewCLI() *compiler.CommandLineInterface {
	cli := compiler.NewCommandLineInterface(VERSION, BuildDate)

	cli.RegisterGenerator(golang.NewCodeGenerator())
	cli.RegisterGenerator(java.NewCodeGenerator())
	cli.RegisterGenerator(cpp.NewCodeGenerator())
	cli.RegisterGenerator(python.NewCodeGenerator())
	cli.RegisterGenerator(typescript.NewCodeGenerator())
	cli.RegisterGenerator(swift.NewCodeGenerator())
	cli.RegisterGenerator(rust.NewCodeGenerator())
	cli.RegisterGenerator(csharp.NewCodeGenerator())
	cli.RegisterGenerator(node.NewCodeGenerator())
	cli.RegisterGenerator(php.NewCodeGenerator())
	cli.RegisterGenerator(objc.NewCodeGenerator())
	// Ready for post-merge integration with @kotlin-gen:
	// cli.RegisterGenerator(newKotlinCodeGenerator())

	return cli
}

func main() {
	os.Exit(NewCLI().Run(os.Args[1:]))
}
