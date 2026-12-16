// Minimal build script for an application whose bootstrap resolved tarsc.lock.
use std::{env, path::PathBuf, process::Command};

fn main() {
    let exe = PathBuf::from(env::var_os("TARSC_EXECUTABLE").expect("resolve tarsc.lock first"));
    let out = PathBuf::from(env::var_os("OUT_DIR").unwrap());
    println!("cargo:rerun-if-env-changed=TARSC_EXECUTABLE");
    println!("cargo:rerun-if-changed={}", exe.display());
    println!("cargo:rerun-if-changed=tarsc.lock");
    println!("cargo:rerun-if-changed=idl");
    let status = Command::new(exe)
        .args(["-I", "idl"])
        .arg(format!("--rust_out={}", out.display()))
        .arg("idl/hello.tars")
        .status()
        .expect("cannot start tarsc");
    assert!(status.success(), "tarsc failed: {status}");
}
