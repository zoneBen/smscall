; SMSCall Windows 安装脚本（Inno Setup 6）
; 构建时通过 /DMyAppVersion=1.0.0 传入版本号

#ifndef MyAppVersion
  #define MyAppVersion "dev"
#endif

#define MyAppName "SMSCall"
#define MyAppExeName "smscall.exe"
#define MyAppPublisher "zoneBen"
#define MyAppURL "https://github.com/zoneBen/smscall"

[Setup]
AppId={{8D7B9C1E-4E2A-4D6F-9B3E-5C1A2F7D8E90}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppVerName={#MyAppName} {#MyAppVersion}
AppPublisher={#MyAppPublisher}
AppPublisherURL={#MyAppURL}
AppSupportURL={#MyAppURL}
DefaultDirName={autopf}\smscall
DefaultGroupName={#MyAppName}
DisableProgramGroupPage=yes
OutputDir=..\..\dist\windows
OutputBaseFilename=smscall-{#MyAppVersion}-windows-amd64-setup
Compression=lzma2/max
SolidCompression=yes
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
PrivilegesRequired=admin
WizardStyle=modern
UninstallDisplayName={#MyAppName}
UninstallDisplayIcon={app}\{#MyAppExeName}
CloseApplications=yes

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Dirs]
Name: "{app}\config"
Name: "{app}\data"
Name: "{app}\logs"

[Files]
Source: "..\..\dist\windows\{#MyAppExeName}"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\config.json"; DestDir: "{app}\config"; DestName: "config.json"; Flags: onlyifdoesntexist

[Run]
Filename: "{app}\{#MyAppExeName}"; Parameters: "-service install"; StatusMsg: "正在安装 SMSCall 服务..."; Flags: runhidden waituntilterminated
Filename: "{app}\{#MyAppExeName}"; Parameters: "-service start"; StatusMsg: "正在启动 SMSCall 服务..."; Flags: runhidden waituntilterminated
Filename: "http://localhost:8021"; Description: "打开 SMSCall 管理页面"; Flags: postinstall shellexec nowait

[UninstallRun]
Filename: "{app}\{#MyAppExeName}"; Parameters: "-service stop"; Flags: runhidden; RunOnceId: "StopSmscallService"
Filename: "{app}\{#MyAppExeName}"; Parameters: "-service uninstall"; Flags: runhidden; RunOnceId: "UninstallSmscallService"

[Code]
procedure CurStepChanged(CurStep: TSetupStep);
var
  ResultCode: Integer;
begin
  if CurStep = ssInstall then
  begin
    { 升级安装时先停止已有服务，避免可执行文件被占用 }
    Exec('net.exe', 'stop smscall', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  end;
end;
