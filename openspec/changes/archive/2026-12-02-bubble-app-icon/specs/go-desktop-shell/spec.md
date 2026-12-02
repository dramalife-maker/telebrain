## ADDED Requirements

### Requirement: App icon is generated from versioned sources

The telebrain icon SHALL be the bubble character drawn in `assets/icon.svg` and `assets/icon-small.svg`, using only the console palette colors. `assets/icon.ico` SHALL be generated from those sources by a re-runnable step and SHALL contain the sizes 16, 20, 24, 32, 40, 48, 64, 128 and 256 pixels, using `icon-small.svg` for sizes up to 24 pixels and `icon.svg` for the rest. The tray icon, the executable icon and the console window icon SHALL all come from this file.

#### Scenario: Icon file sizes

- **WHEN** the generation step is run
- **THEN** `assets/icon.ico` contains exactly the nine listed sizes and the 16 pixel image is drawn from the small source

#### Scenario: Built executable shows the bubble icon

- **WHEN** `telebrain-desktop.exe` is built and started in tray mode
- **THEN** File Explorer, the taskbar, the window title bar and the tray show the bubble character
