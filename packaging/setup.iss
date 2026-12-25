[Setup]
AppId=EdgeHop.Controller
AppName=EdgeHop
AppVersion=0.2.0
AppPublisher=MunarLabs
AppPublisherURL=https://munarlabs.com/
AppSupportURL=https://github.com/mooniethegreat/EdgeHop/issues
AppUpdatesURL=https://github.com/mooniethegreat/EdgeHop/releases
AppCopyright=Copyright (c) 2026 MunarLabs
VersionInfoCompany=MunarLabs
VersionInfoProductName=EdgeHop
VersionInfoDescription=EdgeHop by MunarLabs
VersionInfoVersion=0.2.0.0
AppVerName=EdgeHop 0.2.0 by MunarLabs
DefaultDirName={localappdata}\Programs\EdgeHop
DisableProgramGroupPage=yes
DisableDirPage=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0.22000
OutputDir={#Dest}
OutputBaseFilename=EdgeHop-Windows-Setup
SetupIconFile={#Build}\EdgeHop.ico
UninstallDisplayIcon={app}\EdgeHop.exe
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
CloseApplications=yes
RestartApplications=no

[Files]
Source: "{#Build}\EdgeHop.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#Build}\THIRD-PARTY.txt"; DestDir: "{app}"; Flags: ignoreversion

Source: "{#Build}\LICENSE.txt"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{userprograms}\EdgeHop"; Filename: "{app}\EdgeHop.exe"

[Registry]
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "EdgeHop"; ValueData: """{app}\EdgeHop.exe"" --login"; Flags: uninsdeletevalue

[Run]
Filename: "{app}\EdgeHop.exe"; Description: "Open EdgeHop"; Flags: nowait postinstall skipifsilent

[UninstallDelete]
Type: files; Name: "{localappdata}\EdgeHop\settings.json"
Type: files; Name: "{localappdata}\EdgeHop\identity.der"
Type: dirifempty; Name: "{localappdata}\EdgeHop"
