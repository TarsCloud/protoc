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
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"unicode"

	"github.com/TarsCloud/protoc/internal/i18n"
	"github.com/TarsCloud/protoc/internal/output"
	"github.com/TarsCloud/protoc/pkg/ast"
	"github.com/TarsCloud/protoc/pkg/parser"
)

// CommandLineInterface mirrors google::protobuf::compiler::CommandLineInterface.
// It registers built-in CodeGenerators, discovers external `tarsc-gen-<name>` plugins,
// expands `@argfile` response files, parses both protoc-style flags and legacy tarsc
// flags, runs Importer + DescriptorPool semantic validation, executes generators/plugins
// into GeneratorContexts, and handles DescriptorSet I/O, dependency files, and diagnostics.
type CommandLineInterface struct {
	lang      i18n.Language
	version   string
	buildDate string

	generators   []CodeGenerator
	genByName    map[string]CodeGenerator
	aliasToCanon map[string]string

	stdout io.Writer
	stderr io.Writer

	colorReset  string
	colorRed    string
	colorGreen  string
	colorYellow string
	colorBlue   string
	colorCyan   string
	colorBold   string
}

// NewCommandLineInterface constructs a CommandLineInterface with default stdio streams.
func NewCommandLineInterface(version, buildDate string) *CommandLineInterface {
	cli := &CommandLineInterface{
		lang:         i18n.Detect(),
		version:      version,
		buildDate:    buildDate,
		genByName:    make(map[string]CodeGenerator),
		aliasToCanon: make(map[string]string),
		stdout:       os.Stdout,
		stderr:       os.Stderr,
		colorReset:   "\033[0m",
		colorRed:     "\033[31m",
		colorGreen:   "\033[32m",
		colorYellow:  "\033[33m",
		colorBlue:    "\033[34m",
		colorCyan:    "\033[36m",
		colorBold:    "\033[1m",
	}
	if os.Getenv("NO_COLOR") != "" {
		cli.disableColors()
	}
	return cli
}

// SetStdout overrides the stdout writer (useful for testing).
func (c *CommandLineInterface) SetStdout(w io.Writer) {
	if w != nil {
		c.stdout = w
	}
}

// SetStderr overrides the stderr writer (useful for testing).
func (c *CommandLineInterface) SetStderr(w io.Writer) {
	if w != nil {
		c.stderr = w
	}
}

// RegisterGenerator registers a CodeGenerator under its canonical Name() and all Aliases().
func (c *CommandLineInterface) RegisterGenerator(gen CodeGenerator) {
	if gen == nil {
		return
	}
	canon := strings.ToLower(strings.TrimSpace(gen.Name()))
	if canon == "" {
		return
	}
	if _, exists := c.genByName[canon]; !exists {
		c.generators = append(c.generators, gen)
	}
	c.genByName[canon] = gen
	c.aliasToCanon[canon] = canon
	for _, alias := range gen.Aliases() {
		a := strings.ToLower(strings.TrimSpace(alias))
		if a != "" {
			c.aliasToCanon[a] = canon
		}
	}
}

func (c *CommandLineInterface) canonicalLang(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	if canon, ok := c.aliasToCanon[lower]; ok {
		return canon
	}
	return lower
}

type outputDirective struct {
	lang   string
	opts   string
	target string
}

type parsedCLIOptions struct {
	outputs           []outputDirective
	langOpts          map[string][]string
	includePaths      []string
	plugins           map[string]string
	inputFiles        []string
	descriptorSetOut  string
	descriptorSetIn   []string
	argFiles          []string
	includeImports    bool
	includeSourceInfo bool
	dependencyOut     string
	manifestOut       string
	fatalWarnings     bool
	printFreeTags     bool
	allowPathEscape   bool
	verbose           bool
	noColor           bool
	showHelp          bool
	showVersion       bool
	showLangs         bool
	legacyJavaPrefix  string
	legacyJavaPackage string
	legacyJavaMode    string
	legacyJavaServant bool
}

