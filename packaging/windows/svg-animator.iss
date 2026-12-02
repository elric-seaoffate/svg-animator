; SVG Animator Studio — Inno Setup 6 Per-User Windows Installer
; Stage 20-M2: Desktop Distribution and Deployment
;
; Build on Windows via:
;   ISCC.exe /DAppVersion=1.3.0 /DSourceDir=..\..\release\v1.3.0\win-stage packaging\windows\svg-animator.iss
; or run:
;   powershell -ExecutionPolicy Bypass -File scripts\build-windows-installer.ps1 -Version 1.3.0

#ifndef AppVersion
  #define AppVersion "1.3.0"
#endif
#ifndef SourceDir
  #define SourceDir "..\..\release\v1.3.0\win-stage"
#endif
#ifndef OutputDir
  #define OutputDir "..\..\release\v1.3.0"
#endif

#define AppName "SVG Animator Studio"
#define AppPublisher "SVG Animator Studio Contributors"
#define AppURL "https://github.com/elric-seaoffate/svg-animator"
#define AppExeName "svg-animator.exe"
#define AppConsoleExeName "svg-animator-console.exe"
#define AppAssocName "SVG Animator Studio Project"
#define AppAssocExt ".sva"
#define AppAssocKey "SVGAnimatorStudio.sva"

[Setup]
AppId={{8E74A3B2-94D6-4F7C-B8D1-9F6A4A10D201}
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} {#AppVersion}
AppPublisher={#AppPublisher}
AppPublisherURL={#AppURL}
AppSupportURL={#AppURL}
AppUpdatesURL={#AppURL}
; Per-user installation by default (no Administrator / UAC elevation required)
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
DefaultDirName={autopf}\{#AppName}
DefaultGroupName={#AppName}
DisableProgramGroupPage=yes
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
LicenseFile=..\..\LICENSE
SetupIconFile=svg-animator.ico
UninstallDisplayIcon={app}\svg-animator.ico
UninstallDisplayName={#AppName}
OutputDir={#OutputDir}
OutputBaseFilename=SVG-Animator-Studio-{#AppVersion}-setup-x64
Compression=lzma2/ultra64
SolidCompression=yes
WizardStyle=modern
ChangesAssociations=yes
CloseApplications=yes
RestartApplications=no

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked
Name: "associate_sva"; Description: "Associate .sva project files with {#AppName}"; GroupDescription: "File Associations:"

[Dirs]
Name: "{app}\bin"

[Files]
Source: "{#SourceDir}\{#AppExeName}"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\{#AppConsoleExeName}"; DestDir: "{app}"; Flags: ignoreversion
Source: "svg-animator.ico"; DestDir: "{app}"; Flags: ignoreversion
Source: "README-FFMPEG.txt"; DestDir: "{app}\bin"; Flags: ignoreversion
Source: "..\..\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\THIRD_PARTY_NOTICES.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\Windows_Binary_Deployment_Guide.md"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\{#AppName}"; Filename: "{app}\{#AppExeName}"; Parameters: "--mode desktop"; IconFilename: "{app}\svg-animator.ico"; Comment: "Launch SVG Animator Studio"
Name: "{autoprograms}\{#AppName} (Diagnostic Console)"; Filename: "{app}\{#AppConsoleExeName}"; Parameters: "--mode desktop"; IconFilename: "{app}\svg-animator.ico"; Comment: "Launch SVG Animator Studio with diagnostic console output"
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\{#AppExeName}"; Parameters: "--mode desktop"; IconFilename: "{app}\svg-animator.ico"; Tasks: desktopicon

[Registry]
; Per-user (or per-machine if elevated) .sva file association via HKA
Root: HKA; Subkey: "Software\Classes\{#AppAssocExt}\OpenWithProgids"; ValueType: string; ValueName: "{#AppAssocKey}"; ValueData: ""; Flags: uninsdeletevalue; Tasks: associate_sva
Root: HKA; Subkey: "Software\Classes\{#AppAssocKey}"; ValueType: string; ValueName: ""; ValueData: "{#AppAssocName}"; Flags: uninsdeletekey; Tasks: associate_sva
Root: HKA; Subkey: "Software\Classes\{#AppAssocKey}\DefaultIcon"; ValueType: string; ValueName: ""; ValueData: "{app}\svg-animator.ico,0"; Tasks: associate_sva
Root: HKA; Subkey: "Software\Classes\{#AppAssocKey}\shell\open\command"; ValueType: string; ValueName: ""; ValueData: """{app}\{#AppExeName}"" --mode desktop ""%1"""; Tasks: associate_sva

[Run]
Filename: "{app}\{#AppExeName}"; Parameters: "--mode desktop"; Description: "{cm:LaunchProgram,{#StringChange(AppName, '&', '&&')}}"; Flags: nowait postinstall skipifsilent

[Code]
// Preserve user project database (%LOCALAPPDATA%\SVG Animator Studio) and configuration
// (%APPDATA%\SVG Animator Studio) by default on uninstall. Only remove them if the user
// explicitly confirms an interactive opt-in prompt (default: No).
procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  LocalDataDir: string;
  RoamingCfgDir: string;
begin
  if CurUninstallStep = usPostUninstall then
  begin
    LocalDataDir := ExpandConstant('{localappdata}\SVG Animator Studio');
    RoamingCfgDir := ExpandConstant('{userappdata}\SVG Animator Studio');
    if (DirExists(LocalDataDir) or DirExists(RoamingCfgDir)) and (not UninstallSilent) then
    begin
      if MsgBox(
        'Do you also want to delete your saved SVG Animator Studio project database, recovery drafts, and settings?' + #13#10 + #13#10 +
        'Click NO (recommended) to keep all your projects and settings safely on disk.' + #13#10 +
        'Click YES to permanently delete:' + #13#10 +
        '  ' + LocalDataDir + #13#10 +
        '  ' + RoamingCfgDir,
        mbConfirmation, MB_YESNO or MB_DEFBUTTON2) = IDYES then
      begin
        if DirExists(LocalDataDir) then DelTree(LocalDataDir, True, True, True);
        if DirExists(RoamingCfgDir) then DelTree(RoamingCfgDir, True, True, True);
      end;
    end;
  end;
end;
