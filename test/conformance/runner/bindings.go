package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func javaTool(name string) string {
	if home := os.Getenv("JAVA_HOME"); home != "" {
		return filepath.Join(home, "bin", name)
	}
	return name
}

func javaClasspath(workspace string) (string, error) {
	if jar := os.Getenv("TARS_CODEC_JAR"); jar != "" {
		return jar, nil
	}
	cp := os.Getenv("TARSJAVA_CP")
	if cp == "" {
		root := os.Getenv("TARSJAVA_DIR")
		if root == "" {
			root = filepath.Join(workspace, "java")
		}
		lib := filepath.Join(root, "examples/tars-native-server/build/install/tars-native-server/lib")
		jars, err := filepath.Glob(filepath.Join(lib, "tars-core-*.jar"))
		if err != nil || len(jars) == 0 {
			return "", fmt.Errorf("missing Java runtime in %s: run ./gradlew :examples:tars-native-server:installDist in TarsJava or set TARSJAVA_CP", lib)
		}
		cp = filepath.Join(lib, "*")
	}
	return cp, nil
}

func buildJava(tmp, workspace string) ([]string, error) {
	return buildJVMProbe(tmp, workspace, "java", "conformance", "CodecProbe")
}

func buildAndroid(tmp, workspace string) ([]string, error) {
	bin, err := buildJVMProbe(tmp, workspace, "android", "prx.Conformance", "AndroidProbe")
	if err != nil || os.Getenv("TARS_ANDROID_SERIAL") == "" {
		return bin, err
	}
	return buildART(tmp)
}

func buildJVMProbe(tmp, workspace, lang, pkg, probe string) ([]string, error) {
	cp, err := javaClasspath(workspace)
	if err != nil {
		return nil, err
	}
	files, err := filepath.Glob(filepath.Join(tmp, lang, strings.ReplaceAll(pkg, ".", "/"), "*.java"))
	if err != nil || len(files) == 0 {
		return nil, fmt.Errorf("no generated %s bindings in %s", lang, tmp)
	}
	classes := filepath.Join(tmp, lang+"-classes")
	args := []string{"-proc:none", "-encoding", "UTF-8", "-cp", cp, "-d", classes, base + "adapters/" + probe + ".java"}
	if lang == "android" {
		args = append(args, "--release", "8")
	}
	if _, err := command(".", 2*time.Minute, javaTool("javac"), append(args, files...)...); err != nil {
		return nil, err
	}
	return []string{javaTool("java"), "-cp", classes + string(os.PathListSeparator) + cp, pkg + "." + probe}, nil
}