// Run executes the CLI against args (excluding argv[0]) and returns the process exit code.
func (cli *CommandLineInterface) Run(args []string) int {
	// Language and color overrides belong to this invocation only.
	c := *cli
	if len(args) == 0 {
		c.printUsage()
		return 0
	}
	lang, args, err := c.lang.Extract(args)
	c.lang = lang
	if err != nil {
		c.printError("%v", err)
		return 1
	}
	var paths []string
	expanded, err := expandArgFilesRec(args, nil, &paths)
	if err != nil {
		c.printError("%v", err)
		return 1
	}

	lang, expanded, err = c.lang.Extract(expanded)
	c.lang = lang
	if err != nil {
		c.printError("%v", err)
		return 1
	}
	opts, err := c.parseArgs(expanded)
	if err != nil {
		c.printError("%v", err)
		return 1
	}

	opts.argFiles = paths
	if opts.noColor {
		c.disableColors()
	}

	if opts.showHelp {
		c.printUsage()
		return 0
	}
	if opts.showVersion {
		if err := c.WriteVersion(c.stdout); err != nil {
			c.printError("%v", err)
			return 1
		}
		return 0
	}
	if opts.showLangs {
		c.printLanguages()
		return 0
	}

	// Merge legacy Java flags into java generator options.
	c.applyLegacyJavaFlags(opts)

	if len(opts.inputFiles) == 0 && len(opts.descriptorSetIn) == 0 {
		c.printError("%s", c.lang.Text("No input files specified", "未指定输入文件"))
		fmt.Fprintln(c.stderr)
		fmt.Fprintln(c.stderr, c.lang.Text("Usage: tarsc [--<lang>_out=[opts:]<dir> | -o <lang>:<dir>] <file.tars>...", "用法: tarsc [--<lang>_out=[opts:]<目录> | -o <语言>:<目录>] <tars文件>..."))
		fmt.Fprintln(c.stderr, c.lang.Text("Run 'tarsc --help' for details", "运行 'tarsc --help' 查看详细帮助"))
		return 1
	}

	hasAction := len(opts.outputs) > 0 || opts.descriptorSetOut != "" || opts.printFreeTags
	if !hasAction {
		c.printError("%s", c.lang.Text("No output language or action specified", "未指定输出语言或操作"))
		fmt.Fprintln(c.stderr)
		fmt.Fprintln(c.stderr, c.lang.Text("Use --<lang>_out=<dir> or -o <lang>:<dir> to select an output, for example:", "请使用 --<lang>_out=<目录> 或 -o <语言>:<目录> 指定输出，例如:"))
		fmt.Fprintln(c.stderr, "  tarsc --go_out=./output message.tars")
		fmt.Fprintln(c.stderr, "  tarsc -o go:./output message.tars")
		fmt.Fprintln(c.stderr)
		fmt.Fprintln(c.stderr, c.lang.Text("Run 'tarsc --list-langs' for supported languages", "运行 'tarsc --list-langs' 查看支持的语言列表"))
		return 1
	}

	for lang := range opts.langOpts {
		selected := false
		for _, out := range opts.outputs {
			if out.lang == lang {
				selected = true
				break
			}
		}
		if !selected {
			c.printError("%v", c.lang.Error(i18n.Errorf("--%s_opt requires a matching output", "--%s_opt 需要指定对应的输出", lang)))
			return 1
		}
	}
	// Validate each requested output language resolves either to a built-in generator or a plugin.
	resolvedPluginPaths := make(map[string]string)
	for _, out := range opts.outputs {
		if _, ok := c.genByName[out.lang]; ok {
			continue
		}
		pluginPath, lookErr := LookupPlugin(out.lang, opts.plugins)
		if lookErr != nil {
			suggestion := c.suggestLanguage(out.lang)
			msg := fmt.Sprintf(c.lang.Text("Unsupported language or missing plugin: '%s'", "不支持的语言或未找到插件: '%s'"), out.lang)
			if suggestion != "" {
				msg += fmt.Sprintf(c.lang.Text("\n  Did you mean %s?", "\n  您是否想使用: %s?"), suggestion)
			}
			msg += c.lang.Text("\n  Run 'tarsc --list-langs' for built-ins, or install tarsc-gen-", "\n  运行 'tarsc --list-langs' 查看内置语言，或安装 tarsc-gen-") + out.lang + c.lang.Text(" or use --plugin=", " / 使用 --plugin=") + out.lang + "=<path>"
			c.printError("%s", msg)
			return 1
		}
		resolvedPluginPaths[out.lang] = pluginPath
	}

	// Load inputs either from --descriptor_set_in or via DiskSourceTree + Importer.
	collector := parser.NewListErrorCollector()
	sink := parser.WithLanguage(collector, string(c.lang))
	var pool *DescriptorPool
	var primaryFiles []*FileDescriptor
	var loadErr error

	if len(opts.descriptorSetIn) > 0 {
		pool, primaryFiles, loadErr = c.loadFromDescriptorSets(opts.descriptorSetIn, opts.inputFiles, sink)
	} else {
		// All outputs share one descriptor pool. Different legacy lookup
		// orders could otherwise silently select the wrong IDL.
		var localDir string
		var priority bool
		for i, out := range opts.outputs {
			r := GenerateRequest{Options: ParseGeneratorOptions(c.combinedParam(out.lang, out.opts, opts.langOpts))}
			dir := ""
			first := out.lang == "cpp" && r.BoolOption("currentPriority", false)
			if first {
				dir = "."
			}
			if (out.lang == "node" || out.lang == "typescript") && r.BoolOption("relative", false) {
				dir = r.Option("base", ".")
			}
			if i > 0 && (dir != localDir || first != priority) {
				c.printError("%s", c.lang.Text("Conflicting include lookup modes", "各输出的 IDL 搜索顺序冲突"))
				return 1
			}
			localDir, priority = dir, first
		}
		if localDir != "" {
			for i, file := range opts.inputFiles {
				name := filepath.Join(localDir, filepath.Base(file))
				if _, err := os.Stat(file); priority || os.IsNotExist(err) {
					if st, e := os.Stat(name); e == nil && !st.IsDir() {
						opts.inputFiles[i] = name
					}
				}
			}
		}
		pool, primaryFiles, loadErr = c.loadFromSourceFiles(opts.inputFiles, opts.includePaths, sink, localDir, priority)
	}

	// Print warnings to stderr.
	for _, w := range collector.Warnings() {
		c.printWarning("%s", w.String())
	}

	if loadErr != nil {
		c.printError("%v", loadErr)
		return 1
	}
	if err := collector.ErrWithFatalWarnings(opts.fatalWarnings); err != nil {
		c.printError("%v", err)
		return 1
	}

	// A positional input, response file and glob may select the same descriptor.
	seenInputs := make(map[*FileDescriptor]bool)
	unique := primaryFiles[:0]
	for _, fd := range primaryFiles {
		if !seenInputs[fd] {
			unique = append(unique, fd)
			seenInputs[fd] = true
		}
	}
	primaryFiles = unique
	if opts.verbose {
		c.printInfo(c.lang.Text("Tars IDL Compiler v%s", "Tars IDL 编译器 v%s"), c.version)
		c.printInfo(c.lang.Text("Input files: %d", "输入文件: %d 个"), len(primaryFiles))
		if len(opts.outputs) > 0 {
			c.printInfo(c.lang.Text("Output targets: %d", "目标输出: %d 项"), len(opts.outputs))
		}
		fmt.Fprintln(c.stdout)
	}

	// Handle --print_free_tags
	if opts.printFreeTags {
		fmt.Fprint(c.stdout, FormatFreeTags(primaryFiles))
	}

	// Execute all built-in generators and external plugins into GeneratorContexts keyed by output target.
	// Sharing a GeneratorContext per target allows later generators/plugins to use insertion points
	// targeting files emitted by earlier generators into the same directory/archive.
	contextsByTarget := make(map[string]*GeneratorContext)
	var targetOrder []string
	getContext := func(target string) *GeneratorContext {
		key := filepath.Clean(target)
		if ctx, ok := contextsByTarget[key]; ok {
			return ctx
		}
		ctx := NewGeneratorContext(opts.allowPathEscape)
		contextsByTarget[key] = ctx
		targetOrder = append(targetOrder, target)
		return ctx
	}

	var allGeneratedOutputs []string

	for _, out := range opts.outputs {
		ctx := getContext(out.target)
		rawParam := c.combinedParam(out.lang, out.opts, opts.langOpts)
		parsedOpts := ParseGeneratorOptions(rawParam)

		if gen, ok := c.genByName[out.lang]; ok {
			if rawParam != "" {
				for _, part := range strings.Split(rawParam, ",") {
					key, _, _ := strings.Cut(part, "=")
					if strings.TrimSpace(key) == "" {
						c.printError(c.lang.Text("Empty option name for %s", "%s 的选项名称为空"), out.lang)
						return 1
					}
				}
			}
			beforeCount := ctx.FileCount()
			for _, fd := range primaryFiles {
				baseName := strings.TrimSuffix(filepath.Base(fd.Name), filepath.Ext(fd.Name))
				if opts.verbose {
					st := collectDocStats(fd.Document)
					c.printStep(c.lang.Text("Processing file: %s", "处理文件: %s"), fd.Name)
					c.printDetail(c.lang.Text("Found %d structs, %d enums, %d constants, %d interfaces", "发现: %d 个 struct, %d 个 enum, %d 个 const, %d 个 interface"),
						st.structs, st.enums, st.consts, st.interfaces)
				}
				req := &GenerateRequest{
					OutputTarget: out.target,
					Language:     gen.Name(),
					PrimaryFiles: primaryFiles,
					FileName:     fd.Name,
					BaseName:     baseName,
					Document:     fd.Document,
					File:         fd,
					Pool:         pool,
					Parameter:    rawParam,
					Options:      parsedOpts,
				}
				if err := gen.Generate(req, ctx); err != nil {
					c.printError(c.lang.Text("Failed to generate %s code (%s): %v", "生成 %s 代码失败 (%s): %v"), gen.Name(), fd.Name, err)
					return 1
				}
			}
			added := ctx.FileCount() - beforeCount
			if added <= 0 {
				added = ctx.FileCount()
			}
			absTarget, _ := filepath.Abs(out.target)
			c.printGenerated(c.lang.Text("  → %s: %s (files: %d)", "  → %s: %s (%d 个文件)"), gen.Name(), absTarget, added)
		} else {
			pluginPath := resolvedPluginPaths[out.lang]
			ds := pool.BuildFileDescriptorSet(primaryFiles, true, true)
			fileNames := make([]string, 0, len(primaryFiles))
			for _, fd := range primaryFiles {
				fileNames = append(fileNames, fd.Name)
			}
			pluginReq := &CodeGeneratorRequest{
				FileToGenerate:  fileNames,
				Parameter:       rawParam,
				TarsFile:        ds.Files,
				CompilerVersion: ParseCompilerVersion(c.version),
			}
			resp, err := RunPlugin(pluginPath, pluginReq)
			if err != nil {
				c.printError(c.lang.Text("Failed to run plugin %s: %v", "执行插件 %s 失败: %v"), out.lang, err)
				return 1
			}
			if err := ApplyPluginResponse(ctx, resp); err != nil {
				c.printError(c.lang.Text("Failed to apply output of plugin %s: %v", "应用插件 %s 输出失败: %v"), out.lang, err)
				return 1
			}
			absTarget, _ := filepath.Abs(out.target)
			c.printGenerated(c.lang.Text("  → plugin:%s: %s (files: %d)", "  → plugin:%s: %s (%d 个文件)"), out.lang, absTarget, len(resp.File))
		}
	}

	// Plan all destinations before writing any output.
	totalGenerated := 0
	for _, target := range targetOrder {
		ctx := contextsByTarget[filepath.Clean(target)]
		totalGenerated += ctx.FileCount()
		lower := strings.ToLower(target)
		if strings.HasSuffix(lower, ".zip") || strings.HasSuffix(lower, ".jar") {
			allGeneratedOutputs = append(allGeneratedOutputs, target)
		} else {
			for _, rel := range ctx.FileList() {
				allGeneratedOutputs = append(allGeneratedOutputs, filepath.Join(target, filepath.FromSlash(rel)))
			}
		}
	}

	if err := validateDestinations(opts, primaryFiles, allGeneratedOutputs); err != nil {
		c.printError("%v", err)
		return 1
	}
	// Validate the entire Make rule before publishing even the first output.
	var dependencyData []byte
	if opts.dependencyOut != "" {
		targets := append([]string(nil), allGeneratedOutputs...)
		if opts.descriptorSetOut != "" {
			targets = append(targets, opts.descriptorSetOut)
		}
		data, err := dependencyRule(targets, buildInputs(opts, primaryFiles))
		if err != nil {
			c.printError("%v", err)
			return 1
		}
		dependencyData = data
	}
	for _, target := range targetOrder {
		if err := contextsByTarget[filepath.Clean(target)].Flush(target); err != nil {
			c.printError(c.lang.Text("Failed to write output %q: %v", "写入输出 %q 失败: %v"), target, err)
			return 1
		}
	}
	// Handle --descriptor_set_out
	if opts.descriptorSetOut != "" {
		ds := pool.BuildFileDescriptorSet(primaryFiles, opts.includeImports, opts.includeSourceInfo)
		if err := WriteDescriptorSetFile(opts.descriptorSetOut, ds); err != nil {
			c.printError(c.lang.Text("Failed to write FileDescriptorSet: %v", "写入 FileDescriptorSet 失败: %v"), err)
			return 1
		}
		if opts.verbose {
			c.printGenerated(c.lang.Text("  → DescriptorSet: %s (files: %d)", "  → 描述符集: %s (%d 个文件)"), opts.descriptorSetOut, len(ds.Files))
		}
	}

	if opts.dependencyOut != "" {
		if err := output.WriteFile(opts.dependencyOut, dependencyData); err != nil {
			c.printError(c.lang.Text("Failed to write dependencies to %q: %v", "写入依赖文件 %q 失败: %v"), opts.dependencyOut, err)
			return 1
		}
	}

	if opts.manifestOut != "" {
		files := append([]string{}, allGeneratedOutputs...)
		sort.Strings(files)
		data, err := json.MarshalIndent(struct {
			Version string   `json:"version"`
			Files   []string `json:"files"`
		}{c.version, files}, "", "  ")
		if err == nil {
			err = output.WriteFile(opts.manifestOut, append(data, '\n'))
		}
		if err != nil {
			c.printError("manifest: %v", err)
			return 1
		}
	}
	if len(opts.outputs) > 0 {
		fmt.Fprintln(c.stdout)
		c.printSuccess("%s", c.lang.Text("Code generation complete!", "代码生成完成!"))
		c.printSuccess(c.lang.Text("  Files processed: %d", "  处理文件: %d 个"), len(primaryFiles))
		c.printSuccess(c.lang.Text("  Files generated: %d", "  生成文件: %d 个"), totalGenerated)
	}
	return 0
}

