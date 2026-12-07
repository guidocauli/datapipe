; DataPipe — Guido Cauli <guido.cauli@gmail.com>
; Installer per Windows (NSIS 3). Compilazione:
;   makensis -DVERSION=2026.12.4 -DSRCDIR=<cartella con i file> -DOUTFILE=<setup.exe> datapipe.nsi
; SRCDIR contiene datapipe.exe, datapipe-gui.exe, datapipe.ico, LICENSE, README.md,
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
  !define OUTFILE "datapipe-windows-setup.exe"
!endif

!define APPNAME "DataPipe"
!define PUBLISHER "Guido Cauli <guido.cauli@gmail.com>"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\DataPipe"
!define APPKEY "Software\DataPipe"

Name "${APPNAME} ${VERSION}"
OutFile "${OUTFILE}"
InstallDir "$PROGRAMFILES64\DataPipe"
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

!define MUI_ICON "${SRCDIR}\datapipe.ico"
!define MUI_UNICON "${SRCDIR}\datapipe.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\datapipe-gui.exe"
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

LangString SEC_MAIN ${LANG_ENGLISH} "DataPipe (required)"
LangString SEC_MAIN ${LANG_ITALIAN} "DataPipe (necessario)"
LangString SEC_DESKTOP ${LANG_ENGLISH} "Desktop shortcut"
LangString SEC_DESKTOP ${LANG_ITALIAN} "Collegamento sul desktop"
LangString SEC_PATH ${LANG_ENGLISH} "Add to PATH (command line)"
LangString SEC_PATH ${LANG_ITALIAN} "Aggiungi al PATH (riga di comando)"
LangString SEC_OPENWITH ${LANG_ENGLISH} "Offer DataPipe in 'Open with' for .yaml files"
LangString SEC_OPENWITH ${LANG_ITALIAN} "Proponi DataPipe in 'Apri con' per i file .yaml"
LangString DESC_MAIN ${LANG_ENGLISH} "Program, user manual and examples."
LangString DESC_MAIN ${LANG_ITALIAN} "Programma, manuale d'uso ed esempi."
LangString DESC_DESKTOP ${LANG_ENGLISH} "A DataPipe icon on the desktop."
LangString DESC_DESKTOP ${LANG_ITALIAN} "Un'icona di DataPipe sul desktop."
LangString DESC_PATH ${LANG_ENGLISH} "Lets you run 'datapipe run', 'datapipe export'... from any terminal."
LangString DESC_PATH ${LANG_ITALIAN} "Permette di usare 'datapipe run', 'datapipe export'... da qualsiasi terminale."
LangString DESC_OPENWITH ${LANG_ENGLISH} "Adds DataPipe to the 'Open with' menu of .yaml files, without changing the default program."
LangString DESC_OPENWITH ${LANG_ITALIAN} "Aggiunge DataPipe al menu 'Apri con' dei file .yaml, senza cambiare il programma predefinito."
LangString SHOWMANUAL ${LANG_ENGLISH} "Show the user manual"
LangString SHOWMANUAL ${LANG_ITALIAN} "Mostra il manuale d'uso"
LangString EXAMPLES ${LANG_ENGLISH} "DataPipe examples"
LangString EXAMPLES ${LANG_ITALIAN} "Esempi di DataPipe"
!ifdef HAVEPDF
LangString MANUALFILE ${LANG_ENGLISH} "DataPipe-manual.pdf"
LangString MANUALFILE ${LANG_ITALIAN} "DataPipe-manuale.pdf"
!else
LangString MANUALFILE ${LANG_ENGLISH} "MANUAL.md"
LangString MANUALFILE ${LANG_ITALIAN} "MANUALE.md"
!endif
LangString NEED64 ${LANG_ENGLISH} "DataPipe requires 64-bit Windows."
LangString NEED64 ${LANG_ITALIAN} "DataPipe richiede Windows a 64 bit."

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
  SetOutPath "$INSTDIR"
  File "${SRCDIR}\datapipe.exe"
  File "${SRCDIR}\datapipe-gui.exe"
  File "${SRCDIR}\datapipe.ico"
  File "${SRCDIR}\LICENSE"
  File "${SRCDIR}\README.md"
  File "${SRCDIR}\README.it.md"
  File "${SRCDIR}\MANUAL.md"
  File "${SRCDIR}\MANUALE.md"
!ifdef HAVEPDF
  File "${SRCDIR}\DataPipe-manual.pdf"
  File "${SRCDIR}\DataPipe-manuale.pdf"
