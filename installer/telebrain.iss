; Inno Setup script for telebrain.
; Built by scripts/package.ps1, which passes /DAppVersion=<version> read from Cargo.toml.
#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif

[Setup]
AppId={{9F0A9309-0FF2-4A59-94A1-A8074F7D8FF5}
AppName=telebrain
AppVersion={#AppVersion}
DefaultDirName={localappdata}\Programs\telebrain
DefaultGroupName=telebrain
DisableProgramGroupPage=yes
; Per-user install: no admin/UAC prompt, matches the app's own HKCU-only
; autostart and %APPDATA%-only config (see windows-tray-mode spec).
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
; Matches the named mutex in src/tray/mutex.rs — Setup/Uninstall prompt to
; close telebrain first if it's running under this mutex.
AppMutex=Local\telebrain-single-instance
OutputDir=..\dist
OutputBaseFilename=telebrain-setup-{#AppVersion}
Compression=lzma2/max
SolidCompression=yes
UninstallDisplayIcon={app}\telebrain.exe
#if FileExists("..\assets\icon.ico")
SetupIconFile=..\assets\icon.ico
#endif

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "autostart"; Description: "開機時自動啟動 telebrain"; GroupDescription: "額外選項:"; Flags: unchecked

[Files]
Source: "..\target\release\telebrain.exe"; DestDir: "{app}"; Flags: ignoreversion
; Seeds %APPDATA%\telebrain\config.yaml on first install only; never
; overwrites or touches it again, including on uninstall.
Source: "..\config.example.yaml"; DestDir: "{userappdata}\telebrain"; DestName: "config.yaml"; Flags: onlyifdoesntexist uninsneveruninstall

[Icons]
Name: "{group}\telebrain"; Filename: "{app}\telebrain.exe"; Parameters: "--tray"; WorkingDir: "{app}"
Name: "{group}\解除安裝 telebrain"; Filename: "{uninstallexe}"

[Registry]
; Mirrors the registry value the app itself writes/removes via the tray
; menu's auto-start checkbox (windows-tray-mode spec) — same key, same value shape.
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "telebrain"; ValueData: """{app}\telebrain.exe"" --tray"; Tasks: autostart; Flags: uninsdeletevalue

[Code]
procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  DataDir: String;
begin
  if CurUninstallStep = usPostUninstall then
  begin
    DataDir := ExpandConstant('{userappdata}\telebrain');
    if DirExists(DataDir) then
    begin
      if MsgBox('要一併刪除 %APPDATA%\telebrain 下的設定檔、資料庫與 log 嗎？' + #13#10 +
                '選「否」會保留這些檔案。', mbConfirmation, MB_YESNO) = IDYES then
        DelTree(DataDir, True, True, True);
    end;
  end;
end;
