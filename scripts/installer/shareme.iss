; shareme Windows 安装包（Inno Setup 6）
; 构建入口：scripts/build-installer.ps1
; 按用户安装，无需管理员权限；安装前检测 WebView2 运行时。

#ifndef MyAppVersion
  #define MyAppVersion "0.1.0"
#endif

#define MyAppName "shareme"

[Setup]
AppId={{8F1B6C42-3D7A-4E59-9C2B-6A4D8E0F1A73}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppPublisher=shareme
DefaultDirName={localappdata}\Programs\shareme
DefaultGroupName=shareme
SetupIconFile=..\windows\app.ico
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir=..\..\backend\build\installer
OutputBaseFilename=shareme-setup-{#MyAppVersion}
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
CloseApplications=yes
UninstallDisplayIcon={app}\shareme.exe

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
Source: "..\..\backend\build\bin\shareme.exe"; DestDir: "{app}"; Flags: ignoreversion
#if FileExists(SourcePath + "..\..\backend\build\installer\cache\MicrosoftEdgeWebView2Setup.exe")
  #ifndef SHAREME_SKIP_WEBVIEW2_BUNDLE
Source: "..\..\backend\build\installer\cache\MicrosoftEdgeWebView2Setup.exe"; DestDir: "{tmp}"
  #endif
#endif

[Icons]
Name: "{group}\shareme"; Filename: "{app}\shareme.exe"
Name: "{group}\{cm:UninstallProgram,shareme}"; Filename: "{uninstallexe}"
Name: "{userdesktop}\shareme"; Filename: "{app}\shareme.exe"; Tasks: desktopicon

[Run]
Filename: "{app}\shareme.exe"; Description: "{cm:LaunchProgram,shareme}"; Flags: nowait postinstall skipifsilent

[Code]
const
  WebView2ClientGuid = '{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}';
  WebView2DownloadUrl = 'https://developer.microsoft.com/microsoft-edge/webview2/';

function RegWebView2ValueExists(RootKey: Integer): Boolean;
var
  Version: String;
begin
  // Microsoft documents pv=0.0.0.0 as "runtime not installed".
  Result := RegQueryStringValue(RootKey,
    'SOFTWARE\Microsoft\EdgeUpdate\Clients\' + WebView2ClientGuid, 'pv', Version)
    and (Version <> '') and (Version <> '0.0.0.0');
end;

function WebView2RegistryPresent(): Boolean;
begin
  Result := (
    RegWebView2ValueExists(HKLM32) or
    RegWebView2ValueExists(HKLM64) or
    RegWebView2ValueExists(HKCU)
  );
end;

function WebView2Missing(): Boolean;
begin
#ifdef SHAREME_TEST_FORCE_WEBVIEW2_MISSING
  Log('WebView2 test hook: forcing missing runtime');
  Result := True;
#else
  Result := not WebView2RegistryPresent();
#endif
end;

procedure EnsureWebView2();
var
  ResultCode: Integer;
  Bootstrapper: String;
begin
  if not WebView2Missing() then
  begin
    Log('WebView2 runtime detected; skipping bootstrapper');
    exit;
  end;

  Bootstrapper := ExpandConstant('{tmp}\MicrosoftEdgeWebView2Setup.exe');
  if FileExists(Bootstrapper) then
  begin
    Log('WebView2 runtime missing; installing bundled bootstrapper');
    if not Exec(Bootstrapper, '/silent /install', '', SW_HIDE,
      ewWaitUntilTerminated, ResultCode) then
      Log('WebView2 bootstrapper failed to start')
    else
      Log(Format('WebView2 bootstrapper exited with code %d', [ResultCode]));
    // The bootstrapper can exit non-zero when the runtime is already present
    // (e.g. machine-wide installs), so verify the registry instead of the code.
    if WebView2RegistryPresent() then
      Log('WebView2 runtime present after bootstrapper')
    else
    begin
      Log('WebView2 runtime still missing after bootstrapper');
      MsgBox('WebView2 运行时安装失败，请手动安装后重新启动 shareme。', mbError, MB_OK);
    end;
  end
  else
  begin
    Log('WebView2 runtime missing and bootstrapper not bundled');
    if MsgBox('未检测到 Microsoft Edge WebView2 运行时，shareme 需要它才能启动。'
      + #13#10 + '是否打开下载页面？', mbConfirmation, MB_YESNO) = IDYES then
      ShellExec('open', WebView2DownloadUrl, '', '', SW_SHOWNORMAL, ewNoWait, ResultCode);
  end;
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssPostInstall then
    EnsureWebView2();
end;
