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

package kotlin

import (
	"github.com/TarsCloud/protoc/internal/i18n"
	"github.com/TarsCloud/protoc/internal/jvm"
	"github.com/TarsCloud/protoc/pkg/compiler"
)

// NewCodeGenerator returns a compiler.CodeGenerator for Kotlin (TarsJava 2.0 JVM interop).
// Supports options: package_prefix, package, mode (all|client|servant), coroutines (true|false).
func NewCodeGenerator() compiler.CodeGenerator {
	return &compiler.FuncGenerator{
		LangName:        "kotlin",
		LangAliases:     []string{"kt"},
		LangDescription: "Kotlin 代码 (data class/Prx/PrxProxy/Coroutines/Servant)",
		LangFileExt:     ".kt",
		Features:        compiler.FeatureDescriptorPool,
		GenerateFunc: func(req *compiler.GenerateRequest, ctx *compiler.GeneratorContext) error {
			if req == nil {
				return i18n.Errorf("kotlin generator: nil generate request", "Kotlin 生成器的生成请求为空")
			}
			gen := NewGenerator("")
			if err := gen.ApplyOptions(req.Options); err != nil {
				return err
			}
			doc, constants, err := jvm.Prepare(req)
			gen.constants = constants
			if err != nil {
				return err
			}
			files, err := gen.GenerateFiles(doc, req.BaseName)
			if err != nil {
				return err
			}
			return compiler.WriteFileMap(ctx, files)
		},
	}
}
