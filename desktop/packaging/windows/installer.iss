; Windows 10/11 (x64) Inno Setup 7 (x64) installer for Toolsusy.
; Built by scripts/build-windows.sh with:
;   iscc /DVERSION=X.Y.Z /DEXE=<desktop exe> /DOUTDIR=<dir> /DOUTBASE=<base> installer.iss
; Installs per-user under %LOCALAPPDATA%\Programs\Toolsusy without UAC by default,
; while allowing interactive users to opt into an all-users install if desired.

#ifndef VERSION
  #error "pass /DVERSION=X.Y.Z"
#endif
#ifndef EXE
  #error "pass /DEXE=<path to the desktop executable>"
#endif
#ifndef OUTDIR
  #error "pass /DOUTDIR=<output directory>"
#endif
#ifndef OUTBASE
  #error "pass /DOUTBASE=<output base filename without .exe>"
#endif

#define AppName "Toolsusy"
#define AppPublisher "Alex Galhardo"
#define AppURL "https://alexgalhardo.github.io/toolsusy/"
#define AppSupportURL "https://github.com/AlexGalhardo/toolsusy/issues"
#define AppUpdatesURL "https://github.com/AlexGalhardo/toolsusy/releases"
#define AppExeName "toolsusy.exe"

[Setup]
AppId={{B7D2E4F1-8A3C-4E91-9B5D-2F6C1A8E3D40}
AppName={#AppName}
AppVersion={#VERSION}
AppVerName={#AppName} {#VERSION}
AppPublisher={#AppPublisher}
AppPublisherURL={#AppURL}
AppSupportURL={#AppSupportURL}
AppUpdatesURL={#AppUpdatesURL}
DefaultDirName={autopf}\{#AppName}
DefaultGroupName={#AppName}
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
OutputDir={#OUTDIR}
OutputBaseFilename={#OUTBASE}
SetupIconFile=icon.ico
UninstallDisplayIcon={app}\{#AppExeName}
UninstallDisplayName={#AppName}
Compression=lzma2/ultra64
SolidCompression=yes
WizardStyle=modern dynamic
CloseApplications=yes
RestartApplications=no
VersionInfoVersion={#VERSION}.0
VersionInfoProductName={#AppName}
VersionInfoDescription={#AppName} Installer
VersionInfoCopyright={#AppPublisher}

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"
Name: "brazilianportuguese"; MessagesFile: "compiler:Languages\BrazilianPortuguese.isl"
Name: "spanish"; MessagesFile: "compiler:Languages\Spanish.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
Source: "{#EXE}"; DestDir: "{app}"; DestName: "{#AppExeName}"; Flags: ignoreversion
Source: "..\THIRD_PARTY_LICENSES.txt"; DestDir: "{app}"; Flags: ignoreversion
#ifdef ENGINES_DIR
Source: "{#ENGINES_DIR}\*"; DestDir: "{app}\engines"; Flags: ignoreversion recursesubdirs createallsubdirs
#endif

[Icons]
Name: "{autoprograms}\{#AppName}\{#AppName}"; Filename: "{app}\{#AppExeName}"
Name: "{autoprograms}\{#AppName}\{cm:UninstallProgram,{#AppName}}"; Filename: "{uninstallexe}"
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\{#AppExeName}"; Tasks: desktopicon

[Run]
Filename: "{app}\{#AppExeName}"; Description: "{cm:LaunchProgram,{#StringChange(AppName, '&', '&&')}}"; Flags: nowait postinstall skipifsilent

[Code]
procedure RemoveLegacyInstall(const UninstKey, ExeName, LegacyName: String);
var
  OldDir, ExePath, SmDir: String;
begin
  if not RegQueryStringValue(HKCU, UninstKey, 'InstallLocation', OldDir) then
    Exit;
  if OldDir = '' then
    Exit;

  ExePath := AddBackslash(OldDir) + ExeName;
  if FileExists(ExePath) then
  begin
    if not DeleteFile(ExePath) then
      Exit;
  end;

  DeleteFile(AddBackslash(OldDir) + 'uninstall.exe');
  DeleteFile(AddBackslash(OldDir) + 'unins000.exe');
  DeleteFile(AddBackslash(OldDir) + 'unins000.dat');
  RemoveDir(OldDir);

  SmDir := AddBackslash(ExpandConstant('{userprograms}')) + LegacyName;
  DeleteFile(AddBackslash(SmDir) + LegacyName + '.lnk');
  DeleteFile(AddBackslash(SmDir) + 'Uninstall ' + LegacyName + '.lnk');
  RemoveDir(SmDir);

  RegDeleteKeyIncludingSubkeys(HKCU, UninstKey);
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssInstall then
  begin
    // Remove earlier Transylo and Vukem Tools per-user installs cleanly while
    // leaving user data under %APPDATA% untouched for automatic migration.
    RemoveLegacyInstall(
      'Software\Microsoft\Windows\CurrentVersion\Uninstall\Transylo',
      'transylo.exe',
      'Transylo'
    );
    RemoveLegacyInstall(
      'Software\Microsoft\Windows\CurrentVersion\Uninstall\VukemTools',
      'vukem-tools.exe',
      'Vukem Tools'
    );
  end;
end;
