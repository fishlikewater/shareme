; shareme Windows 安装包（Inno Setup 6）
; 构建入口：scripts/build-installer.ps1
; 按用户安装，无需管理员权限；应用为 Go 原生单文件，无运行时依赖。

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
OutputDir=..\..\dist\installer
OutputBaseFilename=shareme-setup-{#MyAppVersion}
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
CloseApplications=yes
UninstallDisplayIcon={app}\shareme.exe

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
Source: "..\..\dist\bin\shareme.exe"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\shareme"; Filename: "{app}\shareme.exe"
Name: "{group}\{cm:UninstallProgram,shareme}"; Filename: "{uninstallexe}"
Name: "{userdesktop}\shareme"; Filename: "{app}\shareme.exe"; Tasks: desktopicon

[Run]
Filename: "{app}\shareme.exe"; Description: "{cm:LaunchProgram,shareme}"; Flags: nowait postinstall
