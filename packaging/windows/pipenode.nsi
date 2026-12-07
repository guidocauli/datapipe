; PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
; Installer per Windows (NSIS 3). Compilazione:
;   makensis -DVERSION=2026.12.4 -DSRCDIR=<cartella con i file> -DOUTFILE=<setup.exe> pipenode.nsi
; SRCDIR contiene pipenode.exe, pipenode-gui.exe, pipenode.ico, LICENSE, README.md,
; README.it.md, MANUAL.md, MANUALE.md, i manuali PDF (con -DHAVEPDF) ed examples\.

Unicode true
SetCompressor /SOLID lzma
RequestExecutionLevel admin

!ifndef VERSION
  !define VERSION "0.0.0"
!endif
!ifndef SRCDIR
  !define SRCDIR "."
!endif
!ifndef OUTFILE
  !define OUTFILE "pipenode-windows-setup.exe"
!endif

!define APPNAME "PipeNode Studio"
!define PUBLISHER "Guido Cauli <guido.cauli@gmail.com>"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\PipeNode Studio"
!define APPKEY "Software\PipeNode Studio"

Name "${APPNAME} ${VERSION}"
OutFile "${OUTFILE}"
InstallDir "$PROGRAMFILES64\PipeNode Studio"
InstallDirRegKey HKLM "${APPKEY}" "InstallDir"
BrandingText "${APPNAME} ${VERSION} — ${PUBLISHER}"

VIProductVersion "${VERSION}.0"
VIAddVersionKey /LANG=1033 "ProductName" "${APPNAME}"
VIAddVersionKey /LANG=1033 "ProductVersion" "${VERSION}"
VIAddVersionKey /LANG=1033 "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=1033 "FileDescription" "${APPNAME} setup"
VIAddVersionKey /LANG=1033 "CompanyName" "${PUBLISHER}"
VIAddVersionKey /LANG=1033 "LegalCopyright" "${PUBLISHER}"

!include "MUI2.nsh"
!include "x64.nsh"
!include "LogicLib.nsh"

!define MUI_ICON "${SRCDIR}\pipenode.ico"
!define MUI_UNICON "${SRCDIR}\pipenode.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\pipenode-gui.exe"
!define MUI_FINISHPAGE_SHOWREADME "$INSTDIR\$(MANUALFILE)"
!define MUI_FINISHPAGE_SHOWREADME_TEXT "$(SHOWMANUAL)"
!define MUI_FINISHPAGE_SHOWREADME_NOTCHECKED

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "Italian"

LangString SEC_MAIN ${LANG_ENGLISH} "PipeNode Studio (required)"
LangString SEC_MAIN ${LANG_ITALIAN} "PipeNode Studio (necessario)"
LangString SEC_DESKTOP ${LANG_ENGLISH} "Desktop shortcut"
LangString SEC_DESKTOP ${LANG_ITALIAN} "Collegamento sul desktop"
LangString SEC_PATH ${LANG_ENGLISH} "Add to PATH (command line)"
LangString SEC_PATH ${LANG_ITALIAN} "Aggiungi al PATH (riga di comando)"
LangString SEC_OPENWITH ${LANG_ENGLISH} "Offer PipeNode Studio in 'Open with' for .yaml files"
LangString SEC_OPENWITH ${LANG_ITALIAN} "Proponi PipeNode Studio in 'Apri con' per i file .yaml"
LangString DESC_MAIN ${LANG_ENGLISH} "Program, user manual and examples."
LangString DESC_MAIN ${LANG_ITALIAN} "Programma, manuale d'uso ed esempi."
LangString DESC_DESKTOP ${LANG_ENGLISH} "A PipeNode Studio icon on the desktop."
LangString DESC_DESKTOP ${LANG_ITALIAN} "Un'icona di PipeNode Studio sul desktop."
LangString DESC_PATH ${LANG_ENGLISH} "Lets you run 'pipenode run', 'pipenode export'... from any terminal."
LangString DESC_PATH ${LANG_ITALIAN} "Permette di usare 'pipenode run', 'pipenode export'... da qualsiasi terminale."
LangString DESC_OPENWITH ${LANG_ENGLISH} "Adds PipeNode Studio to the 'Open with' menu of .yaml files, without changing the default program."
LangString DESC_OPENWITH ${LANG_ITALIAN} "Aggiunge PipeNode Studio al menu 'Apri con' dei file .yaml, senza cambiare il programma predefinito."
LangString SHOWMANUAL ${LANG_ENGLISH} "Show the user manual"
LangString SHOWMANUAL ${LANG_ITALIAN} "Mostra il manuale d'uso"
LangString LEGACY ${LANG_ENGLISH} "Removing DataPipe (the previous name of PipeNode Studio)..."
LangString LEGACY ${LANG_ITALIAN} "Rimozione di DataPipe (il nome precedente di PipeNode Studio)..."
LangString EXAMPLES ${LANG_ENGLISH} "PipeNode Studio examples"
LangString EXAMPLES ${LANG_ITALIAN} "Esempi di PipeNode Studio"
!ifdef HAVEPDF
LangString MANUALFILE ${LANG_ENGLISH} "PipeNodeStudio-manual.pdf"
LangString MANUALFILE ${LANG_ITALIAN} "PipeNodeStudio-manuale.pdf"
!else
LangString MANUALFILE ${LANG_ENGLISH} "MANUAL.md"
LangString MANUALFILE ${LANG_ITALIAN} "MANUALE.md"
!endif
LangString NEED64 ${LANG_ENGLISH} "PipeNode Studio requires 64-bit Windows."
LangString NEED64 ${LANG_ITALIAN} "PipeNode Studio richiede Windows a 64 bit."

