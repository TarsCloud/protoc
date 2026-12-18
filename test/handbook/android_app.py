"""Build the guide's Android project and run on a designated disposable emulator."""
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import time


from checks.commands import blocks
from checks.core import rpc_slot, GUIDE, ROOT, bash, service, shell_env, require


def build(project, sdk, maven):
    env = shell_env(project)
    env.update(TARS_ROOT=str(sdk.parent))
    for name in ("TARS_M2", "TARSC_EXECUTABLE", "TARSC_BIN"):
        env.pop(name, None)
    page = "../tarsandroid/app.md"
    wrapper, zip_install, publish, _ = blocks(page, "sh")
    def commands(script):
        subprocess.run(bash(script), cwd=project, env=env, check=True, timeout=900)
    commands(wrapper)
    commands(publish if maven else zip_install)
    if maven:
        env["TARS_M2"] = str(project / "m2")
        for artifact in ("tars-android", "tars-codec"):
            require(list((project / "m2").rglob(artifact + "-2.0.0.jar")), "Missing " + artifact)
    settings, buildfile = blocks(page, "kotlin")
    (project / "settings.gradle.kts").write_text(settings)
    app = project / "app"
    (app / "build.gradle.kts").write_text(buildfile)
    manifest, = blocks(page, "xml")
    (app / "src/main/AndroidManifest.xml").write_text(manifest)
    src = app / "src/main/java/demo"
    helper, = blocks("../tarsandroid/quickstart.md", "java")
    (src / "HelloCall.java").write_text(helper)
    activity, = blocks(page, "java")
    (src / "Probe.java").write_text(activity)
    for name in ("Hello.tars", "UserService.tars"):
        shutil.copy(GUIDE / name, project)
    cmd, = blocks("../tarsandroid/quickstart.md", "sh")
    commands(cmd)


def run(project):
    serial = os.environ["ANDROID_SERIAL"]
    require(serial.startswith("emulator-"), "Set ANDROID_SERIAL to a disposable Android emulator")
    def adb(*args):
        return subprocess.check_output(["adb", "-s", serial, *args], text=True, timeout=60)
    # A cold emulator can appear as offline before the guest starts adbd.
    deadline = time.monotonic() + 180
    while time.monotonic() < deadline:
        try:
            if adb("shell", "getprop", "sys.boot_completed").strip() == "1":
                break
        except (subprocess.CalledProcessError, subprocess.TimeoutExpired):
            # adbd may restart while the guest is booting.
            pass
        time.sleep(2)
    else:
        raise RuntimeError("Android boot timeout")
    package = "demo.handbook"
    require("package:" + package not in adb("shell", "pm", "list", "packages", package).splitlines(), "Package already installed")
    def assert_screen(text):
        adb("shell", "am", "start", "-W", "-n", package + "/demo.Probe")
        for _ in range(10):
            ui = adb("exec-out", "uiautomator", "dump", "/dev/tty")
            if 'text="' + text + '"' in ui and 'package="' + package + '"' in ui:
                return
            time.sleep(1)
        raise RuntimeError("Missing Android UI response: " + text)

    adb("install", str(project / "app/build/outputs/apk/debug/app-debug.apk"))
    try:
        with service("server", project):
            assert_screen("Hello, Tars")
        adb("shell", "am", "force-stop", package)
        assert_screen("RPC failed")
        print("PASS Android APK RPC and connection failure", project.name)
    finally:
        adb("uninstall", package)


def main(tmp):
    sdk = tmp / "java"
    shutil.copytree(ROOT / "java", sdk, ignore=shutil.ignore_patterns(".git", ".gradle", "build", ".kotlin"))
    for mode in ("zip", "maven"):
        project = tmp / mode
        project.mkdir()
        build(project, sdk, mode == "maven")
        with rpc_slot():
            run(project)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        main(Path(tmp))
