// Run from the protoc root. Adapters only link to the local language SDKs.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

func command(dir string, timeout time.Duration, bin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	b, err := cmd.Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w %s%s", filepath.Base(bin), err, stderr.String(), b)
	}
	return string(b), nil
}

func build(tmp string, langs []string, classic bool) (map[string][]string, error) {
	workspace, err := filepath.Abs("..")
	if err != nil {
		return nil, err
	}
	bins := map[string][]string{}
	compiler := os.Getenv("TARSC_EXECUTABLE")
	if compiler == "" {
		compiler = filepath.Join(tmp, "tarsc")
		if _, err := command(".", 2*time.Minute, "go", "build", "-o", compiler, "./cmd/tarsc"); err != nil {
			return nil, err
		}
	}
	args := []string{}
	for _, lang := range langs {
		if lang == "go" && classic {
			if _, err := command(".", time.Minute, compiler, "--compat=tars2go", "-module=probe", "-outdir="+tmp, base+"fields.tars", base+"optional.tars"); err != nil {
				return nil, err
			}
			continue
		}
		out := tmp
		if lang != "go" && lang != "cpp" {
			out = filepath.Join(tmp, lang)
		}
		if lang == "android" && os.Getenv("TARS_CODEC_JAR") == "" {
			args = append(args, "--android_opt=runtime=tarsjava")
		}
		if lang == "swift" {
			args = append(args, "--swift_opt=codec_only")
		}
		if lang == "csharp" {
			args = append(args, "--csharp_opt=compat=tars2cs")
		}
		if lang == "objc" {
			args = append(args, "--objc_opt=compat=tars2oc")
		}
		if lang == "node" || lang == "typescript" {
			args = append(args, "--"+lang+"_opt=runtime=tars,long_type=string")
		}
		args = append(args, "--"+lang+"_out="+out)
	}
	if len(args) > 0 {
		if _, err := command(".", time.Minute, compiler, append(args, base+"fields.tars", base+"optional.tars")...); err != nil {
			return nil, err
		}
	}
	for _, lang := range langs {
		bin := filepath.Join(tmp, "adapter-"+lang)
		switch lang {
		case "node", "typescript":
			bins[lang], err = buildNode(tmp, lang)
			if err != nil {
				return nil, err
			}
			continue
		case "c", "objc", "csharp":
			bins[lang], err = buildTup(tmp, workspace, lang)
			if err != nil {
				return nil, err
			}
			continue
		case "python", "php":
			bins[lang], err = buildScript(tmp, lang)
			if err != nil {
				return nil, err
			}
			continue
		case "java", "rust", "kotlin", "android", "swift":
			builder := buildJava
			if lang == "android" {
				builder = buildAndroid
			} else if lang == "swift" {
				builder = buildSwift
			} else if lang == "rust" {
				builder = buildRust
			} else if lang == "kotlin" {
				builder = buildKotlin
			}
			bins[lang], err = builder(tmp, workspace)
			if err != nil {
				return nil, err
			}
			continue
		case "go":
			sdk := os.Getenv("TARSGO_DIR")
			if sdk == "" {
				sdk = filepath.Join(workspace, "go")
			}
			sdk, err = filepath.Abs(sdk)
			if err != nil {
				return nil, err
			}
			mod := fmt.Sprintf("module probe\n\ngo 1.21\nrequire github.com/TarsCloud/TarsGo v0.0.0\nreplace github.com/TarsCloud/TarsGo => %q\n", filepath.ToSlash(sdk))
			if err := os.WriteFile(filepath.Join(tmp, "go.mod"), []byte(mod), 0600); err != nil {
				return nil, err
			}
			src, err := os.ReadFile(base + "adapters/go.txt")
			if err != nil {
				return nil, err
			}
			if classic {
				src = []byte(strings.Replace(string(src), "probe/conformance", "probe/Conformance", 1))
			}
			if err := os.WriteFile(filepath.Join(tmp, "main.go"), src, 0600); err != nil {
				return nil, err
			}
			if _, err := command(tmp, 2*time.Minute, "go", "build", "-o", bin, "."); err != nil {
				return nil, err
			}
		case "cpp":
			sdk := os.Getenv("TARSCPP_DIR")
			if sdk == "" {
				sdk = filepath.Join(workspace, "cpp")
			}
			cxx := os.Getenv("CXX")
			if cxx == "" {
				cxx = "c++"
			}
			includes := []string{"-I" + filepath.Join(sdk, "servant"), "-I" + filepath.Join(sdk, "util/include")}
			if prefix := os.Getenv("TARSCPP_INSTALL"); prefix != "" {
				includes = []string{"-I" + filepath.Join(prefix, "include")}
			}
			flags := append([]string{"-std=c++17", "-I" + tmp}, includes...)
			if _, err := command(".", 2*time.Minute, cxx, append(flags, base+"adapters/cpp.cpp", "-o", bin)...); err != nil {
				return nil, err
			}
		}
		bins[lang] = []string{bin}
	}
	return bins, nil
}

type result struct{ passed, failed int }