func (c *CommandLineInterface) loadFromSourceFiles(
	inputFiles []string,
	rawIncludes []string,
	collector parser.ErrorCollector,
	localDir string, priority bool,
) (*DescriptorPool, []*FileDescriptor, error) {
	tree, err := InputTree(inputFiles, rawIncludes, collector)
	if err != nil {
		return nil, nil, err
	}
	im := NewImporter(tree, collector)
	im.localDir, im.priority = localDir, priority
	return im.Import(inputFiles...)
}

// InputTree shares explicit mappings and implicit input directories with merge.
func InputTree(inputFiles, rawIncludes []string, collector parser.ErrorCollector) (*parser.DiskSourceTree, error) {
	tree := parser.NewDiskSourceTree()
	seenDir := make(map[string]bool)

	addRoot := func(virtualPrefix, diskDir string) {
		diskDir = strings.TrimSpace(diskDir)
		if diskDir == "" {
			return
		}
		key := virtualPrefix + "=" + filepath.Clean(diskDir)
		if seenDir[key] {
			return
		}
		seenDir[key] = true
		tree.MapPath(virtualPrefix, diskDir)
	}

	// Map explicit -I / --tars_path / --proto_path entries first.
	for _, raw := range rawIncludes {
		if !parser.ValidSourcePath(raw) {
			return nil, i18n.Errorf("invalid include path %q", "无效的包含路径 %q", raw)
		}
		for _, part := range strings.Split(raw, ";") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			// Support protoc-style virtual=disk mapping if '=' is present.
			if eq := strings.IndexByte(part, '='); eq > 0 && eq < len(part)-1 {
				addRoot(part[:eq], part[eq+1:])
			} else {
				addRoot("", part)
			}
		}
	}

	// Also map each input file's directory so sibling #includes resolve smoothly.
	for _, inputFile := range inputFiles {
		if !parser.ValidSourcePath(inputFile) {
			return nil, i18n.Errorf("invalid source path %q", "无效的源文件路径 %q", inputFile)
		}
		if _, err := os.Stat(inputFile); os.IsNotExist(err) {
			return nil, i18n.Errorf("File not found: %s", "文件不存在: %s", inputFile)
		}
		ext := strings.ToLower(filepath.Ext(inputFile))
		if collector != nil && ext != ".tars" {
			collector.AddWarning(inputFile, 0, 0, fmt.Sprintf(i18n.Of(collector).Text("file %q does not have .tars extension", "文件 %q 的扩展名不是 .tars"), inputFile))
		}
		addRoot("", filepath.Dir(inputFile))
	}

	return tree, nil
}