Function .onInit
  ${IfNot} ${RunningX64}
    MessageBox MB_ICONSTOP "$(NEED64)"
    Abort
  ${EndIf}
  SetRegView 64
  !insertmacro MUI_LANGDLL_DISPLAY
FunctionEnd

Function un.onInit
  SetRegView 64
FunctionEnd

Section "$(SEC_MAIN)" SecMain
  SectionIn RO
  ; DataPipe, il nome precedente del programma: se è installato si rimuove
  ; (scorciatoie, PATH, registro), così non restano due copie.
  ReadRegStr $R1 HKLM "Software\DataPipe" "InstallDir"
  ${If} $R1 != ""
  ${AndIf} ${FileExists} "$R1\uninstall.exe"
    DetailPrint "$(LEGACY)"
    ExecWait '"$R1\uninstall.exe" /S _?=$R1'
    Delete "$R1\uninstall.exe"
    RMDir "$R1"
  ${EndIf}
  SetOutPath "$INSTDIR"
  File "${SRCDIR}\pipenode.exe"
  File "${SRCDIR}\pipenode-gui.exe"
  File "${SRCDIR}\pipenode.ico"
  File "${SRCDIR}\LICENSE"
  File "${SRCDIR}\README.md"
  File "${SRCDIR}\README.it.md"
  File "${SRCDIR}\MANUAL.md"
  File "${SRCDIR}\MANUALE.md"
!ifdef HAVEPDF
  File "${SRCDIR}\PipeNodeStudio-manual.pdf"
  File "${SRCDIR}\PipeNodeStudio-manuale.pdf"
