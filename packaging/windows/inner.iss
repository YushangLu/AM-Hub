#define MyAppName "AM Hub"
#define MyVersion "2026.12.21.1"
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
UsePreviousAppDir=no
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
