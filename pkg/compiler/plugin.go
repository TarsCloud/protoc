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

package compiler

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/TarsCloud/protoc/internal/i18n"
)

// PluginPrefix is the executable naming convention for auto-discovered external plugins
// in PATH, mirroring protoc's `protoc-gen-<name>`.
const PluginPrefix = "tarsc-gen-"

// PluginCompilerVersion reports the tarsc version to external plugins.
type PluginCompilerVersion struct {
	Major  int    `json:"major"`
	Minor  int    `json:"minor"`
	Patch  int    `json:"patch"`
	Suffix string `json:"suffix,omitempty"`
}

// ParseCompilerVersion parses a semver-style version string like "2.0.0-beta" into PluginCompilerVersion.
func ParseCompilerVersion(version string) *PluginCompilerVersion {
	v := &PluginCompilerVersion{}
	s := strings.TrimPrefix(strings.TrimSpace(version), "v")
	if dash := strings.IndexByte(s, '-'); dash >= 0 {
		v.Suffix = s[dash+1:]
		s = s[:dash]
	}
	parts := strings.Split(s, ".")
	if len(parts) > 0 {
		v.Major, _ = strconv.Atoi(parts[0])
	}
	if len(parts) > 1 {
		v.Minor, _ = strconv.Atoi(parts[1])
	}
	if len(parts) > 2 {
		v.Patch, _ = strconv.Atoi(parts[2])
	}
	return v
}

// CodeGeneratorRequest is serialized as JSON onto a plugin subprocess's stdin,
// mirroring google::protobuf::compiler::CodeGeneratorRequest.
type CodeGeneratorRequest struct {
	FileToGenerate  []string               `json:"file_to_generate"`
	Parameter       string                 `json:"parameter,omitempty"`
	TarsFile        []*FileDescriptorData  `json:"tars_file"`
	CompilerVersion *PluginCompilerVersion `json:"compiler_version,omitempty"`
}

// CodeGeneratorResponseFile represents a single generated file or insertion-point patch
// returned by an external plugin.
type CodeGeneratorResponseFile struct {
	Name           string `json:"name"`
	InsertionPoint string `json:"insertion_point,omitempty"`
	Content        string `json:"content"`
}

// CodeGeneratorResponse is read as JSON from a plugin subprocess's stdout,
// mirroring google::protobuf::compiler::CodeGeneratorResponse.
type CodeGeneratorResponse struct {
	Error             string                       `json:"error,omitempty"`
	SupportedFeatures uint64                       `json:"supported_features,omitempty"`
	File              []*CodeGeneratorResponseFile `json:"file,omitempty"`
}

// LookupPlugin resolves the executable path for an external generator plugin named `lang`.
// Explicit `--plugin` mappings take precedence over `tarsc-gen-<lang>` in PATH.
func LookupPlugin(lang string, explicitPlugins map[string]string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(lang))
	if explicitPlugins != nil {
		if p, ok := explicitPlugins[key]; ok && p != "" {
			return p, nil
		}
		if p, ok := explicitPlugins[PluginPrefix+key]; ok && p != "" {
			return p, nil
		}
	}
	binName := PluginPrefix + key
	resolved, err := exec.LookPath(binName)
	if err != nil {
		return "", i18n.Errorf("plugin %q not found in PATH (or via --plugin=%s=<path>): %w", "未在 PATH 中找到插件 %q（可通过 --plugin=%s=<path> 指定）: %w", binName, key, err)
	}
	return resolved, nil
}

// ParsePluginFlag parses `--plugin=name=path`, `--plugin=tarsc-gen-name=path`,
// or `--plugin=/path/to/tarsc-gen-name` into canonical plugin name and executable path.
func ParsePluginFlag(spec string) (name string, execPath string, err error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return "", "", i18n.Errorf("empty --plugin specification", "--plugin 参数为空")
	}
	if eq := strings.IndexByte(spec, '='); eq >= 0 {
		rawName := strings.TrimSpace(spec[:eq])
		execPath = strings.TrimSpace(spec[eq+1:])
		if rawName == "" || execPath == "" {
			return "", "", i18n.Errorf("invalid --plugin specification %q (expected name=path)", "--plugin 参数 %q 无效（应为 name=path）", spec)
		}
		name = strings.ToLower(strings.TrimPrefix(rawName, PluginPrefix))
		return name, execPath, nil
	}

	// Infer name from executable basename `tarsc-gen-<name>[.exe]`
	execPath = spec
	base := filepath.Base(execPath)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	lower := strings.ToLower(base)
	if !strings.HasPrefix(lower, PluginPrefix) || len(lower) <= len(PluginPrefix) {
		return "", "", i18n.Errorf("cannot infer plugin name from %q; use --plugin=<name>=<path>", "无法从 %q 推断插件名，请使用 --plugin=<name>=<path>", spec)
	}
	name = strings.TrimPrefix(lower, PluginPrefix)
	return name, execPath, nil
}

// RunPlugin executes an external plugin binary using deadlock-free piped stdin/stdout
// (Go's os/exec pumps stdin, stdout, and stderr concurrently in separate goroutines).
func RunPlugin(pluginPath string, req *CodeGeneratorRequest) (*CodeGeneratorResponse, error) {
	if pluginPath == "" {
		return nil, i18n.Errorf("empty plugin executable path", "插件可执行文件路径为空")
	}
	if req == nil {
		return nil, i18n.Errorf("nil CodeGeneratorRequest", "CodeGeneratorRequest 为空")
	}

	reqBytes, err := json.Marshal(req)
	if err != nil {
		return nil, i18n.Errorf("marshal CodeGeneratorRequest: %w", "序列化 CodeGeneratorRequest 失败: %w", err)
	}

	cmd := exec.Command(pluginPath)
	cmd.Stdin = bytes.NewReader(reqBytes)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg != "" {
			return nil, i18n.Errorf("plugin %q failed: %w\n%s", "插件 %q 执行失败: %w\\n%s", pluginPath, err, errMsg)
		}
		return nil, i18n.Errorf("plugin %q failed: %w", "插件 %q 执行失败: %w", pluginPath, err)
	}

	if stdout.Len() == 0 {
		return nil, i18n.Errorf("plugin %q returned empty stdout", "插件 %q 的标准输出为空", pluginPath)
	}

	var resp CodeGeneratorResponse
	if err := json.Unmarshal(stdout.Bytes(), &resp); err != nil {
		return nil, i18n.Errorf("plugin %q returned invalid JSON response: %w", "插件 %q 返回了无效的 JSON 响应: %w", pluginPath, err)
	}
	if resp.Error != "" {
		return &resp, i18n.Errorf("plugin %q reported error: %s", "插件 %q 报错: %s", pluginPath, resp.Error)
	}
	return &resp, nil
}

// ApplyPluginResponse writes all files and insertion-point patches from a plugin's
// CodeGeneratorResponse into ctx (regular files first, then insertion points).
func ApplyPluginResponse(ctx *GeneratorContext, resp *CodeGeneratorResponse) error {
	if resp == nil {
		return nil
	}
	var insertions []*CodeGeneratorResponseFile
	for _, f := range resp.File {
		if f == nil {
			continue
		}
		if f.InsertionPoint != "" {
			insertions = append(insertions, f)
			continue
		}
		if err := ctx.WriteFile(f.Name, []byte(f.Content)); err != nil {
			return err
		}
	}
	for _, ins := range insertions {
		if err := ctx.Insert(ins.Name, ins.InsertionPoint, []byte(ins.Content)); err != nil {
			return err
		}
	}
	return nil
}