func (r *result) check(s sample, stage string, bin, args []string, want string) (string, bool) {
	if bin[0] == "adb" {
		// adb shell joins arguments before passing them through the device shell.
		// Preserve empty strings and prevent shell interpretation.
		args = append([]string(nil), args...)
		for i, arg := range args {
			args[i] = "'" + strings.ReplaceAll(arg, "'", "'\\''") + "'"
		}
	}
	got, err := command(".", 10*time.Second, bin[0], append(bin[1:len(bin):len(bin)], args...)...)
	if err != nil || got != want {
		r.failed++
		fmt.Printf("FAIL %s/%s %s args=%q want=%s got=%s error=%v\n", s.group, s.id, stage, args, want, got, err)
	} else {
		r.passed++
	}
	return got, err == nil
}

const targets = "cpp,go,java,rust,python,php,node,typescript,kotlin,c,csharp,objc,android,swift"

func run() error {
	language := flag.String("langs", targets, "comma-separated adapters")
	group := flag.String("case", "", "case ID, e.g. BIN-15")
	priority := flag.String("priority", "", "case priority")
	classic := flag.Bool("go-classic", false, "generate Go via the tars2go compatibility entry point")
	workers := flag.Int("jobs", 4, "maximum number of samples running concurrently")
	matrix := flag.Bool("matrix", false, "also cross-decode every producer/consumer pair")
	flag.Parse()
	if *workers < 1 {
		return fmt.Errorf("--jobs must be positive")
	}
	if flag.NArg() != 0 {
		return fmt.Errorf("unexpected arguments %v", flag.Args())
	}
	langs := strings.Split(*language, ",")
	seen := map[string]bool{}
	for _, lang := range langs {
		if !slices.Contains(strings.Split(targets, ","), lang) || seen[lang] {
			return fmt.Errorf("unsupported or duplicate language %q", lang)
		}
		seen[lang] = true
	}
	if *classic && !seen["go"] {
		return fmt.Errorf("--go-classic requires go")
	}
	samples, err := selectSamples(*group, *priority)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "tars-conformance-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if serial := os.Getenv("TARS_ANDROID_SERIAL"); seen["android"] && serial != "" {
		if os.Getenv("TARS_CODEC_JAR") == "" {
			return fmt.Errorf("TARS_ANDROID_SERIAL requires TARS_CODEC_JAR")
		}
		defer func() {
			if _, err := command(".", 10*time.Second, "adb", "-s", serial, "shell", "rm", "-f", deviceDex(tmp)); err != nil {
				fmt.Fprintln(os.Stderr, "Android cleanup:", err)
			}
		}()
	}
	bins, err := build(tmp, langs, *classic)
	if err != nil {
		return err
	}
	// Run independent samples in parallel, preserving ordering within each
	// input sequence. Each worker owns its counts until the final reduction.
	reports := make([]sampleReport, len(samples))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for j := 0; j < min(*workers, len(samples)); j++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				reports[i] = runSample(samples[i], langs, bins, *matrix)
			}
		}()
	}
	for i := range samples {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	var total result
	pairs := map[string]*result{}
	blocked := 0
	for i, report := range reports {
		s := samples[i]
		total.passed += report.base.passed
		total.failed += report.base.failed
		blocked += report.blocked
		for pair, counts := range report.pairs {
			if pairs[pair] == nil {
				pairs[pair] = new(result)
			}
			pairs[pair].passed += counts.passed
			pairs[pair].failed += counts.failed
		}
		fmt.Printf("%s/%s baseline failures=%d\n", s.group, s.id, report.base.failed)
	}
	fmt.Printf("%d samples, baseline PASS=%d FAIL=%d\n", len(samples), total.passed, total.failed)
	failures := total.failed
	for _, src := range langs {
		for _, dst := range langs {
			pair := src + " -> " + dst
			if r := pairs[pair]; r != nil {
				fmt.Printf("%s PASS=%d FAIL=%d\n", pair, r.passed, r.failed)
				failures += r.failed
			}
		}
	}
	if failures+blocked > 0 {
		return fmt.Errorf("%d checks failed, %d blocked", failures, blocked)
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type sampleReport struct {
	base    result
	pairs   map[string]*result
	blocked int
}

func runSample(s sample, langs []string, bins map[string][]string, matrix bool) sampleReport {
	report := sampleReport{pairs: map[string]*result{}}
	for _, lang := range langs {
		report.base.check(s, lang+" decode", bins[lang], append(s.expected, s.wires...), s.canonical)
		var output []string
		for i, input := range s.inputs {
			got, ok := report.base.check(s, lang+" encode", bins[lang], input, s.wires[i])
			if ok {
				output = append(output, got)
			}
		}
		if !matrix || len(s.inputs) == 0 {
			continue
		}
		for _, dst := range langs {
			pair := lang + " -> " + dst
			if report.pairs[pair] == nil {
				report.pairs[pair] = new(result)
			}
			if len(output) != len(s.inputs) {
				report.blocked++
				fmt.Println("BLOCKED", s.id, pair)
				continue
			}
			report.pairs[pair].check(s, pair, bins[dst], append(s.expected, output...), s.canonical)
		}
	}

	return report
}