func buildRust(tmp, workspace string) ([]string, error) {
	// Reuse the RPC dependency versions without touching its generated sources.
	dir := filepath.Join(tmp, "rust")
	sdk := os.Getenv("TARSRUST_DIR")
	if sdk == "" {
		sdk = filepath.Join(workspace, "rust")
	}
	sdk, err := filepath.Abs(sdk)
	if err != nil {
		return nil, err
	}
	for _, file := range []string{"Cargo.toml", "Cargo.lock", "main.rs"} {
		path := "test/interop/rust/" + file
		if file == "main.rs" {
			path = base + "adapters/main.rs"
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if file == "Cargo.toml" {
			manifest := string(data)
			for _, dep := range []string{"tars-core", "tars-protocol", "tars-rpc", "tars-transport"} {
				old := strconv.Quote("../../../../rust/" + dep)
				if !strings.Contains(manifest, old) {
					return nil, fmt.Errorf("unexpected RPC manifest path for %s", dep)
				}
				manifest = strings.ReplaceAll(manifest, old, strconv.Quote(filepath.ToSlash(filepath.Join(sdk, dep))))
			}
			data = []byte(manifest + "\n[[bin]]\nname = \"adapter-rust\"\npath = \"main.rs\"\n")
		}
		if err := os.WriteFile(filepath.Join(dir, file), data, 0600); err != nil {
			return nil, err
		}
	}
	if _, err := command(dir, 5*time.Minute, "cargo", "build", "--locked", "--target-dir", "target"); err != nil {
		return nil, err
	}
	return []string{filepath.Join(dir, "target", "debug", "adapter-rust")}, nil
}

// Keep the script and generated bindings together for isolated interpreters.
func buildScript(tmp, lang string) ([]string, error) {
	interpreter, env, ext := "python3", "TARSPYTHON_BIN", ".py"
	if lang == "php" {
		interpreter, env, ext = "php", "TARSPHP_BIN", ".php"
	}
	if value := os.Getenv(env); value != "" {
		interpreter = value
	}
	dir := filepath.Join(tmp, lang)
	file := lang + ext
	src, err := os.ReadFile(base + "adapters/" + file)
	if err != nil {
		return nil, err
	}
	script := filepath.Join(dir, file)
	if err := os.WriteFile(script, src, 0600); err != nil {
		return nil, err
	}
	if lang == "php" {
		if _, err := command(".", 10*time.Second, interpreter, "-r", `if (!class_exists("TUPAPI") || PHP_INT_SIZE < 8) {fwrite(STDERR,"64-bit PHP with phptars required"); exit(1);}`); err != nil {
			return nil, err
		}
		return []string{interpreter, "-d", "display_errors=stderr", script, dir}, nil
	}
	if _, err := command(".", 10*time.Second, interpreter, "-c", "from tars.core import tarscore, tarsconst"); err != nil {
		return nil, err
	}
	return []string{interpreter, "-B", script, dir}, nil
}

func buildKotlin(tmp, workspace string) ([]string, error) {
	cp, err := javaClasspath(workspace)
	if err != nil {
		return nil, err
	}
	if os.Getenv("TARS_CODEC_JAR") != "" {
		stdlib := os.Getenv("KOTLIN_STDLIB")
		if stdlib == "" {
			return nil, fmt.Errorf("set KOTLIN_STDLIB to kotlin-stdlib.jar when using TARS_CODEC_JAR")
		}
		cp += string(os.PathListSeparator) + stdlib
	}
	// kotlinc does not expand the JVM's lib/* classpath syntax.
	var jars []string
	for _, entry := range filepath.SplitList(cp) {
		if filepath.Base(entry) == "*" {
			files, err := filepath.Glob(filepath.Join(filepath.Dir(entry), "*.jar"))
			if err != nil || len(files) == 0 {
				return nil, fmt.Errorf("no jars for %s", entry)
			}
			jars = append(jars, files...)
		} else {
			jars = append(jars, entry)
		}
	}
	cp = strings.Join(jars, string(os.PathListSeparator))
	compiler := os.Getenv("KOTLINC")
	if compiler == "" {
		compiler = "kotlinc"
	}
	out := filepath.Join(tmp, "kotlin-classes")
	if _, err := command(".", 2*time.Minute, compiler, "-classpath", cp, "-d", out, filepath.Join(tmp, "kotlin"), base+"adapters/KotlinProbe.kt"); err != nil {
		return nil, err
	}
	return []string{javaTool("java"), "-cp", out + string(os.PathListSeparator) + cp, "conformance.KotlinProbeKt"}, nil
}

func buildNode(tmp, lang string) ([]string, error) {
	prefix := os.Getenv("NODE_TEST_ROOT")
	if prefix == "" {
		prefix = "."
	}
	modules, err := filepath.Abs(filepath.Join(prefix, "node_modules"))
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(tmp, lang)
	if _, err := os.Stat(modules); err != nil {
		return nil, fmt.Errorf("set NODE_TEST_ROOT to the npm prefix: %w", err)
	}
	if err := os.Symlink(modules, filepath.Join(dir, "node_modules")); err != nil {
		return nil, err
	}
	if _, err := command(dir, 10*time.Second, "node", "-e", "require('@tars/stream');require('@tars/rpc')"); err != nil {
		return nil, err
	}
	if lang == "typescript" {
		tsc := filepath.Join(modules, "typescript", "bin", "tsc")
		if _, err := command(dir, time.Minute, "node", tsc, "--strict", "--skipLibCheck", "--target", "ES2020", "--module", "commonjs", "--types", "node", "fieldsTars.ts", "optionalTars.ts"); err != nil {
			return nil, err
		}
	}
	script := filepath.Join(dir, "probe.cjs")
	src, err := os.ReadFile(base + "adapters/node.cjs")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(script, src, 0600); err != nil {
		return nil, err
	}
	return []string{"node", script}, nil
}
