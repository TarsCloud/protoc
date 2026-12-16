package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func deviceDex(tmp string) string {
	return "/data/local/tmp/" + filepath.Base(tmp) + ".jar"
}

// Run the same generated classes on ART without installing an application.
func buildART(tmp string) ([]string, error) {
	serial := os.Getenv("TARS_ANDROID_SERIAL")
	android := os.Getenv("ANDROID_JAR")
	if android == "" {
		return nil, fmt.Errorf("set ANDROID_JAR to the SDK platform android.jar")
	}
	probe := filepath.Join(tmp, "probe.jar")
	if _, err := command(".", time.Minute, javaTool("jar"), "cf", probe, "-C", filepath.Join(tmp, "android-classes"), "."); err != nil {
		return nil, err
	}
	dex := filepath.Join(tmp, "dex.jar")
	if _, err := command(".", time.Minute, "d8", "--min-api", "21", "--lib", android, "--output", dex, os.Getenv("TARS_CODEC_JAR"), probe); err != nil {
		return nil, err
	}
	remote := deviceDex(tmp)
	if _, err := command(".", time.Minute, "adb", "-s", serial, "push", dex, remote); err != nil {
		return nil, err
	}
	if _, err := command(".", time.Minute, "adb", "-s", serial, "shell", "chmod", "444", remote); err != nil {
		return nil, err
	}
	return []string{"adb", "-s", serial, "shell", "CLASSPATH=" + remote, "app_process", "/", "prx.Conformance.AndroidProbe"}, nil
}