func (c *CommandLineInterface) loadFromDescriptorSets(
	dsPaths []string,
	requestedFiles []string,
	collector parser.ErrorCollector,
) (*DescriptorPool, []*FileDescriptor, error) {
	merged := &FileDescriptorSet{FormatVersion: DescriptorSetFormatVersion}
	publisher := map[string]string{}
	seenName := make(map[string]*FileDescriptorData)

	for _, p := range dsPaths {
		ds, err := ReadDescriptorSetFile(p)
		if err != nil {
			return nil, nil, err
		}
		local := make(map[string]bool)
		for _, f := range ds.Files {
			if f == nil || f.Name == "" {
				return nil, nil, i18n.Errorf("invalid descriptor in %s", "%s 中存在无效的描述符", p)
			}
			prior := seenName[f.Name]
			if local[f.Name] || prior != nil && !reflect.DeepEqual(protocolDefinition(prior), protocolDefinition(f)) {
				return nil, nil, i18n.Errorf("duplicate descriptor name %q in %s", "描述符名称 %q 在 %s 中重复", f.Name, p)
			}
			local[f.Name] = true
			if prior == nil {
				publisher[f.Name] = p
				seenName[f.Name] = f
				merged.Files = append(merged.Files, f)
			}
		}
	}

	pool, allFDs, err := LoadFromDescriptorSet(merged, collector)
	if err != nil {
		return pool, allFDs, err
	}

	for _, fd := range allFDs {
		fd.descriptorPath = publisher[fd.Name]
	}
	if len(requestedFiles) == 0 {
		return pool, allFDs, nil
	}

	var selected []*FileDescriptor
	for _, reqName := range requestedFiles {
		fd, err := descriptorByName(pool.filesByName, reqName)
		if err != nil {
			return pool, nil, i18n.Errorf("ambiguous descriptor %q; specify the full virtual path", "描述符 %q 存在歧义，请指定完整虚拟路径", reqName)
		}
		if fd == nil {
			return pool, nil, i18n.Errorf("file %q not found in --descriptor_set_in", "未在 --descriptor_set_in 中找到文件 %q", reqName)
		}
		selected = append(selected, fd)
	}
	return pool, selected, nil
}

func (c *CommandLineInterface) applyLegacyJavaFlags(opts *parsedCLIOptions) {
	if opts.legacyJavaPrefix != "" {
		opts.langOpts["java"] = append(opts.langOpts["java"], "package_prefix="+opts.legacyJavaPrefix)
	}
	if opts.legacyJavaPackage != "" {
		opts.langOpts["java"] = append(opts.langOpts["java"], "package="+opts.legacyJavaPackage)
	}
	if opts.legacyJavaServant {
		opts.langOpts["java"] = append(opts.langOpts["java"], "mode=servant")
	} else if opts.legacyJavaMode != "" {
		opts.langOpts["java"] = append(opts.langOpts["java"], "mode="+opts.legacyJavaMode)
	}
}

func (c *CommandLineInterface) combinedParam(lang, inlineOpts string, langOpts map[string][]string) string {
	var parts []string
	if strings.TrimSpace(inlineOpts) != "" {
		parts = append(parts, strings.TrimSpace(inlineOpts))
	}
	for _, opt := range langOpts[lang] {
		if strings.TrimSpace(opt) != "" {
			parts = append(parts, strings.TrimSpace(opt))
		}
	}
	return strings.Join(parts, ",")
}

func (c *CommandLineInterface) parseArgs(args []string) (*parsedCLIOptions, error) {
	opts := &parsedCLIOptions{
		langOpts: make(map[string][]string),
		plugins:  make(map[string]string),
	}

	nextVal := func(i int, flagName string) (string, int, error) {
		if i+1 >= len(args) {
			return "", i, fmt.Errorf(c.lang.Text("Missing value for option %s", "选项 %s 缺少参数值"), flagName)
		}
		return args[i+1], i + 1, nil
	}

	web := false
	stopFlags := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if stopFlags {
			opts.inputFiles = append(opts.inputFiles, arg)
			continue
		}
		if arg == "--" {
			stopFlags = true
			continue
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			opts.inputFiles = append(opts.inputFiles, arg)
			continue
		}

		// Handle short flags: -I<path>, -o <val>, -v, -h
		if !strings.HasPrefix(arg, "--") {
			switch {
			case arg == "-h" || arg == "-help":
				opts.showHelp = true
			case arg == "-v":
				opts.verbose = true
			case arg == "-version":
				opts.showVersion = true
			case arg == "-list-langs":
				opts.showLangs = true
			case arg == "-no-color":
				opts.noColor = true
			case arg == "-java-servant":
				opts.legacyJavaServant = true
			case strings.HasPrefix(arg, "-java-package-prefix="):
				opts.legacyJavaPrefix = strings.TrimPrefix(arg, "-java-package-prefix=")
			case arg == "-java-package-prefix":
				v, ni, err := nextVal(i, arg)
				if err != nil {
					return nil, err
				}
				opts.legacyJavaPrefix, i = v, ni
			case strings.HasPrefix(arg, "-java-package="):
				opts.legacyJavaPackage = strings.TrimPrefix(arg, "-java-package=")
			case arg == "-java-package":
				v, ni, err := nextVal(i, arg)
				if err != nil {
					return nil, err
				}
				opts.legacyJavaPackage, i = v, ni
			case strings.HasPrefix(arg, "-java-mode="):
				opts.legacyJavaMode = strings.TrimPrefix(arg, "-java-mode=")
			case arg == "-java-mode":
				v, ni, err := nextVal(i, arg)
				if err != nil {
					return nil, err
				}
				opts.legacyJavaMode, i = v, ni
			case arg == "-o" || arg == "-out":
				v, ni, err := nextVal(i, arg)
				if err != nil {
					return nil, err
				}
				i = ni
				d, err := c.parseLegacyOutputSpec(v)
				if err != nil {
					return nil, err
				}
				opts.outputs = append(opts.outputs, d)
			case strings.HasPrefix(arg, "-o="):
				d, err := c.parseLegacyOutputSpec(strings.TrimPrefix(arg, "-o="))
				if err != nil {
					return nil, err
				}
				opts.outputs = append(opts.outputs, d)
			case strings.HasPrefix(arg, "-out="):
				d, err := c.parseLegacyOutputSpec(strings.TrimPrefix(arg, "-out="))
				if err != nil {
					return nil, err
				}
				opts.outputs = append(opts.outputs, d)
			case arg == "-I":
				v, ni, err := nextVal(i, arg)
				if err != nil {
					return nil, err
				}
				opts.includePaths = append(opts.includePaths, v)
				i = ni
			case strings.HasPrefix(arg, "-I="):
				opts.includePaths = append(opts.includePaths, strings.TrimPrefix(arg, "-I="))
			case strings.HasPrefix(arg, "-I"):
				opts.includePaths = append(opts.includePaths, strings.TrimPrefix(arg, "-I"))
			default:
				return nil, fmt.Errorf(c.lang.Text("Unknown option: %s", "未知选项: %s"), arg)
			}
			continue
		}

		// Long flags (--...)
		name := arg[2:]
		hasEq := false
		val := ""
		if eq := strings.IndexByte(name, '='); eq >= 0 {
			val = name[eq+1:]
			name = name[:eq]
			hasEq = true
		}

		getVal := func() (string, error) {
			if hasEq {
				return val, nil
			}
			v, ni, err := nextVal(i, "--"+name)
			if err != nil {
				return "", err
			}
			i = ni
			return v, nil
		}

		switch name {
		case "help":
			opts.showHelp = true
		case "version":
			opts.showVersion = true
		case "list-langs":
			opts.showLangs = true
		case "verbose":
			opts.verbose = true
		case "web":
			if hasEq {
				return nil, i18n.Errorf("--web takes no value", "--web 不接受参数值")
			}
			web = true
		case "no-color":
			opts.noColor = true
		case "include_imports":
			opts.includeImports = true
		case "include_source_info":
			opts.includeSourceInfo = true
		case "fatal_warnings":
			opts.fatalWarnings = true
		case "print_free_tags", "print_free_field_numbers":
			opts.printFreeTags = true
		case "unsafe_allow_out_dir_escape":
			opts.allowPathEscape = true
		case "java-servant":
			opts.legacyJavaServant = true
		case "java-package-prefix":
			v, err := getVal()
			if err != nil {
				return nil, err
			}
			opts.legacyJavaPrefix = v
		case "java-package":
			v, err := getVal()
			if err != nil {
				return nil, err
			}
			opts.legacyJavaPackage = v
		case "java-mode":
			v, err := getVal()
			if err != nil {
				return nil, err
			}
			opts.legacyJavaMode = v
		case "out":
			v, err := getVal()
			if err != nil {
				return nil, err
			}
			d, err := c.parseLegacyOutputSpec(v)
			if err != nil {
				return nil, err
			}
			opts.outputs = append(opts.outputs, d)
		case "tars_path", "proto_path":
			v, err := getVal()
			if err != nil {
				return nil, err
			}
			opts.includePaths = append(opts.includePaths, v)
		case "plugin":
			v, err := getVal()
			if err != nil {
				return nil, err
			}
			pName, pPath, err := ParsePluginFlag(v)
			if err != nil {
				return nil, err
			}
			opts.plugins[pName] = pPath
		case "descriptor_set_out":
			v, err := getVal()
			if err != nil {
				return nil, err
			}
			opts.descriptorSetOut = v
		case "descriptor_set_in":
			v, err := getVal()
			if err != nil {
				return nil, err
			}
			for _, file := range strings.Split(v, string(os.PathListSeparator)) {
				file = strings.TrimSpace(file)
				if file == "" {
					return nil, i18n.Errorf("empty path in --descriptor_set_in", "--descriptor_set_in 中存在空路径")
				}
				opts.descriptorSetIn = append(opts.descriptorSetIn, file)
			}
		case "manifest", "manifest_out":
			v, err := getVal()
			if err != nil {
				return nil, err
			}
			if v == "" || opts.manifestOut != "" {
				return nil, i18n.Errorf("--manifest_out requires one non-empty path", "--manifest_out 需要一个非空路径")
			}
			opts.manifestOut = v
		case "dependency_out":
			v, err := getVal()
			if err != nil {
				return nil, err
			}
			opts.dependencyOut = v
		default:
			if strings.HasSuffix(name, "_out") && len(name) > len("_out") {
				rawLang := strings.TrimSuffix(name, "_out")
				v, err := getVal()
				if err != nil {
					return nil, err
				}
				lang := c.canonicalLang(rawLang)
				inlineOpts, target := splitProtocOutValue(v)
				if target == "" {
					return nil, fmt.Errorf(c.lang.Text("Output directory cannot be empty: --%s=%s", "输出目录不能为空: --%s=%s"), name, v)
				}
				opts.outputs = append(opts.outputs, outputDirective{
					lang:   lang,
					opts:   inlineOpts,
					target: target,
				})
				continue
			}
			if strings.HasSuffix(name, "_opt") && len(name) > len("_opt") {
				rawLang := strings.TrimSuffix(name, "_opt")
				v, err := getVal()
				if err != nil {
					return nil, err
				}
				lang := c.canonicalLang(rawLang)
				if strings.TrimSpace(v) == "" {
					return nil, i18n.Errorf("empty --%s", "空的 --%s", name)
				}
				opts.langOpts[lang] = append(opts.langOpts[lang], v)
				continue
			}
			return nil, fmt.Errorf(c.lang.Text("Unknown option: --%s", "未知选项: --%s"), name)
		}
	}

	if web {
		matched := false
		for _, out := range opts.outputs {
			if out.lang == "typescript" || out.lang == "node" {
				opts.langOpts[out.lang] = append(opts.langOpts[out.lang], "web=true")
				matched = true
			}
		}
		if !matched {
			return nil, i18n.Errorf("--web requires TypeScript or Node.js output", "--web 需要指定 TypeScript 或 Node.js 输出")
		}
	}
	return opts, nil
}

