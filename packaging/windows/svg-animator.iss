; SVG Animator Studio -- Inno Setup 6 Per-User Windows Installer
; Stage 20-M2: Desktop Distribution and Deployment (Option A: Optional FFmpeg via WinGet)
;
; Build on Windows via:
;   ISCC.exe /DAppVersion=1.3.0 /DSourceDir=..\..\release\v1.3.0\win-stage packaging\windows\svg-animator.iss
; or run:
;   powershell -ExecutionPolicy Bypass -File scripts\build-windows-installer.ps1 -Version 1.3.0

#ifndef AppVersion
  #define AppVersion "1.4.0-rc3"
#endif
#ifndef SourceDir
  #define SourceDir "..\..\release\v1.4.0-rc3\win-stage"
#endif
#ifndef OutputDir
  #define OutputDir "..\..\release\v1.4.0-rc3"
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
Name: "{app}\docs\installation"

[Files]
Source: "{#SourceDir}\{#AppExeName}"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\{#AppConsoleExeName}"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\bin\sva-remote.exe"; DestDir: "{app}\bin"; Flags: ignoreversion
Source: "svg-animator.ico"; DestDir: "{app}"; Flags: ignoreversion
Source: "README-FFMPEG.txt"; DestDir: "{app}\bin"; Flags: ignoreversion
Source: "..\..\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\THIRD_PARTY_NOTICES.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\Windows_Binary_Deployment_Guide.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\docs\installation\*.md"; DestDir: "{app}\docs\installation"; Flags: ignoreversion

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
  FFmpegStatusLabel: TNewStaticText;
  FFmpegCheckBox: TNewCheckBox;
  FFmpegChecked: Boolean;
  FFmpegDetectedPath: string;
  FFmpegDetectedVersion: string;

  BrowserPage: TWizardPage;
  BrowserStatusLabel: TNewStaticText;
  BrowserCheckBox: TNewCheckBox;
  BrowserChecked: Boolean;
  BrowserDetectedName: string;
  BrowserDetectedPath: string;
  BrowserDetectedVersion: string;

function HasCmdLineSwitch(const SwitchName: string): Boolean;
var
  I: Integer;
begin
  Result := False;
  for I := 1 to ParamCount do
  begin
    if CompareText(ParamStr(I), SwitchName) = 0 then
    begin
      Result := True;
      Exit;
    end;
  end;
end;

function BoolToJson(const V: Boolean): string;
begin
  if V then Result := 'true' else Result := 'false';
end;

function ProbeFFmpegVersion(const ExePath: string): string;
var
  TmpFile: string;
  ResultCode: Integer;
  Lines: TArrayOfString;
begin
  Result := '';
  if (ExePath = '') or (not FileExists(ExePath)) then
    Exit;
  TmpFile := ExpandConstant('{tmp}\sva_ffver.txt');
  DeleteFile(TmpFile);
  if Exec(ExpandConstant('{cmd}'), '/C ""' + ExePath + '" -version > "' + TmpFile + '" 2>&1"', '', SW_HIDE, ewWaitUntilTerminated, ResultCode) then
  begin
    if (ResultCode = 0) and LoadStringsFromFile(TmpFile, Lines) and (GetArrayLength(Lines) > 0) then
      Result := Trim(Lines[0]);
  end;
  DeleteFile(TmpFile);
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

function FindInstalledFFmpeg(const CheckAppDir: Boolean; var OutVersion: string): string;
var
  LocalAppData: string;
  CommonPF: string;
  Candidate: string;
  Ver: string;
  TmpFile: string;
  ResultCode: Integer;
  Lines: TArrayOfString;
begin
  Result := '';
  OutVersion := '';
  LocalAppData := ExpandConstant('{localappdata}');
  CommonPF := ExpandConstant('{commonpf}');

  // 1. Side-by-side install folder bin\ffmpeg.exe (only after {app} is initialized)
  if CheckAppDir then
  begin
    Candidate := ExpandConstant('{app}\bin\ffmpeg.exe');
    Ver := ProbeFFmpegVersion(Candidate);
    if Ver <> '' then begin Result := Candidate; OutVersion := Ver; Exit; end;
  end;

  // 2. WinGet per-user Links shim & Packages tree (no PATH refresh or reboot needed)
  Candidate := AddBackslash(LocalAppData) + 'Microsoft\WinGet\Links\ffmpeg.exe';
  Ver := ProbeFFmpegVersion(Candidate);
  if Ver <> '' then begin Result := Candidate; OutVersion := Ver; Exit; end;

  Candidate := SearchWinGetPackagesDir(AddBackslash(LocalAppData) + 'Microsoft\WinGet\Packages');
  Ver := ProbeFFmpegVersion(Candidate);
  if Ver <> '' then begin Result := Candidate; OutVersion := Ver; Exit; end;

  // 3. WinGet machine-scope Links shim & Packages tree
  Candidate := AddBackslash(CommonPF) + 'WinGet\Links\ffmpeg.exe';
  Ver := ProbeFFmpegVersion(Candidate);
  if Ver <> '' then begin Result := Candidate; OutVersion := Ver; Exit; end;

  Candidate := SearchWinGetPackagesDir(AddBackslash(CommonPF) + 'WinGet\Packages');
  Ver := ProbeFFmpegVersion(Candidate);
  if Ver <> '' then begin Result := Candidate; OutVersion := Ver; Exit; end;

  // 4. Common system paths
  Candidate := 'C:\ffmpeg\bin\ffmpeg.exe';
  Ver := ProbeFFmpegVersion(Candidate);
  if Ver <> '' then begin Result := Candidate; OutVersion := Ver; Exit; end;

  Candidate := AddBackslash(CommonPF) + 'ffmpeg\bin\ffmpeg.exe';
  Ver := ProbeFFmpegVersion(Candidate);
  if Ver <> '' then begin Result := Candidate; OutVersion := Ver; Exit; end;

  Candidate := ExpandConstant('{commonappdata}\chocolatey\bin\ffmpeg.exe');
  Ver := ProbeFFmpegVersion(Candidate);
  if Ver <> '' then begin Result := Candidate; OutVersion := Ver; Exit; end;

  // 5. System PATH probe
  TmpFile := ExpandConstant('{tmp}\sva_where_ff.txt');
  DeleteFile(TmpFile);
  if Exec(ExpandConstant('{cmd}'), '/C where ffmpeg.exe > "' + TmpFile + '" 2>nul', '', SW_HIDE, ewWaitUntilTerminated, ResultCode) then
  begin
    if (ResultCode = 0) and LoadStringsFromFile(TmpFile, Lines) and (GetArrayLength(Lines) > 0) then
    begin
      Candidate := Trim(Lines[0]);
      Ver := ProbeFFmpegVersion(Candidate);
      if Ver <> '' then begin Result := Candidate; OutVersion := Ver; DeleteFile(TmpFile); Exit; end;
    end;
  end;
  DeleteFile(TmpFile);
end;

function CheckBrowserCandidate(const DisplayName, ExePath: string; var OutName, OutPath, OutVersion: string): Boolean;
var
  Ver: string;
begin
  Result := False;
  if (ExePath <> '') and FileExists(ExePath) then
  begin
    OutName := DisplayName;
    OutPath := ExePath;
    if GetVersionNumbersString(ExePath, Ver) then
      OutVersion := Ver
    else
      OutVersion := 'detected';
    Result := True;
  end;
end;

function FindInstalledBrowser(var OutName, OutPath, OutVersion: string): Boolean;
var
  LocalApp: string;
  PF64: string;
  PF32: string;
begin
  Result := False;
  OutName := '';
  OutPath := '';
  OutVersion := '';
  LocalApp := ExpandConstant('{localappdata}');
  PF64 := ExpandConstant('{commonpf64}');
  PF32 := ExpandConstant('{commonpf32}');

  if CheckBrowserCandidate('Google Chrome', AddBackslash(PF64) + 'Google\Chrome\Application\chrome.exe', OutName, OutPath, OutVersion) then begin Result := True; Exit; end;
  if CheckBrowserCandidate('Google Chrome', AddBackslash(PF32) + 'Google\Chrome\Application\chrome.exe', OutName, OutPath, OutVersion) then begin Result := True; Exit; end;
  if CheckBrowserCandidate('Google Chrome (Per-User)', AddBackslash(LocalApp) + 'Google\Chrome\Application\chrome.exe', OutName, OutPath, OutVersion) then begin Result := True; Exit; end;
  if CheckBrowserCandidate('Microsoft Edge', AddBackslash(PF32) + 'Microsoft\Edge\Application\msedge.exe', OutName, OutPath, OutVersion) then begin Result := True; Exit; end;
  if CheckBrowserCandidate('Microsoft Edge', AddBackslash(PF64) + 'Microsoft\Edge\Application\msedge.exe', OutName, OutPath, OutVersion) then begin Result := True; Exit; end;
  if CheckBrowserCandidate('Brave Browser', AddBackslash(PF64) + 'BraveSoftware\Brave-Browser\Application\brave.exe', OutName, OutPath, OutVersion) then begin Result := True; Exit; end;
  if CheckBrowserCandidate('Brave Browser', AddBackslash(LocalApp) + 'BraveSoftware\Brave-Browser\Application\brave.exe', OutName, OutPath, OutVersion) then begin Result := True; Exit; end;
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

procedure OpenURL(const URL: string);
var
  ErrorCode: Integer;
begin
  ShellExec('open', URL, '', '', SW_SHOWNORMAL, ewNoWait, ErrorCode);
end;

procedure OpenFFmpegLicenseLink(Sender: TObject);
begin
  OpenURL('https://ffmpeg.org/legal.html');
end;

procedure OpenFFmpegHomeLink(Sender: TObject);
begin
  OpenURL('https://ffmpeg.org/');
end;

procedure OpenGyanBuildsLink(Sender: TObject);
begin
  OpenURL('https://www.gyan.dev/ffmpeg/builds/');
end;

procedure OpenChromeTermsLink(Sender: TObject);
begin
  OpenURL('https://www.google.com/chrome/terms');
end;

procedure OpenChromiumLink(Sender: TObject);
begin
  OpenURL('https://www.chromium.org/');
end;

procedure OpenCfTLink(Sender: TObject);
begin
  OpenURL('https://developer.chrome.com/docs/automation-and-testing/chrome-for-testing');
end;

procedure InitializeWizard();
var
  FFInfo: TNewStaticText;
  FFWarn: TNewStaticText;
  FFLink1, FFLink2, FFLink3: TNewStaticText;
  BrInfo: TNewStaticText;
  BrWarn: TNewStaticText;
  BrLink1, BrLink2, BrLink3: TNewStaticText;
begin
  FFmpegChecked := False;
  FFmpegDetectedPath := '';
  FFmpegDetectedVersion := '';
  BrowserChecked := False;
  BrowserDetectedName := '';
  BrowserDetectedPath := '';
  BrowserDetectedVersion := '';

  // =========================================================================
  // Page A -- Optional Component: FFmpeg (always shown during interactive setup)
  // =========================================================================
  FFmpegPage := CreateCustomPage(
    wpSelectTasks,
    'Optional Component: FFmpeg',
    'Video and animated image encoding (independent third-party software).'
  );

  FFInfo := TNewStaticText.Create(FFmpegPage);
  FFInfo.Parent := FFmpegPage.Surface;
  FFInfo.Left := 0;
  FFInfo.Top := 0;
  FFInfo.Width := FFmpegPage.SurfaceWidth;
  FFInfo.WordWrap := True;
  FFInfo.AutoSize := True;
  FFInfo.Caption :=
    'FFmpeg provides media encoding capabilities used by SVG Animator Studio for MP4/MPEG, Animated WebP, and APNG exports.' + #13#10 +
    'Package: WinGet "Gyan.FFmpeg" (Publisher: Gyan Doshi) | License: GNU GPL v3.0 (full build including libx264; NOT LGPL-only).';

  FFmpegStatusLabel := TNewStaticText.Create(FFmpegPage);
  FFmpegStatusLabel.Parent := FFmpegPage.Surface;
  FFmpegStatusLabel.Left := 0;
  FFmpegStatusLabel.Top := FFInfo.Top + FFInfo.Height + 8;
  FFmpegStatusLabel.Width := FFmpegPage.SurfaceWidth;
  FFmpegStatusLabel.Height := 34;
  FFmpegStatusLabel.WordWrap := True;
  FFmpegStatusLabel.AutoSize := False;
  FFmpegStatusLabel.Font.Style := [fsBold];
  FFmpegStatusLabel.Caption := 'Detected FFmpeg: Checking...';

  FFWarn := TNewStaticText.Create(FFmpegPage);
  FFWarn.Parent := FFmpegPage.Surface;
  FFWarn.Left := 0;
  FFWarn.Top := FFmpegStatusLabel.Top + FFmpegStatusLabel.Height + 6;
  FFWarn.Width := FFmpegPage.SurfaceWidth;
  FFWarn.WordWrap := True;
  FFWarn.AutoSize := True;
  FFWarn.Caption :=
    'If FFmpeg is not installed or cannot be detected, MP4/MPEG video export, Animated WebP export and APNG export will be disabled. ' +
    'You can continue using SVG Animator Studio without these export features.';

  FFLink1 := TNewStaticText.Create(FFmpegPage);
  FFLink1.Parent := FFmpegPage.Surface;
  FFLink1.Left := 0;
  FFLink1.Top := FFWarn.Top + FFWarn.Height + 8;
  FFLink1.Caption := 'FFmpeg Legal & License Terms: https://ffmpeg.org/legal.html';
  FFLink1.Font.Color := clBlue;
  FFLink1.Font.Style := [fsUnderline];
  FFLink1.Cursor := crHand;
  FFLink1.OnClick := @OpenFFmpegLicenseLink;

  FFLink2 := TNewStaticText.Create(FFmpegPage);
  FFLink2.Parent := FFmpegPage.Surface;
  FFLink2.Left := 0;
  FFLink2.Top := FFLink1.Top + FFLink1.Height + 3;
  FFLink2.Caption := 'FFmpeg Project & Source Code: https://ffmpeg.org/';
  FFLink2.Font.Color := clBlue;
  FFLink2.Font.Style := [fsUnderline];
  FFLink2.Cursor := crHand;
  FFLink2.OnClick := @OpenFFmpegHomeLink;

  FFLink3 := TNewStaticText.Create(FFmpegPage);
  FFLink3.Parent := FFmpegPage.Surface;
  FFLink3.Left := 0;
  FFLink3.Top := FFLink2.Top + FFLink2.Height + 3;
  FFLink3.Caption := 'Gyan.FFmpeg Build & Source Info (GPL-3.0): https://www.gyan.dev/ffmpeg/builds/';
  FFLink3.Font.Color := clBlue;
  FFLink3.Font.Style := [fsUnderline];
  FFLink3.Cursor := crHand;
  FFLink3.OnClick := @OpenGyanBuildsLink;

  FFmpegCheckBox := TNewCheckBox.Create(FFmpegPage);
  FFmpegCheckBox.Parent := FFmpegPage.Surface;
  FFmpegCheckBox.Left := 0;
  FFmpegCheckBox.Top := FFLink3.Top + FFLink3.Height + 12;
  FFmpegCheckBox.Width := FFmpegPage.SurfaceWidth;
  FFmpegCheckBox.Caption := 'Download and install FFmpeg';
  // Never preselected; requires explicit user opt-in
  FFmpegCheckBox.Checked := False;

  // =========================================================================
  // Page B -- Optional Component: Headless Browser (always shown during setup)
  // =========================================================================
  BrowserPage := CreateCustomPage(
    FFmpegPage.ID,
    'Optional Component: Headless Browser',
    'Chrome/Chromium-based animation frame rendering (independent third-party software).'
  );

  BrInfo := TNewStaticText.Create(BrowserPage);
  BrInfo.Parent := BrowserPage.Surface;
  BrInfo.Left := 0;
  BrInfo.Top := 0;
  BrInfo.Width := BrowserPage.SurfaceWidth;
  BrInfo.WordWrap := True;
  BrInfo.AutoSize := True;
  BrInfo.Caption :=
    'A supported Chrome/Chromium-based browser is used to render animations for preview and media export. Existing compatible browsers (Edge, Chrome, Brave, Chromium) are reused automatically.' + #13#10 +
    'Optional Download: WinGet "Google.Chrome.EXE" (per-user, Publisher: Google LLC) | Governed by Google Chrome Terms of Service (proprietary build; NOT Chromium BSD-only or Apache-2.0).';

  BrowserStatusLabel := TNewStaticText.Create(BrowserPage);
  BrowserStatusLabel.Parent := BrowserPage.Surface;
  BrowserStatusLabel.Left := 0;
  BrowserStatusLabel.Top := BrInfo.Top + BrInfo.Height + 8;
  BrowserStatusLabel.Width := BrowserPage.SurfaceWidth;
  BrowserStatusLabel.Height := 34;
  BrowserStatusLabel.WordWrap := True;
  BrowserStatusLabel.AutoSize := False;
  BrowserStatusLabel.Font.Style := [fsBold];
  BrowserStatusLabel.Caption := 'Detected Compatible Browser: Checking...';

  BrWarn := TNewStaticText.Create(BrowserPage);
  BrWarn.Parent := BrowserPage.Surface;
  BrWarn.Left := 0;
  BrWarn.Top := BrowserStatusLabel.Top + BrowserStatusLabel.Height + 6;
  BrWarn.Width := BrowserPage.SurfaceWidth;
  BrWarn.WordWrap := True;
  BrWarn.AutoSize := True;
  BrWarn.Caption :=
    'If a compatible rendering browser is unavailable, browser-dependent rendering and exports will be disabled. ' +
    'You may install or configure a compatible browser later.';

  BrLink1 := TNewStaticText.Create(BrowserPage);
  BrLink1.Parent := BrowserPage.Surface;
  BrLink1.Left := 0;
  BrLink1.Top := BrWarn.Top + BrWarn.Height + 8;
  BrLink1.Caption := 'Google Chrome Terms of Service: https://www.google.com/chrome/terms';
  BrLink1.Font.Color := clBlue;
  BrLink1.Font.Style := [fsUnderline];
  BrLink1.Cursor := crHand;
  BrLink1.OnClick := @OpenChromeTermsLink;

  BrLink2 := TNewStaticText.Create(BrowserPage);
  BrLink2.Parent := BrowserPage.Surface;
  BrLink2.Left := 0;
  BrLink2.Top := BrLink1.Top + BrLink1.Height + 3;
  BrLink2.Caption := 'Chromium Open-Source Project: https://www.chromium.org/';
  BrLink2.Font.Color := clBlue;
  BrLink2.Font.Style := [fsUnderline];
  BrLink2.Cursor := crHand;
  BrLink2.OnClick := @OpenChromiumLink;

  BrLink3 := TNewStaticText.Create(BrowserPage);
  BrLink3.Parent := BrowserPage.Surface;
  BrLink3.Left := 0;
  BrLink3.Top := BrLink2.Top + BrLink2.Height + 3;
  BrLink3.Caption := 'Chrome for Testing Info: https://developer.chrome.com/docs/automation-and-testing/chrome-for-testing';
  BrLink3.Font.Color := clBlue;
  BrLink3.Font.Style := [fsUnderline];
  BrLink3.Cursor := crHand;
  BrLink3.OnClick := @OpenCfTLink;

  BrowserCheckBox := TNewCheckBox.Create(BrowserPage);
  BrowserCheckBox.Parent := BrowserPage.Surface;
  BrowserCheckBox.Left := 0;
  BrowserCheckBox.Top := BrLink3.Top + BrLink3.Height + 12;
  BrowserCheckBox.Width := BrowserPage.SurfaceWidth;
  BrowserCheckBox.Caption := 'Download and install the required headless browser';
  // Never preselected; requires explicit user opt-in
  BrowserCheckBox.Checked := False;
end;

procedure CurPageChanged(CurPageID: Integer);
begin
  // Probe FFmpeg when Page A opens (after wpSelectDir so {app} is initialized).
  // Page A is ALWAYS displayed during interactive installation.
  if CurPageID = FFmpegPage.ID then
  begin
    if not FFmpegChecked then
    begin
      FFmpegDetectedPath := FindInstalledFFmpeg(True, FFmpegDetectedVersion);
      FFmpegChecked := True;
    end;
    if FFmpegDetectedPath <> '' then
      FFmpegStatusLabel.Caption := 'Detected FFmpeg (will be reused if unchecked): ' + FFmpegDetectedVersion + #13#10 + 'Location: ' + FFmpegDetectedPath
    else
      FFmpegStatusLabel.Caption := 'Detected FFmpeg: Not detected on this system.';
  end;

  // Probe compatible browser when Page B opens.
  // Page B is ALWAYS displayed during interactive installation.
  if CurPageID = BrowserPage.ID then
  begin
    if not BrowserChecked then
    begin
      FindInstalledBrowser(BrowserDetectedName, BrowserDetectedPath, BrowserDetectedVersion);
      BrowserChecked := True;
    end;
    if BrowserDetectedPath <> '' then
      BrowserStatusLabel.Caption := 'Detected Browser (will be reused if unchecked): ' + BrowserDetectedName + ' (' + BrowserDetectedVersion + ')' + #13#10 + 'Location: ' + BrowserDetectedPath
    else
      BrowserStatusLabel.Caption := 'Detected Compatible Browser: Not detected on this system.';
  end;
end;

procedure RecordInstallChoices(const WantFFmpeg, WantBrowser: Boolean);
var
  DataDir: string;
  ChoicesFile: string;
  Json: string;
begin
  DataDir := ExpandConstant('{localappdata}\SVG Animator Studio');
  ForceDirectories(DataDir);
  ChoicesFile := AddBackslash(DataDir) + 'install-choices.json';
  Json :=
    '{' + #13#10 +
    '  "appVersion": "{#AppVersion}",' + #13#10 +
    '  "ffmpegDetected": ' + BoolToJson(FFmpegDetectedPath <> '') + ',' + #13#10 +
    '  "ffmpegDownloadRequested": ' + BoolToJson(WantFFmpeg) + ',' + #13#10 +
    '  "browserDetected": ' + BoolToJson(BrowserDetectedPath <> '') + ',' + #13#10 +
    '  "browserDownloadRequested": ' + BoolToJson(WantBrowser) + #13#10 +
    '}' + #13#10;
  SaveStringToFile(ChoicesFile, Json, False);
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  WantFFmpeg: Boolean;
  WantBrowser: Boolean;
  WinGetExe: string;
  ResultCode: Integer;
  VerifiedFFmpeg: string;
  VerifiedVer: string;
  VerifiedBrName, VerifiedBrPath, VerifiedBrVer: string;
  WinGetArgs: string;
begin
  if CurStep <> ssPostInstall then
    Exit;

  if not FFmpegChecked then
  begin
    FFmpegDetectedPath := FindInstalledFFmpeg(True, FFmpegDetectedVersion);
    FFmpegChecked := True;
  end;
  if not BrowserChecked then
  begin
    FindInstalledBrowser(BrowserDetectedName, BrowserDetectedPath, BrowserDetectedVersion);
    BrowserChecked := True;
  end;

  // Unattended installs default to NO third-party downloads unless explicit opt-in switches are passed.
  if WizardSilent then
  begin
    WantFFmpeg := HasCmdLineSwitch('/INSTALL_FFMPEG');
    WantBrowser := HasCmdLineSwitch('/INSTALL_BROWSER');
  end
  else
  begin
    WantFFmpeg := Assigned(FFmpegCheckBox) and FFmpegCheckBox.Checked;
    WantBrowser := Assigned(BrowserCheckBox) and BrowserCheckBox.Checked;
  end;

  RecordInstallChoices(WantFFmpeg, WantBrowser);

  if (not WantFFmpeg) and (not WantBrowser) then
    Exit;

  WinGetExe := FindWinGetExecutable();
  if WinGetExe = '' then
  begin
    if not WizardSilent then
      MsgBox(
        'Windows Package Manager (winget) was not found on this system.' + #13#10 + #13#10 +
        'SVG Animator Studio has been installed and is ready to use. Unavailable media export features will be clearly disabled until dependencies are installed.' + #13#10 + #13#10 +
        'You can install dependencies later from PowerShell or see Windows_Binary_Deployment_Guide.md.',
        mbInformation, MB_OK);
    Exit;
  end;

  if WantFFmpeg then
  begin
    WizardForm.StatusLabel.Caption := 'Installing optional FFmpeg (Gyan.FFmpeg) via Windows Package Manager...';
    WizardForm.FilenameLabel.Caption := 'Follow any WinGet prompts in the progress window.';
    WizardForm.Update;

    WinGetArgs := 'install --exact --id Gyan.FFmpeg --source winget';
    if Exec(WinGetExe, WinGetArgs, '', SW_SHOWNORMAL, ewWaitUntilTerminated, ResultCode) then
    begin
      WizardForm.StatusLabel.Caption := 'Verifying installed FFmpeg executable...';
      WizardForm.FilenameLabel.Caption := '';
      WizardForm.Update;

      VerifiedFFmpeg := FindInstalledFFmpeg(True, VerifiedVer);
      if VerifiedFFmpeg <> '' then
      begin
        if not WizardSilent then
          MsgBox(
            'FFmpeg was installed and verified successfully:' + #13#10 +
            '  ' + VerifiedVer + #13#10 +
            '  ' + VerifiedFFmpeg + #13#10 + #13#10 +
            'Studio will detect this installation immediately (no reboot required).',
            mbInformation, MB_OK);
      end
      else
      begin
        if not WizardSilent then
          MsgBox(
            'WinGet finished (exit code ' + IntToStr(ResultCode) + '), but a working ffmpeg.exe could not be verified.' + #13#10 + #13#10 +
            'SVG Animator Studio is installed and ready to use. MP4/WebP/APNG exports will remain disabled until FFmpeg is installed:' + #13#10 +
            '  winget install --exact --id Gyan.FFmpeg --source winget',
            mbInformation, MB_OK);
      end;
    end
    else
    begin
      if not WizardSilent then
        MsgBox('Could not launch Windows Package Manager (winget) to install FFmpeg. SVG Animator Studio installation completed normally.', mbInformation, MB_OK);
    end;
  end;

  if WantBrowser then
  begin
    WizardForm.StatusLabel.Caption := 'Installing optional rendering browser (Google.Chrome.EXE) via Windows Package Manager...';
    WizardForm.FilenameLabel.Caption := 'Follow any WinGet prompts in the progress window.';
    WizardForm.Update;

    WinGetArgs := 'install --exact --id Google.Chrome.EXE --scope user --source winget';
    if Exec(WinGetExe, WinGetArgs, '', SW_SHOWNORMAL, ewWaitUntilTerminated, ResultCode) then
    begin
      WizardForm.StatusLabel.Caption := 'Verifying installed rendering browser...';
      WizardForm.FilenameLabel.Caption := '';
      WizardForm.Update;

      if FindInstalledBrowser(VerifiedBrName, VerifiedBrPath, VerifiedBrVer) then
      begin
        if not WizardSilent then
          MsgBox(
            'Compatible rendering browser verified successfully:' + #13#10 +
            '  ' + VerifiedBrName + ' (' + VerifiedBrVer + ')' + #13#10 +
            '  ' + VerifiedBrPath,
            mbInformation, MB_OK);
      end
      else
      begin
        if not WizardSilent then
          MsgBox(
            'WinGet finished (exit code ' + IntToStr(ResultCode) + '), but a compatible rendering browser could not be verified.' + #13#10 + #13#10 +
            'SVG Animator Studio is installed and ready to use. Browser-dependent exports will remain disabled until a compatible browser is installed:' + #13#10 +
            '  winget install --exact --id Google.Chrome.EXE --scope user --source winget',
            mbInformation, MB_OK);
      end;
    end
    else
    begin
      if not WizardSilent then
        MsgBox('Could not launch Windows Package Manager (winget) to install the rendering browser. SVG Animator Studio installation completed normally.', mbInformation, MB_OK);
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
