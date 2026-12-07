; The Windows installer. scripts/build-windows.sh calls it with
; -DVERSION=1.2.3 -DSOURCE=<folder with the programs> -DOUT=<installer to make>
Unicode true
!include MUI2.nsh
!include FileFunc.nsh
!include LogicLib.nsh

!ifdef NSIS_WIN32_MAKENSIS
  !define SLASH "\"
!else
  !define SLASH "/"
!endif
!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\memrc"

Name "Memrc"
OutFile "${OUT}"
RequestExecutionLevel user
InstallDir "$LOCALAPPDATA\Programs\memrc"
InstallDirRegKey HKCU "${KEY}" "InstallLocation"
SetCompressor /SOLID lzma
VIProductVersion "${VERSION}.0"
VIAddVersionKey ProductName "Memrc"
VIAddVersionKey FileDescription "Memrc"
VIAddVersionKey FileVersion "${VERSION}"
VIAddVersionKey LegalCopyright "MIT"

!define MUI_ICON "icon.ico"
!define MUI_UNICON "icon.ico"
!define MUI_FINISHPAGE_RUN "$INSTDIR\memrc.exe"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "SimpChinese"
LangString Running ${LANG_ENGLISH} "memrc is still open. Please close it and try again."
LangString Running ${LANG_SIMPCHINESE} "memrc 还开着，请先关掉再试。"

; A program that's running can't be written to. Updating starts us a moment
; before the app closes, so give it some time.
!macro WaitForApp un
Function ${un}WaitForApp
  StrCpy $0 0
  ${Do}
    ${IfNot} ${FileExists} "$INSTDIR\memrc.exe"
      Return
    ${EndIf}
    ClearErrors
    FileOpen $1 "$INSTDIR\memrc.exe" a
    ${IfNot} ${Errors}
      FileClose $1
      Return
    ${EndIf}
    IntOp $0 $0 + 1
    ${If} $0 > 50
      MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(Running)" /SD IDCANCEL IDRETRY +2
      Abort
      StrCpy $0 0
    ${EndIf}
    Sleep 200
  ${Loop}
FunctionEnd
!macroend
!insertmacro WaitForApp ""
!insertmacro WaitForApp "un."

Section
  Call WaitForApp
  SetOutPath "$INSTDIR"
  File "${SOURCE}${SLASH}memrc.exe"
  File "${SOURCE}${SLASH}memrc-cli.exe"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  CreateShortcut "$SMPROGRAMS\Memrc.lnk" "$INSTDIR\memrc.exe"
  ReadRegStr $2 HKCU "${KEY}" "DisplayVersion"
  ${If} $2 == "" ; updating doesn't bring back an icon someone removed
    CreateShortcut "$DESKTOP\Memrc.lnk" "$INSTDIR\memrc.exe"
  ${EndIf}
  WriteRegStr HKCU "${KEY}" "DisplayName" "Memrc"
  WriteRegStr HKCU "${KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${KEY}" "DisplayIcon" "$INSTDIR\memrc.exe"
  WriteRegStr HKCU "${KEY}" "Publisher" "zriyo"
  WriteRegStr HKCU "${KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegDWORD HKCU "${KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${KEY}" "NoRepair" 1
  ${GetParameters} $3
  ClearErrors
  ${GetOptions} $3 "/RESTART" $4
  ${IfNot} ${Errors}
    Exec '"$INSTDIR\memrc.exe"'
  ${EndIf}
SectionEnd

Section "Uninstall"
  Call un.WaitForApp
  Delete "$INSTDIR\memrc.exe"
  Delete "$INSTDIR\memrc-cli.exe"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\Memrc.lnk"
  Delete "$DESKTOP\Memrc.lnk"
  DeleteRegKey HKCU "${KEY}"
SectionEnd