// parseLegacyOutputSpec parses `-o <lang>[:opts]:<dir>` or `--out=<lang>[:opts]:<dir>`.
func (c *CommandLineInterface) parseLegacyOutputSpec(spec string) (outputDirective, error) {
	parts := strings.SplitN(spec, ":", 2)
	if len(parts) != 2 {
		return outputDirective{}, fmt.Errorf(c.lang.Text("Invalid output specification: '%s'\n  Expected <lang>[:options]:<dir>\n  Example: go:./output or java:mode=servant:./gen/java", "输出格式错误: '%s'\n  正确格式: <语言>[:选项]:<目录>\n  例如: go:./output 或 java:mode=servant:./gen/java"), spec)
	}
	rawLang := strings.TrimSpace(parts[0])
	rest := strings.TrimSpace(parts[1])
	if rawLang == "" {
		return outputDirective{}, fmt.Errorf(c.lang.Text("Language name cannot be empty: '%s'", "语言名称不能为空: '%s'"), spec)
	}
	if rest == "" {
		return outputDirective{}, fmt.Errorf(c.lang.Text("Output directory cannot be empty: '%s'\n  Example: %s:./output", "输出目录不能为空: '%s'\n  例如: %s:./output"), spec, rawLang)
	}

	inlineOpts, target := splitProtocOutValue(rest)
	if target == "" {
		return outputDirective{}, fmt.Errorf(c.lang.Text("Output directory cannot be empty: '%s'", "输出目录不能为空: '%s'"), spec)
	}
	return outputDirective{
		lang:   c.canonicalLang(rawLang),
		opts:   inlineOpts,
		target: target,
	}, nil
}

