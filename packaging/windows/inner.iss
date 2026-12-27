#define MyAppName "AM Hub"
#ifndef MyVersion
  #error Build with packaging/windows/build.ps1 to supply MyVersion
#endif
#define MyAppExeName "AM Hub.exe"

[Setup]
AppId={{26A1F9B1-57E1-4EB9-A68F-66D28E5C3492}
AppName={#MyAppName}
AppVersion={#MyVersion}
AppVerName=AM Hub Offline Full ({#MyVersion})
AppPublisher=YushangLu
VersionInfoVersion={#MyVersion}
VersionInfoDescription=AM Hub Windows x64 offline installer
VersionInfoProductName=AM Hub
VersionInfoProductVersion={#MyVersion}
DefaultDirName={autopf}\AM Hub
DefaultGroupName=AM Hub
DisableProgramGroupPage=yes
DisableWelcomePage=no
PrivilegesRequired=admin
UsePreviousAppDir=yes
UsePreviousGroup=yes
UsePreviousTasks=yes
UsePreviousLanguage=yes
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir=..\..\.build\release\bootstrap-assets
OutputBaseFilename=AMHub-Inno-Inner
SetupIconFile=assets\AMHub.ico
UninstallDisplayIcon={app}\{#MyAppExeName}
UninstallDisplayName=AM Hub
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
CloseApplications=yes
RestartApplications=no
SetupLogging=yes
ShowLanguageDialog=yes
LanguageDetectionMethod=uilanguage

[Languages]
Name: "zh"; MessagesFile: "assets\ChineseSimplified.isl"
Name: "en"; MessagesFile: "compiler:Default.isl"

[CustomMessages]
zh.UpdateWelcomeTitle=欢迎更新 AM Hub
zh.UpdateWelcomeText1=检测到已安装的 AM Hub
zh.UpdateWelcomeText2=。点击“下一步”将原位更新到
zh.UpdateWelcomeText3=，并保留现有设置、下载的音乐和本地资料库。原有安装位置、快捷方式和组件选择会继续沿用。
zh.UpdateButton=更新(&U)
en.UpdateWelcomeTitle=Welcome to the AM Hub update
en.UpdateWelcomeText1=AM Hub
en.UpdateWelcomeText2= is already installed. Continue to update it in place to
en.UpdateWelcomeText3= while keeping your settings, downloaded music and local library. The existing installation folder, shortcuts and task choices will be reused.
en.UpdateButton=Update

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
Source: "..\..\.build\release\portable\AM Hub\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{autoprograms}\AM Hub"; Filename: "{app}\{#MyAppExeName}"; WorkingDir: "{app}"
Name: "{autoprograms}\{cm:UninstallProgram,AM Hub}"; Filename: "{uninstallexe}"
Name: "{autodesktop}\AM Hub"; Filename: "{app}\{#MyAppExeName}"; WorkingDir: "{app}"; Tasks: desktopicon

[Run]
Filename: "{app}\{#MyAppExeName}"; Description: "{cm:LaunchProgram,AM Hub}"; Flags: nowait postinstall skipifsilent

[Code]
var
  InstalledVersion: String;

function FindInstalledVersion(): String;
var
  UninstallKey: String;
begin
  UninstallKey := 'Software\Microsoft\Windows\CurrentVersion\Uninstall\{26A1F9B1-57E1-4EB9-A68F-66D28E5C3492}_is1';
  Result := '';
  if not RegQueryStringValue(HKEY_LOCAL_MACHINE, UninstallKey, 'DisplayVersion', Result) then
  begin
    Result := '';
    RegQueryStringValue(HKEY_CURRENT_USER, UninstallKey, 'DisplayVersion', Result);
  end;
end;

procedure InitializeWizard();
var
  MessageText: String;
begin
  InstalledVersion := FindInstalledVersion();
  if InstalledVersion <> '' then
  begin
    WizardForm.WelcomeLabel1.Caption := ExpandConstant('{cm:UpdateWelcomeTitle}');
    MessageText := ExpandConstant('{cm:UpdateWelcomeText1}') + ' ' + InstalledVersion;
    MessageText := MessageText + ExpandConstant('{cm:UpdateWelcomeText2}') + ' ' + '{#MyVersion}';
    MessageText := MessageText + ExpandConstant('{cm:UpdateWelcomeText3}');
    WizardForm.WelcomeLabel2.Caption := MessageText;
  end;
end;

procedure CurPageChanged(CurPageID: Integer);
begin
  if (InstalledVersion <> '') and (CurPageID = wpReady) then
    WizardForm.NextButton.Caption := ExpandConstant('{cm:UpdateButton}');
end;
