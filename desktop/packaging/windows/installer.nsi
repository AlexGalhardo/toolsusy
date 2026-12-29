; Per-user installer for Toolsusy. Built by scripts/build-windows.sh with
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

!define APP "Toolsusy"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Toolsusy"
; Earlier product names. Both old installs are removed cleanly while leaving
; the user's data under %APPDATA% untouched.
!define OLDAPP_TRANSYLO "Transylo"
!define OLDUNINSTKEY_TRANSYLO "Software\Microsoft\Windows\CurrentVersion\Uninstall\Transylo"
!define OLDAPP_VUKEM "Vukem Tools"
!define OLDUNINSTKEY_VUKEM "Software\Microsoft\Windows\CurrentVersion\Uninstall\VukemTools"

Name "${APP}"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\Toolsusy"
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
!define MUI_FINISHPAGE_RUN "$INSTDIR\toolsusy.exe"
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

Section "Install"
  ; Remove a Transylo install so two copies are not left side by side. Only
  ; the files that installer wrote are deleted; the data under %APPDATA% stays
  ; and Toolsusy keeps using it. A running old app cannot be deleted, so its
  ; entry is left for the user to uninstall.
  ReadRegStr $0 HKCU "${OLDUNINSTKEY_TRANSYLO}" "InstallLocation"
  StrCmp $0 "" old_transylo_done
  Delete "$0\transylo.exe"
  IfFileExists "$0\transylo.exe" old_transylo_done
  Delete "$0\uninstall.exe"
  RMDir "$0"
  Delete "$SMPROGRAMS\${OLDAPP_TRANSYLO}\${OLDAPP_TRANSYLO}.lnk"
  Delete "$SMPROGRAMS\${OLDAPP_TRANSYLO}\Uninstall ${OLDAPP_TRANSYLO}.lnk"
  RMDir "$SMPROGRAMS\${OLDAPP_TRANSYLO}"
  DeleteRegKey HKCU "${OLDUNINSTKEY_TRANSYLO}"
old_transylo_done:

  ; Remove a Vukem Tools install the same way.
  ReadRegStr $0 HKCU "${OLDUNINSTKEY_VUKEM}" "InstallLocation"
  StrCmp $0 "" old_vukem_done
  Delete "$0\vukem-tools.exe"
  IfFileExists "$0\vukem-tools.exe" old_vukem_done
  Delete "$0\uninstall.exe"
  RMDir "$0"
  Delete "$SMPROGRAMS\${OLDAPP_VUKEM}\${OLDAPP_VUKEM}.lnk"
  Delete "$SMPROGRAMS\${OLDAPP_VUKEM}\Uninstall ${OLDAPP_VUKEM}.lnk"
  RMDir "$SMPROGRAMS\${OLDAPP_VUKEM}"
  DeleteRegKey HKCU "${OLDUNINSTKEY_VUKEM}"
old_vukem_done:

  SetOutPath "$INSTDIR"
  File "/oname=toolsusy.exe" "${EXE}"
  WriteUninstaller "$INSTDIR\uninstall.exe"

  CreateDirectory "$SMPROGRAMS\${APP}"
  CreateShortcut "$SMPROGRAMS\${APP}\${APP}.lnk" "$INSTDIR\toolsusy.exe"
  CreateShortcut "$SMPROGRAMS\${APP}\Uninstall ${APP}.lnk" "$INSTDIR\uninstall.exe"

  WriteRegStr HKCU "${UNINSTKEY}" "DisplayName" "${APP}"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTKEY}" "Publisher" "Alex Galhardo"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayIcon" "$INSTDIR\toolsusy.exe"
  WriteRegStr HKCU "${UNINSTKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTKEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoRepair" 1
SectionEnd

Section "Uninstall"
  Delete "$SMPROGRAMS\${APP}\${APP}.lnk"
  Delete "$SMPROGRAMS\${APP}\Uninstall ${APP}.lnk"
  RMDir "$SMPROGRAMS\${APP}"
  Delete "$INSTDIR\toolsusy.exe"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "${UNINSTKEY}"
SectionEnd
