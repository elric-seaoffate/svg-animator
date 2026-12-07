; SVG Animator Studio -- Inno Setup 6 Per-User Windows Installer
; Stage 20-M2: Desktop Distribution and Deployment (Option A: Optional FFmpeg via WinGet)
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
var
  FFmpegPage: TWizardPage;
  FFmpegCheckBox: TNewCheckBox;
  FFmpegChecked: Boolean;
  FFmpegAlreadyFound: Boolean;
  FFmpegDetectedPath: string;

function VerifyFFmpegExecutable(const ExePath: string): Boolean;
var
  ResultCode: Integer;
begin
  Result := False;
  if (ExePath = '') or (not FileExists(ExePath)) then
    Exit;
  if Exec(ExePath, '-version', '', SW_HIDE, ewWaitUntilTerminated, ResultCode) then
    Result := (ResultCode = 0);
end;

function SearchWinGetPackagesDir(const PkgRoot: string): string;
var
  FindPkg: TFindRec;
  FindSub: TFindRec;
  Candidate: string;
begin
  Result := '';
  if (PkgRoot = '') or (not DirExists(PkgRoot)) then
    Exit;
  if FindFirst(PkgRoot + '\Gyan.FFmpeg_*', FindPkg) then
  begin
    try
      repeat
        if (FindPkg.Attributes and FILE_ATTRIBUTE_DIRECTORY) <> 0 then
        begin
          Candidate := PkgRoot + '\' + FindPkg.Name + '\bin\ffmpeg.exe';
          if FileExists(Candidate) then begin Result := Candidate; Exit; end;
          if FindFirst(PkgRoot + '\' + FindPkg.Name + '\*', FindSub) then
          begin
            try
              repeat
                if ((FindSub.Attributes and FILE_ATTRIBUTE_DIRECTORY) <> 0) and
                   (FindSub.Name <> '.') and (FindSub.Name <> '..') then
                begin
                  Candidate := PkgRoot + '\' + FindPkg.Name + '\' + FindSub.Name + '\bin\ffmpeg.exe';
                  if FileExists(Candidate) then begin Result := Candidate; Exit; end;
                end;
              until not FindNext(FindSub);
            finally
              FindClose(FindSub);
            end;
          end;
        end;
      until not FindNext(FindPkg);
    finally
      FindClose(FindPkg);
    end;
  end;
end;

function FindInstalledFFmpeg(const CheckAppDir: Boolean): string;
var
  LocalAppData: string;
  CommonPF: string;
  Candidate: string;
  ResultCode: Integer;
begin
  Result := '';
  LocalAppData := ExpandConstant('{localappdata}');
  CommonPF := ExpandConstant('{commonpf}');

  // 1. Side-by-side install folder bin\ffmpeg.exe (only after {app} is initialized)
  if CheckAppDir then
  begin
    Candidate := ExpandConstant('{app}\bin\ffmpeg.exe');
    if VerifyFFmpegExecutable(Candidate) then begin Result := Candidate; Exit; end;
  end;

  // 2. WinGet per-user Links shim & Packages tree (no PATH refresh or reboot needed)
  Candidate := AddBackslash(LocalAppData) + 'Microsoft\WinGet\Links\ffmpeg.exe';
  if VerifyFFmpegExecutable(Candidate) then begin Result := Candidate; Exit; end;

  Candidate := SearchWinGetPackagesDir(AddBackslash(LocalAppData) + 'Microsoft\WinGet\Packages');
  if VerifyFFmpegExecutable(Candidate) then begin Result := Candidate; Exit; end;

  // 3. WinGet machine-scope Links shim & Packages tree
  Candidate := AddBackslash(CommonPF) + 'WinGet\Links\ffmpeg.exe';
  if VerifyFFmpegExecutable(Candidate) then begin Result := Candidate; Exit; end;

  Candidate := SearchWinGetPackagesDir(AddBackslash(CommonPF) + 'WinGet\Packages');
  if VerifyFFmpegExecutable(Candidate) then begin Result := Candidate; Exit; end;

  // 4. Common system paths
  Candidate := 'C:\ffmpeg\bin\ffmpeg.exe';
  if VerifyFFmpegExecutable(Candidate) then begin Result := Candidate; Exit; end;

  Candidate := AddBackslash(CommonPF) + 'ffmpeg\bin\ffmpeg.exe';
  if VerifyFFmpegExecutable(Candidate) then begin Result := Candidate; Exit; end;

  Candidate := ExpandConstant('{commonappdata}\chocolatey\bin\ffmpeg.exe');
  if VerifyFFmpegExecutable(Candidate) then begin Result := Candidate; Exit; end;

  // 5. System PATH probe
  if Exec(ExpandConstant('{cmd}'), '/C where ffmpeg.exe >nul 2>&1 && ffmpeg.exe -version >nul 2>&1', '', SW_HIDE, ewWaitUntilTerminated, ResultCode) then
  begin
    if ResultCode = 0 then
    begin
      Result := 'ffmpeg.exe (PATH)';
      Exit;
    end;
  end;
end;

function FindWinGetExecutable(): string;
var
  Candidate: string;
  ResultCode: Integer;
begin
  Result := '';
  Candidate := ExpandConstant('{localappdata}\Microsoft\WindowsApps\winget.exe');
  if FileExists(Candidate) then begin Result := Candidate; Exit; end;
  if Exec(ExpandConstant('{cmd}'), '/C where winget.exe >nul 2>&1', '', SW_HIDE, ewWaitUntilTerminated, ResultCode) then
  begin
    if ResultCode = 0 then
      Result := 'winget.exe';
  end;
end;

procedure OpenFFmpegLicenseLink(Sender: TObject);
var
  ErrorCode: Integer;
begin
  ShellExec('open', 'https://ffmpeg.org/legal.html', '', '', SW_SHOWNORMAL, ewNoWait, ErrorCode);
end;

procedure OpenGyanBuildsLink(Sender: TObject);
var
  ErrorCode: Integer;
begin
  ShellExec('open', 'https://www.gyan.dev/ffmpeg/builds/', '', '', SW_SHOWNORMAL, ewNoWait, ErrorCode);
end;

procedure InitializeWizard();
var
  InfoLabel: TNewStaticText;
  LicenseLink: TNewStaticText;
  GyanLink: TNewStaticText;
begin
  FFmpegChecked := False;
  FFmpegAlreadyFound := False;
  FFmpegDetectedPath := '';

  FFmpegPage := CreateCustomPage(
    wpSelectTasks,
    'Optional Media Export Dependency (FFmpeg)',
    'Choose whether to install third-party FFmpeg for video and animated image exports.'
  );

  InfoLabel := TNewStaticText.Create(FFmpegPage);
  InfoLabel.Parent := FFmpegPage.Surface;
  InfoLabel.Left := 0;
  InfoLabel.Top := 0;
  InfoLabel.Width := FFmpegPage.SurfaceWidth;
  InfoLabel.WordWrap := True;
  InfoLabel.AutoSize := True;
  InfoLabel.Caption :=
    'FFmpeg is independent, third-party open-source software (not bundled with SVG Animator Studio).' + #13#10 + #13#10 +
    '  - Enables MP4, Animated WebP, APNG, Draft Preview, and audio exports.' + #13#10 +
    '  - SVG Animator Studio works without FFmpeg for drawing, SVG, Still PNG/JPEG/WebP, Standalone HTML, Interactive Presentations, and .sva projects.' + #13#10 +
    '  - Installation requires an active internet connection and uses Windows Package Manager (WinGet) to install package "Gyan.FFmpeg" (GPL-3.0 build).' + #13#10 +
    '  - FFmpeg is subject to its own open-source licensing terms.';

  LicenseLink := TNewStaticText.Create(FFmpegPage);
  LicenseLink.Parent := FFmpegPage.Surface;
  LicenseLink.Left := 0;
  LicenseLink.Top := InfoLabel.Top + InfoLabel.Height + 10;
  LicenseLink.Caption := 'FFmpeg Licensing Information: https://ffmpeg.org/legal.html';
  LicenseLink.Font.Color := clBlue;
  LicenseLink.Font.Style := [fsUnderline];
  LicenseLink.Cursor := crHand;
  LicenseLink.OnClick := @OpenFFmpegLicenseLink;

  GyanLink := TNewStaticText.Create(FFmpegPage);
  GyanLink.Parent := FFmpegPage.Surface;
  GyanLink.Left := 0;
  GyanLink.Top := LicenseLink.Top + LicenseLink.Height + 4;
  GyanLink.Caption := 'WinGet Package Gyan.FFmpeg (GPL-3.0): https://www.gyan.dev/ffmpeg/builds/';
  GyanLink.Font.Color := clBlue;
  GyanLink.Font.Style := [fsUnderline];
  GyanLink.Cursor := crHand;
  GyanLink.OnClick := @OpenGyanBuildsLink;

  FFmpegCheckBox := TNewCheckBox.Create(FFmpegPage);
  FFmpegCheckBox.Parent := FFmpegPage.Surface;
  FFmpegCheckBox.Left := 0;
  FFmpegCheckBox.Top := GyanLink.Top + GyanLink.Height + 16;
  FFmpegCheckBox.Width := FFmpegPage.SurfaceWidth;
  FFmpegCheckBox.Caption := 'Install FFmpeg for video and animated image exports';
  // Require an affirmative user choice (unchecked by default)
  FFmpegCheckBox.Checked := False;
end;

function ShouldSkipPage(PageID: Integer): Boolean;
begin
  Result := False;
  // Probe FFmpeg once after wpSelectDir so {app} is initialized, and skip the page if already usable
  if PageID = FFmpegPage.ID then
  begin
    if not FFmpegChecked then
    begin
      FFmpegDetectedPath := FindInstalledFFmpeg(True);
      FFmpegAlreadyFound := (FFmpegDetectedPath <> '');
      FFmpegChecked := True;
    end;
    Result := FFmpegAlreadyFound;
  end;
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  WinGetExe: string;
  ResultCode: Integer;
  VerifiedFFmpeg: string;
begin
  if (CurStep = ssPostInstall) and (not FFmpegAlreadyFound) and Assigned(FFmpegCheckBox) and FFmpegCheckBox.Checked then
  begin
    WinGetExe := FindWinGetExecutable();
    if WinGetExe = '' then
    begin
      if not WizardSilent then
        MsgBox(
          'Windows Package Manager (winget) was not found on this system.' + #13#10 + #13#10 +
          'SVG Animator Studio has been installed and is ready to use for SVG, HTML, Still, and Presentation workflows.' + #13#10 + #13#10 +
          'To enable MP4/WebP/APNG exports later, install App Installer (winget) from Microsoft Store or place ffmpeg.exe in:' + #13#10 +
          '  ' + ExpandConstant('{app}\bin\ffmpeg.exe'),
          mbInformation, MB_OK);
      Exit;
    end;

    WizardForm.StatusLabel.Caption := 'Installing optional FFmpeg (Gyan.FFmpeg) via Windows Package Manager...';
    WizardForm.FilenameLabel.Caption := 'Follow any WinGet prompts in the progress window.';
    WizardForm.Update;

    // Run WinGet visibly so progress and any license/source prompts are transparent to the user.
    // Do not blindly auto-accept third-party agreements silently.
    // Gyan.FFmpeg is a portable WinGet package (per-user by default without requiring elevation).
    if Exec(WinGetExe, 'install --exact --id Gyan.FFmpeg --source winget', '', SW_SHOWNORMAL, ewWaitUntilTerminated, ResultCode) then
    begin
      WizardForm.StatusLabel.Caption := 'Verifying installed FFmpeg executable...';
      WizardForm.FilenameLabel.Caption := '';
      WizardForm.Update;

      VerifiedFFmpeg := FindInstalledFFmpeg(True);
      if VerifiedFFmpeg <> '' then
      begin
        if not WizardSilent then
          MsgBox(
            'FFmpeg was installed and verified successfully:' + #13#10 +
            '  ' + VerifiedFFmpeg + #13#10 + #13#10 +
            'MP4, Animated WebP, APNG, and Draft Preview exports are ready to use immediately (no reboot required).',
            mbInformation, MB_OK);
      end
      else
      begin
        if not WizardSilent then
          MsgBox(
            'WinGet finished (exit code ' + IntToStr(ResultCode) + '), but a working ffmpeg.exe could not be verified.' + #13#10 + #13#10 +
            'SVG Animator Studio is installed and ready to use for ordinary SVG, HTML, Still, and Presentation workflows.' + #13#10 + #13#10 +
            'If WinGet was cancelled, lacked internet access, or prompted for unexpected elevation, you can install FFmpeg later via PowerShell:' + #13#10 +
            '  winget install --exact --id Gyan.FFmpeg' + #13#10 +
            'or place ffmpeg.exe in ' + ExpandConstant('{app}\bin\ffmpeg.exe') + '.',
            mbInformation, MB_OK);
      end;
    end
    else
    begin
      if not WizardSilent then
        MsgBox(
          'Could not launch Windows Package Manager (winget) to install FFmpeg.' + #13#10 + #13#10 +
          'SVG Animator Studio installation completed normally. See Windows_Binary_Deployment_Guide.md for manual FFmpeg setup.',
          mbInformation, MB_OK);
    end;
  end;
end;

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
