fn main() {
    println!("cargo:rerun-if-changed=src/static");
    #[cfg(windows)]
    tauri_build::build();
}