!endif
  SetOutPath "$INSTDIR\examples"
  File /r "${SRCDIR}\examples\*.*"
  SetOutPath "$INSTDIR"

  CreateDirectory "$SMPROGRAMS\PipeNode Studio"
  CreateShortCut "$SMPROGRAMS\PipeNode Studio\PipeNode Studio.lnk" "$INSTDIR\pipenode-gui.exe" "" "$INSTDIR\pipenode.ico" 0
  CreateShortCut "$SMPROGRAMS\PipeNode Studio\$(SHOWMANUAL).lnk" "$INSTDIR\$(MANUALFILE)"
  CreateShortCut "$SMPROGRAMS\PipeNode Studio\$(EXAMPLES).lnk" "$INSTDIR\examples"
  CreateShortCut "$SMPROGRAMS\PipeNode Studio\Uninstall PipeNode Studio.lnk" "$INSTDIR\uninstall.exe"

  WriteUninstaller "$INSTDIR\uninstall.exe"
  WriteRegStr HKLM "${APPKEY}" "InstallDir" "$INSTDIR"
  WriteRegStr HKLM "${UNINSTKEY}" "DisplayName" "PipeNode Studio"
  WriteRegStr HKLM "${UNINSTKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKLM "${UNINSTKEY}" "Publisher" "${PUBLISHER}"
  WriteRegStr HKLM "${UNINSTKEY}" "DisplayIcon" "$INSTDIR\pipenode.ico"
  WriteRegStr HKLM "${UNINSTKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKLM "${UNINSTKEY}" "URLInfoAbout" "https://github.com/guidocauli/pipenode-studio"
  WriteRegStr HKLM "${UNINSTKEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKLM "${UNINSTKEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKLM "${UNINSTKEY}" "NoModify" 1
  WriteRegDWORD HKLM "${UNINSTKEY}" "NoRepair" 1
  WriteRegDWORD HKLM "${UNINSTKEY}" "EstimatedSize" 60000
  ; "App Paths": Win+R → pipenode
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\App Paths\pipenode.exe" "" "$INSTDIR\pipenode-gui.exe"
SectionEnd

Section "$(SEC_DESKTOP)" SecDesktop
  CreateShortCut "$DESKTOP\PipeNode Studio.lnk" "$INSTDIR\pipenode-gui.exe" "" "$INSTDIR\pipenode.ico" 0
SectionEnd

Section /o "$(SEC_PATH)" SecPath
  ; PATH di sistema, modificato con PowerShell (nessun limite di lunghezza come nelle stringhe NSIS).
  !define PSADD "$$d='$INSTDIR'; $$p=[Environment]::GetEnvironmentVariable('Path','Machine'); if (($$p -split ';') -notcontains $$d) { [Environment]::SetEnvironmentVariable('Path', ($$p.TrimEnd(';') + ';' + $$d), 'Machine') }"
  nsExec::ExecToLog `powershell -NoProfile -ExecutionPolicy Bypass -Command "${PSADD}"`
  WriteRegDWORD HKLM "${APPKEY}" "AddedToPath" 1
SectionEnd

Section "$(SEC_OPENWITH)" SecOpenWith
  WriteRegStr HKLM "Software\Classes\Applications\pipenode-gui.exe" "FriendlyAppName" "PipeNode Studio"
  WriteRegStr HKLM "Software\Classes\Applications\pipenode-gui.exe\DefaultIcon" "" "$INSTDIR\pipenode.ico"
  WriteRegStr HKLM "Software\Classes\Applications\pipenode-gui.exe\shell\open\command" "" '"$INSTDIR\pipenode-gui.exe" "%1"'
  WriteRegStr HKLM "Software\Classes\Applications\pipenode-gui.exe\SupportedTypes" ".yaml" ""
  WriteRegStr HKLM "Software\Classes\Applications\pipenode-gui.exe\SupportedTypes" ".yml" ""
  WriteRegStr HKLM "Software\Classes\.yaml\OpenWithList\pipenode-gui.exe" "" ""
  WriteRegStr HKLM "Software\Classes\.yml\OpenWithList\pipenode-gui.exe" "" ""
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecMain} "$(DESC_MAIN)"
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDesktop} "$(DESC_DESKTOP)"
  !insertmacro MUI_DESCRIPTION_TEXT ${SecPath} "$(DESC_PATH)"
  !insertmacro MUI_DESCRIPTION_TEXT ${SecOpenWith} "$(DESC_OPENWITH)"
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Section "Uninstall"
  ReadRegDWORD $0 HKLM "${APPKEY}" "AddedToPath"
  ${If} $0 == 1
    !define PSRM "$$d='$INSTDIR'; $$p=[Environment]::GetEnvironmentVariable('Path','Machine'); [Environment]::SetEnvironmentVariable('Path', ((($$p -split ';') | Where-Object { $$_ -ne $$d -and $$_ -ne '' }) -join ';'), 'Machine')"
    nsExec::ExecToLog `powershell -NoProfile -ExecutionPolicy Bypass -Command "${PSRM}"`
  ${EndIf}
  Delete "$DESKTOP\PipeNode Studio.lnk"
  RMDir /r "$SMPROGRAMS\PipeNode Studio"
  Delete "$INSTDIR\pipenode.exe"
  Delete "$INSTDIR\pipenode-gui.exe"
  Delete "$INSTDIR\pipenode.ico"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\README.md"
  Delete "$INSTDIR\README.it.md"
  Delete "$INSTDIR\MANUAL.md"
  Delete "$INSTDIR\MANUALE.md"
  Delete "$INSTDIR\PipeNodeStudio-manual.pdf"
  Delete "$INSTDIR\PipeNodeStudio-manuale.pdf"
  RMDir /r "$INSTDIR\examples"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKLM "Software\Classes\Applications\pipenode-gui.exe"
  DeleteRegKey HKLM "Software\Classes\.yaml\OpenWithList\pipenode-gui.exe"
  DeleteRegKey HKLM "Software\Classes\.yml\OpenWithList\pipenode-gui.exe"
  DeleteRegKey HKLM "Software\Microsoft\Windows\CurrentVersion\App Paths\pipenode.exe"
  DeleteRegKey HKLM "${UNINSTKEY}"
  DeleteRegKey HKLM "${APPKEY}"
SectionEnd
