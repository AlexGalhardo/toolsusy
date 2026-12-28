; Per-user installer for Transylo. Built by scripts/build-windows.sh with
;   makensis -DVERSION=X.Y.Z -DEXE=<desktop exe> -DOUTFILE=<setup exe> installer.nsi
; No admin prompt: everything goes under the user's profile and HKCU.
Unicode true
ManifestDPIAware true
RequestExecutionLevel user
SetCompressor /SOLID lzma

!ifndef VERSION
  !error "pass -DVERSION=X.Y.Z"
!endif
!ifndef EXE
  !error "pass -DEXE=<path to the desktop executable>"
!endif
!ifndef OUTFILE
  !error "pass -DOUTFILE=<path of the installer to write>"
!endif

!define APP "Transylo"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Transylo"
; The product was called Vukem Tools before. These name that install.
!define OLDAPP "Vukem Tools"
!define OLDUNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\VukemTools"

Name "${APP}"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\Transylo"
InstallDirRegKey HKCU "${UNINSTKEY}" "InstallLocation"
VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${APP}"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "FileDescription" "${APP} installer"
VIAddVersionKey "LegalCopyright" "Alex Galhardo"

!include "MUI2.nsh"
!define MUI_ABORTWARNING
!define MUI_ICON "${__FILEDIR__}\icon.ico"
!define MUI_UNICON "${__FILEDIR__}\icon.ico"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\transylo.exe"
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

Section "Install"
  ; Remove a Vukem Tools install so two copies are not left side by side. Only
  ; the files that installer wrote are deleted; the data under %APPDATA% stays
  ; and Transylo keeps using it. A running old app cannot be deleted, so its
  ; entry is left for the user to uninstall.
  ReadRegStr $0 HKCU "${OLDUNINSTKEY}" "InstallLocation"
  StrCmp $0 "" old_done
  Delete "$0\vukem-tools.exe"
  IfFileExists "$0\vukem-tools.exe" old_done
  Delete "$0\uninstall.exe"
  RMDir "$0"
  Delete "$SMPROGRAMS\${OLDAPP}\${OLDAPP}.lnk"
  Delete "$SMPROGRAMS\${OLDAPP}\Uninstall ${OLDAPP}.lnk"
  RMDir "$SMPROGRAMS\${OLDAPP}"
  DeleteRegKey HKCU "${OLDUNINSTKEY}"
old_done:

  SetOutPath "$INSTDIR"
  File "/oname=transylo.exe" "${EXE}"
  WriteUninstaller "$INSTDIR\uninstall.exe"

  CreateDirectory "$SMPROGRAMS\${APP}"
  CreateShortcut "$SMPROGRAMS\${APP}\${APP}.lnk" "$INSTDIR\transylo.exe"
  CreateShortcut "$SMPROGRAMS\${APP}\Uninstall ${APP}.lnk" "$INSTDIR\uninstall.exe"

  WriteRegStr HKCU "${UNINSTKEY}" "DisplayName" "${APP}"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTKEY}" "Publisher" "Alex Galhardo"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayIcon" "$INSTDIR\transylo.exe"
  WriteRegStr HKCU "${UNINSTKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTKEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoRepair" 1
SectionEnd

Section "Uninstall"
  Delete "$SMPROGRAMS\${APP}\${APP}.lnk"
  Delete "$SMPROGRAMS\${APP}\Uninstall ${APP}.lnk"
  RMDir "$SMPROGRAMS\${APP}"
  Delete "$INSTDIR\transylo.exe"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "${UNINSTKEY}"
SectionEnd
