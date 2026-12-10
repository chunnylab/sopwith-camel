#ifndef AppVersion
  #define AppVersion "0.3.0"
#endif

[Setup]
AppId={{8F4C7B2E-9D14-4C3A-9C35-38F4D8C1A201}
AppName=Sopwith Camel
AppVersion={#AppVersion}
AppPublisher=Chunnylab
AppPublisherURL=https://chunnylab.com/products/sopwith-camel/
AppSupportURL=https://github.com/chunnylab/sopwith-camel/issues
DefaultDirName={localappdata}\Programs\Sopwith Camel
DefaultGroupName=Sopwith Camel
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
ChangesEnvironment=yes
OutputDir=dist
OutputBaseFilename=SopwithCamel-Setup-amd64
SetupIconFile=sopwith-camel.ico
UninstallDisplayIcon={app}\sopwith-camel-app.exe
Compression=lzma2
SolidCompression=yes
WizardStyle=modern

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"
Name: "addtopath"; Description: "Add sopwith-camel CLI to user PATH"; GroupDescription: "CLI Integration"

[Files]
Source: "dist\sopwith-camel-app.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "dist\sopwith-camel.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "sopwith-camel.ico"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\Sopwith Camel"; Filename: "{app}\sopwith-camel-app.exe"; IconFilename: "{app}\sopwith-camel.ico"
Name: "{group}\Uninstall Sopwith Camel"; Filename: "{uninstallexe}"
Name: "{autodesktop}\Sopwith Camel"; Filename: "{app}\sopwith-camel-app.exe"; IconFilename: "{app}\sopwith-camel.ico"; Tasks: desktopicon

[Registry]
Root: HKCU; Subkey: "Environment"; ValueType: expandsz; ValueName: "Path"; ValueData: "{olddata};{app}"; Tasks: addtopath; Check: NeedsAddPath(ExpandConstant('{app}'))

[Run]
Filename: "{app}\sopwith-camel-app.exe"; Description: "Launch Sopwith Camel"; Flags: nowait postinstall skipifsilent

[Code]
function NeedsAddPath(Param: string): boolean;
var
  OrigPath: string;
begin
  if not RegQueryStringValue(HKEY_CURRENT_USER, 'Environment', 'Path', OrigPath) then
  begin
    Result := True;
    exit;
  end;
  Result := Pos(';' + LowerCase(Param) + ';', ';' + LowerCase(OrigPath) + ';') = 0;
end;