!endif
  SetOutPath "$INSTDIR\examples"
  File /r "${SRCDIR}\examples\*.*"
  SetOutPath "$INSTDIR"

  CreateDirectory "$SMPROGRAMS\DataPipe"
  CreateShortCut "$SMPROGRAMS\DataPipe\DataPipe.lnk" "$INSTDIR\datapipe-gui.exe" "" "$INSTDIR\datapipe.ico" 0
  CreateShortCut "$SMPROGRAMS\DataPipe\$(SHOWMANUAL).lnk" "$INSTDIR\$(MANUALFILE)"
  CreateShortCut "$SMPROGRAMS\DataPipe\$(EXAMPLES).lnk" "$INSTDIR\examples"
  CreateShortCut "$SMPROGRAMS\DataPipe\Uninstall DataPipe.lnk" "$INSTDIR\uninstall.exe"

  WriteUninstaller "$INSTDIR\uninstall.exe"
  WriteRegStr HKLM "${APPKEY}" "InstallDir" "$INSTDIR"
  WriteRegStr HKLM "${UNINSTKEY}" "DisplayName" "DataPipe"
  WriteRegStr HKLM "${UNINSTKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKLM "${UNINSTKEY}" "Publisher" "${PUBLISHER}"
  WriteRegStr HKLM "${UNINSTKEY}" "DisplayIcon" "$INSTDIR\datapipe.ico"
  WriteRegStr HKLM "${UNINSTKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKLM "${UNINSTKEY}" "URLInfoAbout" "https://github.com/guidocauli/datapipe"
  WriteRegStr HKLM "${UNINSTKEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKLM "${UNINSTKEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKLM "${UNINSTKEY}" "NoModify" 1
  WriteRegDWORD HKLM "${UNINSTKEY}" "NoRepair" 1
  WriteRegDWORD HKLM "${UNINSTKEY}" "EstimatedSize" 60000
  ; "App Paths": Win+R → datapipe
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\App Paths\datapipe.exe" "" "$INSTDIR\datapipe-gui.exe"
SectionEnd

Section "$(SEC_DESKTOP)" SecDesktop
  CreateShortCut "$DESKTOP\DataPipe.lnk" "$INSTDIR\datapipe-gui.exe" "" "$INSTDIR\datapipe.ico" 0
SectionEnd

Section /o "$(SEC_PATH)" SecPath
  ; PATH di sistema, modificato con PowerShell (nessun limite di lunghezza come nelle stringhe NSIS).
  !define PSADD "$$d='$INSTDIR'; $$p=[Environment]::GetEnvironmentVariable('Path','Machine'); if (($$p -split ';') -notcontains $$d) { [Environment]::SetEnvironmentVariable('Path', ($$p.TrimEnd(';') + ';' + $$d), 'Machine') }"
  nsExec::ExecToLog `powershell -NoProfile -ExecutionPolicy Bypass -Command "${PSADD}"`
  WriteRegDWORD HKLM "${APPKEY}" "AddedToPath" 1
SectionEnd

Section "$(SEC_OPENWITH)" SecOpenWith
  WriteRegStr HKLM "Software\Classes\Applications\datapipe-gui.exe" "FriendlyAppName" "DataPipe"
  WriteRegStr HKLM "Software\Classes\Applications\datapipe-gui.exe\DefaultIcon" "" "$INSTDIR\datapipe.ico"
  WriteRegStr HKLM "Software\Classes\Applications\datapipe-gui.exe\shell\open\command" "" '"$INSTDIR\datapipe-gui.exe" "%1"'
  WriteRegStr HKLM "Software\Classes\Applications\datapipe-gui.exe\SupportedTypes" ".yaml" ""
  WriteRegStr HKLM "Software\Classes\Applications\datapipe-gui.exe\SupportedTypes" ".yml" ""
  WriteRegStr HKLM "Software\Classes\.yaml\OpenWithList\datapipe-gui.exe" "" ""
  WriteRegStr HKLM "Software\Classes\.yml\OpenWithList\datapipe-gui.exe" "" ""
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
  Delete "$DESKTOP\DataPipe.lnk"
  RMDir /r "$SMPROGRAMS\DataPipe"
  Delete "$INSTDIR\datapipe.exe"
  Delete "$INSTDIR\datapipe-gui.exe"
  Delete "$INSTDIR\datapipe.ico"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\README.md"
  Delete "$INSTDIR\README.it.md"
  Delete "$INSTDIR\MANUAL.md"
  Delete "$INSTDIR\MANUALE.md"
  Delete "$INSTDIR\DataPipe-manual.pdf"
  Delete "$INSTDIR\DataPipe-manuale.pdf"
  RMDir /r "$INSTDIR\examples"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKLM "Software\Classes\Applications\datapipe-gui.exe"
  DeleteRegKey HKLM "Software\Classes\.yaml\OpenWithList\datapipe-gui.exe"
  DeleteRegKey HKLM "Software\Classes\.yml\OpenWithList\datapipe-gui.exe"
  DeleteRegKey HKLM "Software\Microsoft\Windows\CurrentVersion\App Paths\datapipe.exe"
  DeleteRegKey HKLM "${UNINSTKEY}"
  DeleteRegKey HKLM "${APPKEY}"
SectionEnd