// splitProtocOutValue splits `[opts:]target` cleanly while avoiding splitting Windows drive prefixes like `C:\out`.
func splitProtocOutValue(val string) (opts string, target string) {
	val = strings.TrimSpace(val)
	colon := strings.IndexByte(val, ':')
	if colon < 0 {
		return "", val
	}
	// Preserve Windows drive path like C:\dir or C:/dir
	if colon == 1 && isASCIIAlpha(val[0]) && len(val) > 2 && (val[2] == '\\' || val[2] == '/') {
		return "", val
	}
	return strings.TrimSpace(val[:colon]), strings.TrimSpace(val[colon+1:])
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// ExpandArgFiles expands `@<filename>` response files recursively with cycle detection,
// mirroring `protoc @argfile`.
func ExpandArgFiles(args []string) ([]string, error) {
	return expandArgFilesRec(args, nil, nil)
}

func expandArgFilesRec(args []string, active []string, paths *[]string) ([]string, error) {
	var out []string
	for _, arg := range args {
		if !strings.HasPrefix(arg, "@") || len(arg) == 1 {
			out = append(out, arg)
			continue
		}
		filePath := arg[1:]
		absPath, err := filepath.Abs(filePath)
		if err != nil {
			absPath = filepath.Clean(filePath)
		}
		if real, err := filepath.EvalSymlinks(absPath); err == nil {
			absPath = real
		}
		for _, prev := range active {
			if prev == absPath {
				return nil, i18n.Errorf("circular @argfile reference: %s", "@argfile 循环引用: %s", filePath)
			}
		}
		data, err := os.ReadFile(filePath)
		if err != nil {
			return nil, i18n.Errorf("failed to read response file %q: %w", "读取响应文件 %q 失败: %w", filePath, err)
		}

		var fileArgs []string
		for _, rawLine := range strings.Split(string(data), "\n") {
			line := strings.TrimSpace(strings.TrimRight(rawLine, "\r"))
			if line == "" {
				continue
			}
			tokens, err := splitArgLine(line)
			if err != nil {
				return nil, i18n.Errorf("parse response file %q: %w", "解析响应文件 %q 失败: %w", filePath, err)
			}
			fileArgs = append(fileArgs, tokens...)
		}

		if paths != nil {
			*paths = append(*paths, filepath.Clean(filePath))
		}
		nested, err := expandArgFilesRec(fileArgs, append(active, absPath), paths)
		if err != nil {
			return nil, err
		}
		out = append(out, nested...)
	}
	return out, nil
}

// splitArgLine splits one response-file line into arguments respecting single/double quotes.
func splitArgLine(line string) ([]string, error) {
	var args []string
	var cur strings.Builder
	inSingle := false
	inDouble := false
	hasToken := false

	for i := 0; i < len(line); i++ {
		ch := line[i]
		switch {
		case inSingle:
			if ch == '\'' {
				inSingle = false
			} else {
				cur.WriteByte(ch)
			}
		case inDouble:
			if ch == '"' {
				inDouble = false
			} else if ch == '\\' && i+1 < len(line) && (line[i+1] == '"' || line[i+1] == '\\') {
				i++
				cur.WriteByte(line[i])
			} else {
				cur.WriteByte(ch)
			}
		default:
			switch ch {
			case '\'':
				inSingle = true
				hasToken = true
			case '"':
				inDouble = true
				hasToken = true
			case ' ', '\t':
				if hasToken {
					args = append(args, cur.String())
					cur.Reset()
					hasToken = false
				}
			default:
				cur.WriteByte(ch)
				hasToken = true
			}
		}
	}
	if inSingle || inDouble {
		return nil, i18n.Errorf("unterminated quote in line %q", "行 %q 中的引号未闭合", line)
	}
	if hasToken {
		args = append(args, cur.String())
	}
	return args, nil
}

// Logical names in a descriptor set need not exist on the build machine.
func buildInputs(opts *parsedCLIOptions, primaries []*FileDescriptor) []string {
	seen := make(map[string]bool)
	var deps []string
	addDep := func(p string) {
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		deps = append(deps, p)
	}

	for _, arg := range opts.argFiles {
		addDep(arg)
	}
	if len(opts.descriptorSetIn) > 0 {
		for _, name := range opts.descriptorSetIn {
			addDep(name)
		}
		return deps
	}
	for _, fd := range primaries {
		addDep(fd.DiskPath)
		for _, dep := range fd.TransitiveDeps {
			addDep(dep.DiskPath)
		}
	}
	return deps
}

// Only emit names whose Make syntax is unambiguous. In particular, a
// backslash can change the meaning of the following space, # or newline.
func makePath(name string) (string, error) {
	var b strings.Builder
	if name == "" {
		return "", i18n.Errorf("empty Make path", "Make 路径为空")
	}
	// Make expands a leading tilde. An embedded one is ordinary data,
	// including Windows short directory names such as RUNNER~1.
	if strings.HasPrefix(name, "~") {
		return "", i18n.Errorf("cannot represent path %q in --dependency_out", "路径 %q 无法安全写入 --dependency_out", name)
	}
	path := filepath.ToSlash(name)
	if volume := filepath.VolumeName(name); len(volume) == 2 && volume[1] == ':' && filepath.IsAbs(name) {
		b.WriteByte(volume[0])
		b.WriteString("\\:")
		path = path[2:]
	}
	for _, r := range path {
		switch r {
		case '$':
			b.WriteString("$$")
		case ' ', '#':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '/', '.', '-', '_', '+', '@', ',', '~':
			b.WriteRune(r)
		default:
			if !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r) {
				return "", i18n.Errorf("cannot represent path %q in --dependency_out", "路径 %q 无法安全写入 --dependency_out", name)
			}
			b.WriteRune(r)
		}
	}
	return b.String(), nil
}

func dependencyRule(outputs, deps []string) ([]byte, error) {
	if len(outputs) == 0 {
		return nil, i18n.Errorf("--dependency_out requires code or descriptor output", "--dependency_out 需要代码或描述符输出")
	}
	var sb strings.Builder
	for i, target := range outputs {
		token, err := makePath(target)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			sb.WriteByte(' ')
		} else if len(outputs) > 1 && !strings.ContainsAny(token, "./") {
			// A bare first word followed by another target can be a Make
			// directive. A single target is immediately followed by a colon.
			sb.WriteString("./")
		}
		sb.WriteString(token)
	}
	sb.WriteString(":")
	for _, d := range deps {
		token, err := makePath(d)
		if err != nil {
			return nil, err
		}
		sb.WriteString(" \\\n  ")
		sb.WriteString(token)
	}
	sb.WriteString("\n")
	return []byte(sb.String()), nil
}

type docStats struct {
	structs    int
	enums      int
	consts     int
	interfaces int
}

func collectDocStats(doc *ast.Document) docStats {
	var st docStats
	if doc == nil {
		return st
	}
	for _, ns := range doc.Namespaces {
		st.structs += len(ns.Structs)
		st.enums += len(ns.Enums)
		st.consts += len(ns.Consts)
		st.interfaces += len(ns.Interfaces)
	}
	return st
}

func (c *CommandLineInterface) suggestLanguage(input string) string {
	input = strings.ToLower(strings.TrimSpace(input))
	corrections := map[string]string{
		"golang":      "go",
		"javascript":  "node",
		"js":          "node",
		"c#":          "csharp",
		"c++":         "cpp",
		"objective-c": "objc",
		"objectivec":  "objc",
		"py":          "python",
		"ts":          "typescript",
		"kt":          "kotlin",
	}
	if suggestion, ok := corrections[input]; ok {
		if _, registered := c.genByName[suggestion]; registered {
			return suggestion
		}
	}
	for _, g := range c.generators {
		name := strings.ToLower(g.Name())
		if strings.Contains(name, input) || strings.Contains(input, name) {
			return name
		}
		for _, alias := range g.Aliases() {
			a := strings.ToLower(alias)
			if strings.Contains(a, input) || strings.Contains(input, a) {
				return name
			}
		}
	}
	return ""
}

func (c *CommandLineInterface) description(g CodeGenerator) string {
	if c.lang == i18n.Chinese {
		return g.Description()
	}
	switch g.Description() {
	case "Android Java 数据类型和 TUP 编解码（可选 RPC 客户端）":
		return "Android Java data types and TUP codecs (optional RPC client)"
	case "C 数据类型和 TUP 编解码（无 RPC）":
		return "C data types and TUP codecs (no RPC)"
	case "C# 代码":
		return "C# code"
	case "C++ 代码":
		return "C++ code"
	case "Go 语言代码":
		return "Go code"
	case "Java 代码 (Prx/PrxProxy/Callback/Servant/Dispatcher)":
		return "Java code (Prx/PrxProxy/Callback/Servant/Dispatcher)"
	case "Kotlin 代码 (data class/Prx/PrxProxy/Coroutines/Servant)":
		return "Kotlin code (data class/Prx/PrxProxy/Coroutines/Servant)"
	case "Node.js 代码":
		return "Node.js code"
	case "Objective-C 代码":
		return "Objective-C code"
	case "PHP 代码":
		return "PHP code"
	case "Python 代码":
		return "Python code"
	case "Rust 代码":
		return "Rust code"
	case "Swift 代码 (struct/protocol/async)":
		return "Swift code (struct/protocol/async)"
	case "TypeScript 代码 (类型/客户端/服务端)":
		return "TypeScript code (types/client/server)"
	}
	return g.Description()
}

