fn main() {
    #[cfg(windows)]
    embed_icon();
}

/// Embeds `assets/icon.ico` as the exe's resource icon if the file exists.
/// No-op when the icon hasn't been added yet, so the build stays green
/// without it.
#[cfg(windows)]
fn embed_icon() {
    let icon_path = "assets/icon.ico";
    println!("cargo:rerun-if-changed={icon_path}");
    if !std::path::Path::new(icon_path).exists() {
        return;
    }
    winres::WindowsResource::new()
        .set_icon(icon_path)
        .compile()
        .expect("failed to embed exe icon");
}