func (c *CommandLineInterface) printUsage() {
	w := c.stderr
	fmt.Fprintf(w, c.lang.Text("%s%starsc%s - Tars IDL compiler (protoc architecture)\n", "%s%starsc%s - Tars IDL 编译器 (protoc 架构)\n"), c.colorBold, c.colorCyan, c.colorReset)
	fmt.Fprint(w, c.lang.Text("Compile Tars IDL into source code or a FileDescriptorSet, or use external plugins.\n\n", "将 Tars IDL 文件编译为多种编程语言代码、FileDescriptorSet 或通过外部插件扩展\n\n"))

	fmt.Fprintf(w, c.lang.Text("%sUsage:%s\n", "%s用法:%s\n"), c.colorBold, c.colorReset)
	fmt.Fprint(w, c.lang.Text("  tarsc [options] [@argfile] <file.tars>...\n", "  tarsc [选项] [@argfile] <tars文件>...\n"))
	fmt.Fprintln(w, c.lang.Text("  tarsc install|uninstall|resolve|bundle|share [options]  See each command's --help", "  tarsc install|uninstall|resolve|bundle|share [选项]  使用子命令 --help 查看说明"))
	fmt.Fprintln(w, "  tarsc merge [--out=FILE] INPUT.tars ...")
	fmt.Fprintln(w, "  tarsc list | use VERSION[@SHA256] | rollback")
	fmt.Fprintln(w, "  tarsc check-update | upgrade | install --version VERSION | update-lock")

	fmt.Fprintf(w, c.lang.Text("%sOptions:%s\n", "%s选项:%s\n"), c.colorBold, c.colorReset)
	option := func(flag, en, zh string) { fmt.Fprintf(w, "  %-37s%s\n", flag, c.lang.Text(en, zh)) }
	option("--lang=<en|zh>", "Set the interface language (overrides TARSC_LANG)", "指定界面语言，优先于 TARSC_LANG")
	option("--compat=<tool>", "Select a legacy tool as the first argument (subset of options)", "首参数指定旧工具名，仅支持部分选项")
	option("--compat=tars2php --tup", "Generate TUP codecs for tars.php", "为 tars.php 生成 TUP 编解码代码")
	option("--legacy-sdk", "Original Android Agent, C#, Python or PHP SDK layout in --compat mode", "在 --compat 模式使用原 Android Agent、C#、Python 或 PHP SDK 布局")
	option("--compat=tars2cs --runtime=tup", "Generate C# codecs for Tup.Tars (default for tars2cs)", "为 Tup.Tars 生成 C# 编解码代码（tars2cs 默认）")
	option("--<lang>_out=[opts:]<dir|.zip|.jar>", "Generate code in a directory, ZIP or JAR", "protoc 风格输出指定语言代码到目录或 zip/jar 归档")
	option("--web", "Generate browser models for TypeScript or Node.js without Tars runtime dependencies", "为 TypeScript 或 Node.js 生成不依赖 Tars 运行库的浏览器模型")
	option("--<lang>_opt=<k=v,...>", "Add language options (repeatable)", "为指定语言追加选项 (可多次使用)")
	option("-o <lang>[:opts]:<dir>", "Specify the output language and directory (repeatable)", "经典风格指定输出语言和目录 (可多次使用)")
	option("--out=<lang>[:opts]:<dir>", "Same as -o", "同 -o")
	option("-I <path>, --tars_path=<path>", "Set include paths (repeatable, ';' or virtual=disk)", "指定 include 搜索路径 (支持多次使用、; 分隔或 virtual=disk)")
	option("--plugin=[name=]<path>", "Set a plugin path (default: find tarsc-gen-<name> in PATH)", "指定外部插件路径 (否则自动搜索 PATH 中 tarsc-gen-<name>)")
	option("--descriptor_set_out=<file>", "Export a FileDescriptorSet as JSON", "导出 JSON 格式 FileDescriptorSet")
	option("--descriptor_set_in=<file>", "Read a FileDescriptorSet (repeatable, select inputs by logical path)", "从 FileDescriptorSet 输入生成代码（可重复，按逻辑路径选择输入）")
	option("--include_imports", "Include transitive dependencies in the descriptor set", "在 descriptor_set_out 中包含传递 #include 文件")
	option("--include_source_info", "Keep source locations and comments in the descriptor set", "在 descriptor_set_out 中保留源码位置与注释")
	option("--manifest_out=<file>", "Write the generated file list as JSON", "输出本次生成文件的 JSON 清单")
	option("--dependency_out=<file>", "Write Makefile dependencies", "输出 Makefile 格式依赖文件")
	option("--fatal_warnings", "Treat warnings as errors", "将警告视为错误")
	option("--print_free_tags", "Print unused field tag ranges for each struct", "打印所有 struct 未使用的字段 tag 范围")
	option("--unsafe_allow_out_dir_escape", "Allow paths outside the output directory (including '..' and absolute paths)", "允许生成路径超出输出目录 (默认拒绝 '..' 和绝对路径)")
	option("--java_opt=check-default=false", "Write optional Java scalars, enums and strings even at their defaults", "显式写入等于默认值的 Java 可选标量、枚举和字符串")
	option("--java-package-prefix=<p>", "Java package prefix (--java_opt=package_prefix=<p>)", "Java 包名前缀 (映射为 --java_opt=package_prefix=<p>)")
	option("--java-package=<pkg>", "Override the Java package name", "Java 精确包名覆盖 (映射为 --java_opt=package=<pkg>)")
	option("--java-mode=<mode>", "Java mode: all | servant | client", "Java 模式: all | servant | client")
	option("--java-servant", "Same as --java-mode=servant", "等同于 --java-mode=servant")
	option("@<argfile>", "Read arguments from a response file", "从响应文件读取命令行参数")
	option("-v, --verbose", "Show processing details", "显示详细处理信息")
	option("--no-color", "Disable color output", "禁用彩色输出")
	option("--list-langs", "List built-in languages", "显示支持的内置语言列表")
	option("--version", "Show version information", "显示版本信息")
	option("--help, -h", "Show this help", "显示此帮助信息")
	fmt.Fprintln(w)

	fmt.Fprintf(w, c.lang.Text("%sBuilt-in languages:%s\n", "%s内置语言:%s\n"), c.colorBold, c.colorReset)
	for _, g := range c.generators {
		aliases := ""
		if len(g.Aliases()) > 0 {
			aliases = fmt.Sprintf(c.lang.Text(" (aliases: %s)", " (别名: %s)"), strings.Join(g.Aliases(), ", "))
		}
		fmt.Fprintf(w, "  %-12s %s%s\n", g.Name(), c.description(g), aliases)
	}
	fmt.Fprintln(w)

	fmt.Fprintf(w, c.lang.Text("%sExamples:%s\n", "%s示例:%s\n"), c.colorBold, c.colorReset)
	fmt.Fprintf(w, "  tarsc --go_out=./gen/go --go_opt=module=example.com/gen message.tars\n")
	fmt.Fprintf(w, "  tarsc --java_out=package_prefix=com.example.,mode=all:./gen/java.jar message.tars\n")
	fmt.Fprintf(w, "  tarsc -o go:./gen/go -o cpp:./gen/cpp -I ./includes message.tars\n")
	fmt.Fprintf(w, "  tarsc --descriptor_set_out=schema.json --include_imports --include_source_info message.tars\n")
}

// WriteVersion prints the shared compiler and compatibility tool banner.
func (c *CommandLineInterface) WriteVersion(w io.Writer) error {
	return c.WriteVersionIn(w, string(c.lang))
}

// WriteVersionIn renders a version banner for the requested UI language.
func (c CommandLineInterface) WriteVersionIn(w io.Writer, language string) error {
	c.lang = i18n.Language(language)
	_, err := fmt.Fprintf(w, "%s%starsc%s - %s\n%s: %s\n%s: %s\n%s: %s\n\n"+
		"Copyright (C) 2016 THL A29 Limited.\n"+
		"Licensed under the BSD 3-Clause License\n"+
		"Contact: ruanshudong@qq.com\n",
		c.colorBold, c.colorCyan, c.colorReset, c.lang.Text("Tars IDL Compiler", "Tars IDL 编译器"),
		c.lang.Text("Version", "版本"), c.version, c.lang.Text("Build", "构建"), c.buildDate,
		c.lang.Text("Built-in languages", "内置语言"), fmt.Sprintf(c.lang.Text("%d", "%d 种"), len(c.generators)))
	return err
}

func (c *CommandLineInterface) printLanguages() {
	fmt.Fprintf(c.stdout, c.lang.Text("%s%sSupported languages:%s\n\n", "%s%s支持的语言列表:%s\n\n"), c.colorBold, c.colorCyan, c.colorReset)
	maxName := 0
	for _, g := range c.generators {
		if len(g.Name()) > maxName {
			maxName = len(g.Name())
		}
	}
	if maxName < 8 {
		maxName = 8
	}
	fmt.Fprintf(c.stdout, "  %-*s  %-10s  %s\n", maxName, c.lang.Text("Language", "语言"), c.lang.Text("Extension", "扩展名"), c.lang.Text("Description", "说明"))
	fmt.Fprintf(c.stdout, "  %s\n", strings.Repeat("-", 64))
	for _, g := range c.generators {
		aliases := ""
		if len(g.Aliases()) > 0 {
			aliases = fmt.Sprintf(c.lang.Text(" (aliases: %s)", " (别名: %s)"), strings.Join(g.Aliases(), ", "))
		}
		fmt.Fprintf(c.stdout, "  %-*s  %-10s  %s%s\n", maxName, g.Name(), g.FileExt(), c.description(g), aliases)
	}
	fmt.Fprintln(c.stdout)
	fmt.Fprintln(c.stdout, c.lang.Text("Use --<lang>_out=[opts:]<dir> or -o <lang>:<dir>. External plugins: tarsc-gen-<name>.", "支持 protoc 风格 (--<lang>_out=[opts:]<dir>) 与经典风格 (-o <lang>:<dir>)，并支持外部插件 tarsc-gen-<name>。"))
}

// RegisteredLanguages returns the sorted list of canonical built-in generator names.
func (c *CommandLineInterface) RegisteredLanguages() []string {
	names := make([]string, 0, len(c.generators))
	for _, g := range c.generators {
		names = append(names, g.Name())
	}
	sort.Strings(names)
	return names
}

func (c *CommandLineInterface) disableColors() {
	c.colorReset = ""
	c.colorRed = ""
	c.colorGreen = ""
	c.colorYellow = ""
	c.colorBlue = ""
	c.colorCyan = ""
	c.colorBold = ""
}

func (c *CommandLineInterface) printError(format string, args ...interface{}) {
	for i, arg := range args {
		if err, ok := arg.(error); ok {
			args[i] = c.lang.Error(err)
		}
	}
	msg := fmt.Sprintf(format, args...)
	fmt.Fprintf(c.stderr, c.lang.Text("%s%s✗ Error:%s %s\n", "%s%s✗ 错误:%s %s\n"), c.colorBold, c.colorRed, c.colorReset, msg)
}

func (c *CommandLineInterface) printWarning(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	fmt.Fprintf(c.stderr, c.lang.Text("%s⚠ Warning:%s %s\n", "%s⚠ 警告:%s %s\n"), c.colorYellow, c.colorReset, msg)
}

func (c *CommandLineInterface) printSuccess(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	fmt.Fprintf(c.stdout, "%s✓%s %s\n", c.colorGreen, c.colorReset, msg)
}

func (c *CommandLineInterface) printInfo(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	fmt.Fprintf(c.stdout, "%sℹ%s %s\n", c.colorBlue, c.colorReset, msg)
}

func (c *CommandLineInterface) printStep(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	fmt.Fprintf(c.stdout, "%s▶%s %s\n", c.colorCyan, c.colorReset, msg)
}

func (c *CommandLineInterface) printDetail(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	fmt.Fprintf(c.stdout, "  %s\n", msg)
}

func (c *CommandLineInterface) printGenerated(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	fmt.Fprintf(c.stdout, "%s%s\n", c.colorGreen, c.colorReset+msg)
}

// Resolve existing directory aliases even when the output does not exist yet.
func destinationKey(p string) string {
	dir, tail := filepath.Dir(p), filepath.Base(p)
	for {
		if resolved, err := filepath.EvalSymlinks(dir); err == nil {
			return strings.ToLower(filepath.Join(resolved, tail))
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return strings.ToLower(p)
		}
		tail = filepath.Join(filepath.Base(dir), tail)
		dir = parent
	}
}

// Prevent auxiliary outputs from overwriting source files or generated code.
func validateDestinations(opts *parsedCLIOptions, files []*FileDescriptor, outputs []string) error {
	used := make(map[string]string)
	inputs := buildInputs(opts, files)
	for _, name := range inputs {
		p, err := filepath.Abs(name)
		if err != nil {
			return err
		}
		used[destinationKey(p)] = name
	}
	// Directory aliases and case-insensitive filesystems can make distinct
	// absolute paths refer to the same input file.
	var sources []os.FileInfo
	for _, input := range inputs {
		info, err := os.Stat(input)
		if err != nil {
			return err
		}
		sources = append(sources, info)
	}
	for _, name := range append(outputs, opts.descriptorSetOut, opts.dependencyOut, opts.manifestOut) {
		if name == "" {
			continue
		}
		p, err := filepath.Abs(name)
		if err != nil {
			return err
		}
		key := destinationKey(p)
		if prior, ok := used[key]; ok {
			return i18n.Errorf("output path conflict: %s and %s", "输出路径冲突: %s 与 %s", name, prior)
		}
		if len(sources) > 0 {
			info, err := os.Stat(p)
			if err != nil && !os.IsNotExist(err) {
				return err
			}
			if err == nil {
				if info.IsDir() {
					return i18n.Errorf("output path conflict: %s is a directory", "输出路径冲突: %s 是目录", name)
				}
				for _, input := range sources {
					if os.SameFile(input, info) {
						return i18n.Errorf("output path conflict: %s aliases an input", "输出路径冲突: %s 指向输入文件", name)
					}
				}
			}
		}
		used[key] = name
	}
	// All planned files are now known, regardless of directive order.
	for key, name := range used {
		for parent := filepath.Dir(key); parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
			if prior, ok := used[parent]; ok {
				return i18n.Errorf("output path conflict: file %s is also a parent of %s", "输出路径冲突: 文件 %s 同时是 %s 的父路径", prior, name)
			}
		}
	}
	return nil
}
