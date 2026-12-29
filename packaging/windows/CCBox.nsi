Unicode true
RequestExecutionLevel user
; Per-file decompression avoids a full payload copy in the system TEMP drive.
SetCompressor lzma
SetCompressorDictSize 32
ManifestDPIAware true
ManifestSupportedOS all

!include MUI2.nsh
!define MUI_ICON "CCBox.ico"
!define MUI_UNICON "CCBox.ico"
!include LogicLib.nsh
!include FileFunc.nsh
!include x64.nsh
!include WinVer.nsh
!include nsDialogs.nsh

!ifndef APP_DIR
  !error "APP_DIR is required"
!endif
!ifndef VERSION
  !error "VERSION is required"
!endif
!ifndef VERSION_NUMERIC
  !error "VERSION_NUMERIC is required"
!endif
!ifndef OUTPUT_FILE
  !error "OUTPUT_FILE is required"
!endif

!define APP_ID "org.ccbox.desktop"
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\ccBox"
!define WEBVIEW2_APP_ID "{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"
Name "CCBox ${VERSION}"
OutFile "${OUTPUT_FILE}"
InstallDir "$LOCALAPPDATA\Programs\CCBox"
InstallDirRegKey HKCU "${UNINSTALL_KEY}" "InstallLocation"
VIProductVersion "${VERSION_NUMERIC}"
VIAddVersionKey /LANG=2052 "ProductName" "CCBox"
VIAddVersionKey /LANG=2052 "ProductVersion" "${VERSION}"
VIAddVersionKey /LANG=2052 "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=2052 "FileDescription" "CCBox Windows 安装程序"
VIAddVersionKey /LANG=2052 "CompanyName" "CCBox"
VIAddVersionKey /LANG=2052 "LegalCopyright" "Cage contributors"

!ifdef SIGN_SCRIPT
  !uninstfinalize '"${SIGN_PWSH}" -NoProfile -File "${SIGN_SCRIPT}" -Path "%1"' = 0
!endif

!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\CCBox.exe"
!define MUI_FINISHPAGE_RUN_NOTCHECKED
!define MUI_FINISHPAGE_TEXT "$(CageFinishText)"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "License-SimpChinese.txt"
!define MUI_DIRECTORYPAGE_TEXT_TOP "$(CageDirectoryHelp)"
!insertmacro MUI_PAGE_DIRECTORY
Page custom ShortcutOptionsPage ShortcutOptionsLeave
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
UninstPage custom un.EnvironmentOptions un.ReadEnvironmentOptions
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"

LangString CageDirectoryHelp ${LANG_SIMPCHINESE} "升级时请保留原 CCBox 安装目录。首次安装可选择独立的程序目录。"
LangString CageUpgradeDirectoryError ${LANG_SIMPCHINESE} "请在原安装目录升级 CCBox：$0"
LangString CageShortcutsTitle ${LANG_SIMPCHINESE} "快捷方式"
LangString CageShortcutsHelp ${LANG_SIMPCHINESE} "选择为当前 Windows 用户添加的 CCBox 快捷方式。"
LangString CageDesktopShortcut ${LANG_SIMPCHINESE} "添加桌面快捷方式"
LangString CageStartMenuShortcuts ${LANG_SIMPCHINESE} "添加到开始菜单"

LangString CageFinishText ${LANG_SIMPCHINESE} "CCBox 已安装。$\r$\n$\r$\n请使用同一个 Windows 账户打开 CCBox，以继续使用原有环境。如果意外出现首次设置，请先核对原存储位置。"

LangString CageInstallLockFailed ${LANG_SIMPCHINESE} "无法锁定 CCBox 安装操作，请核对系统权限后重试。"

LangString CageInstallBusy ${LANG_SIMPCHINESE} "另一个 CCBox 安装或卸载仍在进行，请等待完成后重试。"

LangString CageQuitBeforeInstall ${LANG_SIMPCHINESE} "CCBox 仍在使用中。请等待安装任务结束，停止运行中的环境，再从系统托盘退出 CCBox 后重试。"

LangString CagePlatformRequired ${LANG_SIMPCHINESE} "此 CCBox 安装包需要 Intel 或 AMD 64 位 Windows，不支持 Windows on ARM 或 32 位 Windows。"

LangString CageWindowsRequired ${LANG_SIMPCHINESE} "CCBox 需要 Windows 10 22H2（内部版本 19045）或 Windows 11。请更新 Windows 后重试。"

LangString CageChooseAppFolder ${LANG_SIMPCHINESE} "请选择独立的程序目录。"

LangString CageFolderInUse ${LANG_SIMPCHINESE} "目标目录包含另一套安装的文件。请选择空文件夹。"

LangString CageRestorePending ${LANG_SIMPCHINESE} "安装恢复尚未完成。文件分别保留在 $BackupDir 和 $StageDir，请保留这两个目录后重试。"

LangString CageRestoreFailed ${LANG_SIMPCHINESE} "原安装目录未能恢复。文件保留在 $BackupDir，新程序保留在 $StageDir。"

LangString CageFilesReviewPending ${LANG_SIMPCHINESE} "仍有文件需要核对，安装回执保留在 $TransactionRecord。请保留相关目录后处理。"

LangString CagePendingTransaction ${LANG_SIMPCHINESE} "存在未处理的安装事务记录：$TransactionRecord。请先按记录恢复保留的目录，再重试。"

LangString CageStageFailed ${LANG_SIMPCHINESE} "无法在 $INSTDIR 旁创建可写的临时目录。请检查上级目录权限和剩余磁盘空间后重试。"

LangString CageUnpackFailed ${LANG_SIMPCHINESE} "无法解压 CCBox。请检查磁盘可用空间和目录权限。"

LangString CageInstallingWebView ${LANG_SIMPCHINESE} "正在安装随附的 Microsoft WebView2 运行时…"

LangString CageWebViewFailed ${LANG_SIMPCHINESE} "安装 Microsoft WebView2 失败（$0）。请安装运行时后重试。"

LangString CageCheckingFiles ${LANG_SIMPCHINESE} "正在检查并保留已有项目和修改文件…"

LangString CagePreservationFailed ${LANG_SIMPCHINESE} "无法安全保留现有文件，安装已停止。原安装目录已保留，请检查磁盘空间、文件占用和安装日志。"

LangString CageMoveFailed ${LANG_SIMPCHINESE} "无法移动已安装的程序。请退出 CCBox 并关闭占用该目录文件的程序后重试。"

LangString CageRestoringPersonalFiles ${LANG_SIMPCHINESE} "正在迁入个人文件并保留原有链接…"

LangString CagePersonalFilesFailed ${LANG_SIMPCHINESE} "个人文件未能迁入新程序目录，原安装已恢复。请关闭占用文件的程序后重试。"

LangString CageInstallRolledBack ${LANG_SIMPCHINESE} "无法安装 CCBox。原安装已恢复。"

LangString CageInstallReviewRequired ${LANG_SIMPCHINESE} "安装未完成。请保留 $TransactionRecord 及其中记录的目录，以便核对。"

LangString CageInstallFailed ${LANG_SIMPCHINESE} "无法安装 CCBox。请关闭占用安装目录的其他程序后重试。"

LangString CageCleaningFiles ${LANG_SIMPCHINESE} "正在清理已核对的旧程序文件…"

LangString CageRetainedFiles ${LANG_SIMPCHINESE} "旧目录中仍有需要保留的文件：$BackupDir"

LangString CageFilesRestoreRequired ${LANG_SIMPCHINESE} "安装仍有待恢复的文件。请保留 $TransactionRecord 及其中记录的目录，再处理恢复。"

LangString CageReceiptFailed ${LANG_SIMPCHINESE} "安装回执未能完成，记录保留在 $TransactionRecord。"

LangString CageInvalidInstallFolder ${LANG_SIMPCHINESE} "这不是 CCBox 的安装目录。"

LangString CageUninstallPendingTransaction ${LANG_SIMPCHINESE} "存在待恢复的安装事务，请先处理 $INSTDIR.ccbox-installation.json 中记录的目录。"

LangString CageUninstallFilesInUse ${LANG_SIMPCHINESE} "部分程序文件正在使用或无法读取，卸载未完成。个人文件已保留，请关闭占用程序后重试。"

Var KeepEnvironment
Var KeepEnvironmentControl

Var UpdateMode
Var RegisteredLauncher
Var StageDir
Var BackupDir
Var ExistingInstall
Var DesktopShortcut
Var StartMenuShortcuts
Var DesktopShortcutControl
Var StartMenuShortcutsControl
Var InstallationMutex
Var TransactionRecord
Var DiagnosticFile
Var InstallPhase
Var InstallOutcome
Var HelperExit
Var DiagnosticArguments

Function WriteInstallDiagnostic
  ${If} $DiagnosticFile != ""
    Push $2
    Push $3
    StrCpy $3 0
    IfErrors 0 +2
      StrCpy $3 1
    ClearErrors
    FileOpen $2 "$DiagnosticFile" w
    ${IfNot} ${Errors}
      FileWrite $2 '{"phase":"$InstallPhase","status":"$InstallOutcome","helperExit":"$HelperExit"}$\r$\n'
      FileClose $2
    ${EndIf}
    ${If} $3 == 1
      SetErrors
    ${Else}
      ClearErrors
    ${EndIf}
    Pop $3
    Pop $2
  ${EndIf}
FunctionEnd

!macro InstallPhase NAME
  StrCpy $InstallPhase "${NAME}"
  Call WriteInstallDiagnostic
!macroend

Function un.WriteInstallDiagnostic
  ${If} $DiagnosticFile != ""
    Push $2
    Push $3
    StrCpy $3 0
    IfErrors 0 +2
      StrCpy $3 1
    ClearErrors
    FileOpen $2 "$DiagnosticFile" w
    ${IfNot} ${Errors}
      FileWrite $2 '{"phase":"$InstallPhase","status":"$InstallOutcome","helperExit":"$HelperExit"}$\r$\n'
      FileClose $2
    ${EndIf}
    ${If} $3 == 1
      SetErrors
    ${Else}
      ClearErrors
    ${EndIf}
    Pop $3
    Pop $2
  ${EndIf}
FunctionEnd

!macro UninstallPhase NAME
  StrCpy $InstallPhase "${NAME}"
  Call un.WriteInstallDiagnostic
!macroend

Function un.onUninstFailed
  StrCpy $InstallOutcome "failed"
  Call un.WriteInstallDiagnostic
FunctionEnd

Function un.onUninstSuccess
  StrCpy $InstallOutcome "success"
  !insertmacro UninstallPhase "completed"
FunctionEnd

Function .onInstFailed
  StrCpy $InstallOutcome "failed"
  Call WriteInstallDiagnostic
FunctionEnd

Function .onInstSuccess
  StrCpy $InstallOutcome "success"
  Call WriteInstallDiagnostic
FunctionEnd

!macro AcquireInstallationMutex
  ; NSIS and UpdateInstaller both reject an existing named object and keep
  ; their handle until the transaction ends. No caller waits for ownership.
  System::Call 'kernel32::CreateMutexW(p 0, i 0, w "Global\ccBox.Installation") p.r0 ?e'
  Pop $1
  ${If} $0 == 0
    SetErrorLevel 2
    Abort "$(CageInstallLockFailed)"
  ${EndIf}
  StrCpy $InstallationMutex $0
  ${If} $1 == 183
    SetErrorLevel 2
    Abort "$(CageInstallBusy)"
  ${EndIf}
!macroend

Function .onGUIEnd
  ${If} $InstallationMutex != ""
    System::Call 'kernel32::CloseHandle(p $InstallationMutex)'
  ${EndIf}
FunctionEnd

Function un.onGUIEnd
  ${If} $InstallationMutex != ""
    System::Call 'kernel32::CloseHandle(p $InstallationMutex)'
  ${EndIf}
FunctionEnd

Function LoadShortcutOptions
  ; Fresh installs enable both entries. Older installs inherit actual shortcuts.
  StrCpy $DesktopShortcut 1
  StrCpy $StartMenuShortcuts 1
  ReadRegStr $0 HKCU "${UNINSTALL_KEY}" "InstallLocation"
  ${If} $0 != ""
    StrCpy $DesktopShortcut 0
    StrCpy $StartMenuShortcuts 0
    ${If} ${FileExists} "$DESKTOP\CCBox.lnk"
      StrCpy $DesktopShortcut 1
    ${EndIf}
    ${If} ${FileExists} "$SMPROGRAMS\CCBox\CCBox.lnk"
      StrCpy $StartMenuShortcuts 1
    ${EndIf}
  ${EndIf}
  ClearErrors
  ReadRegDWORD $0 HKCU "${UNINSTALL_KEY}" "DesktopShortcut"
  ${IfNot} ${Errors}
    StrCpy $DesktopShortcut $0
  ${EndIf}
  ClearErrors
  ReadRegDWORD $0 HKCU "${UNINSTALL_KEY}" "StartMenuShortcuts"
  ${IfNot} ${Errors}
    StrCpy $StartMenuShortcuts $0
  ${EndIf}
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "/DESKTOPSHORTCUT=" $1
  ${IfNot} ${Errors}
    ${If} $1 != "0"
    ${AndIf} $1 != "1"
      SetErrorLevel 2
      Abort "DESKTOPSHORTCUT 必须为 0 或 1。"
    ${EndIf}
    StrCpy $DesktopShortcut $1
  ${EndIf}
  ClearErrors
  ${GetOptions} $0 "/STARTMENUSHORTCUT=" $1
  ${IfNot} ${Errors}
    ${If} $1 != "0"
    ${AndIf} $1 != "1"
      SetErrorLevel 2
      Abort "STARTMENUSHORTCUT 必须为 0 或 1。"
    ${EndIf}
    StrCpy $StartMenuShortcuts $1
  ${EndIf}
FunctionEnd

Function ShortcutOptionsPage
  !insertmacro MUI_HEADER_TEXT "$(CageShortcutsTitle)" "$(CageShortcutsHelp)"
  nsDialogs::Create 1018
  Pop $0
  ${If} $0 == error
    Abort
  ${EndIf}
  ${NSD_CreateCheckbox} 0 8u 100% 16u "$(CageDesktopShortcut)"
  Pop $DesktopShortcutControl
  ${NSD_SetState} $DesktopShortcutControl $DesktopShortcut
  ${NSD_CreateCheckbox} 0 36u 100% 16u "$(CageStartMenuShortcuts)"
  Pop $StartMenuShortcutsControl
  ${NSD_SetState} $StartMenuShortcutsControl $StartMenuShortcuts
  ${NSD_OnBack} ShortcutOptionsLeave
  nsDialogs::Show
FunctionEnd

Function ShortcutOptionsLeave
  ${NSD_GetState} $DesktopShortcutControl $DesktopShortcut
  ${NSD_GetState} $StartMenuShortcutsControl $StartMenuShortcuts
FunctionEnd

Function SetDefaultInstallDirectory
  ; NSIS removes /D= from $CMDLINE, so inspect the original command line.
  System::Call 'kernel32::GetCommandLineW() w .r0'
  ClearErrors
  ${GetOptions} $0 "/D=" $1
  ${IfNot} ${Errors}
    Return
  ${EndIf}
  ; Keep upgrades in the registered location, including installations on C:.
  ReadRegStr $0 HKCU "${UNINSTALL_KEY}" "InstallLocation"
  ${If} $0 != ""
    StrCpy $INSTDIR $0
    Return
  ${EndIf}
  System::Call 'kernel32::GetDriveTypeW(w "D:\") i .r0'
  ${If} $0 == 3
    StrCpy $INSTDIR "D:\CCBox"
  ${EndIf}
FunctionEnd

!macro CheckStopped FILE
  ${If} ${FileExists} "$INSTDIR\${FILE}"
    ; Exclusive write access also detects images whose VM/controller has no window.
    ; Process exit can precede release of its executable's sharing lock.
    ; Retry sharing/lock violations briefly; never replace an image still in use.
    Push $1
    Push $2
    StrCpy $1 0
    ${Do}
      System::Call 'kernel32::CreateFileW(w "$INSTDIR\${FILE}", i 0x40000000, i 0, p 0, i 3, i 0, p 0) p .r0 ?e'
      Pop $2
      ${If} $0 != -1
        ${ExitDo}
      ${EndIf}
      ${If} $2 != 32
      ${AndIf} $2 != 33
        ${ExitDo}
      ${EndIf}
      IntOp $1 $1 + 1
      ${If} $1 >= 30
        ${ExitDo}
      ${EndIf}
      Sleep 100
    ${Loop}
    Pop $2
    Pop $1
    ${If} $0 == -1
      StrCpy $HelperExit "application_file_in_use"
      SetErrorLevel 2
      !ifdef __UNINSTALL__
        Call un.WriteInstallDiagnostic
        MessageBox MB_OK|MB_ICONEXCLAMATION "$(CageQuitBeforeInstall)" /SD IDOK
      !endif
      Abort "$(CageQuitBeforeInstall)"
    ${EndIf}
    System::Call 'kernel32::CloseHandle(p r0)'
  ${EndIf}
!macroend

Function .onInit
  StrCpy $InstallOutcome "running"
  StrCpy $HelperExit ""
  ${GetParameters} $0
  ${GetOptions} $0 "/DIAGNOSTICS=" $DiagnosticFile
  StrCpy $DiagnosticArguments ""
  ${If} $DiagnosticFile != ""
    StrCpy $DiagnosticArguments '-Diagnostics "$DiagnosticFile.helper.json"'
  ${EndIf}
  !insertmacro InstallPhase "initializing"
  SetShellVarContext current
  SetRegView 64
  ${IfNot} ${IsNativeAMD64}
    MessageBox MB_ICONSTOP "$(CagePlatformRequired)"
    SetErrorLevel 1633
    Quit
  ${EndIf}
  ReadRegStr $0 HKLM "SOFTWARE\Microsoft\Windows NT\CurrentVersion" "CurrentBuildNumber"
  ${If} $0 < 19045
    MessageBox MB_ICONSTOP "$(CageWindowsRequired)"
    SetErrorLevel 1633
    Quit
  ${EndIf}
  Call SetDefaultInstallDirectory
  Call LoadShortcutOptions
  StrCpy $UpdateMode "0"
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "/UPDATE" $1
  ${IfNot} ${Errors}
    StrCpy $UpdateMode "1"
    SetSilent silent
  ${EndIf}
FunctionEnd

Function RequireRegisteredUpgradeDirectory
  ReadRegStr $0 HKCU "${UNINSTALL_KEY}" "InstallLocation"
  ${If} $0 == ""
    Return
  ${EndIf}
  GetFullPathName $1 "$0"
  GetFullPathName $2 "$INSTDIR"
  ${If} $1 != $2
    StrCpy $HelperExit "registered_upgrade_directory_mismatch"
    SetErrorLevel 2
    Abort "$(CageUpgradeDirectoryError)"
  ${EndIf}
FunctionEnd

Function CheckDestination
  Call RequireRegisteredUpgradeDirectory
  StrCpy $RegisteredLauncher "CCBox.exe"
  ${GetRoot} "$INSTDIR" $0
  ${If} $0 == ""
  ${OrIf} $INSTDIR == $0
  ${OrIf} $INSTDIR == "$0\"
    SetErrorLevel 2
    Abort "$(CageChooseAppFolder)"
  ${EndIf}
  StrCpy $ExistingInstall "0"
  IfFileExists "$INSTDIR\ccBox.install-id" existing
  ; IfFileExists with a wildcard also matches an empty directory.
  ${DirState} "$INSTDIR" $0
  ${If} $0 == 1
    Goto foreign
  ${EndIf}
  ${If} $0 == -1
  ${AndIf} ${FileExists} "$INSTDIR"
    Goto foreign
  ${EndIf}
  Goto done
  existing:
    FileOpen $0 "$INSTDIR\ccBox.install-id" r
    FileRead $0 $1
    FileClose $0
    ${If} $1 != "${APP_ID}"
      Goto foreign
    ${EndIf}
    StrCpy $ExistingInstall "1"
    ; A pre-rename automatic updater may roll back after NSIS returns.
    ; Its backup has only Cage.exe. Use the compatible path for this
    ; transition so shortcuts still work on both sides of the transaction.
    ${If} $UpdateMode == "1"
    ${AndIfNot} ${FileExists} "$INSTDIR\CCBox.exe"
    ${AndIf} ${FileExists} "$INSTDIR\Cage.exe"
    ${AndIf} ${FileExists} "$INSTDIR\resources\cage.exe"
      StrCpy $RegisteredLauncher "Cage.exe"
    ${EndIf}
    ; Never stop processes by their name or force-close user workloads.
    !insertmacro CheckStopped "CCBox.exe"
    !insertmacro CheckStopped "Cage.exe"
    !insertmacro CheckStopped "resources\ccbox-core.exe"
    !insertmacro CheckStopped "resources\cage.exe"
    !insertmacro CheckStopped "resources\mihomo.exe"
    !insertmacro CheckStopped "resources\runtime\qemu\qemu-system-x86_64.exe"
    Goto done
  foreign:
    SetErrorLevel 2
    Abort "$(CageFolderInUse)"
  done:
    ClearErrors
FunctionEnd

Function RestorePreservedFiles
  nsExec::ExecToStack '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File "$PLUGINSDIR\installation-files.ps1" -Operation restore -Target "$BackupDir" -Source "$StageDir" -Receipt "$TransactionRecord" $DiagnosticArguments'
  Pop $0
  Pop $1
  ${If} $0 != 0

    SetErrorLevel 2
    Abort "$(CageRestorePending)"
  ${EndIf}
  ; The installation folder was kept, so the previous entries move back into it.
  nsExec::ExecToStack '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File "$PLUGINSDIR\installation-files.ps1" -Operation attach -Target "$INSTDIR" -Source "$BackupDir" $DiagnosticArguments'
  Pop $0
  Pop $1
  ${If} $0 != 0

    SetErrorLevel 2
    Abort "$(CageRestoreFailed)"
  ${EndIf}
  nsExec::ExecToStack '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File "$PLUGINSDIR\installation-files.ps1" -Operation complete -Target "$INSTDIR" -Receipt "$TransactionRecord" $DiagnosticArguments'
  Pop $0
  Pop $1
  ${If} $0 != 0
    SetErrorLevel 2
    Abort "$(CageFilesReviewPending)"
  ${EndIf}
FunctionEnd

Section "CCBox" Main
  !insertmacro InstallPhase "acquiring_installation_lock"
  !insertmacro AcquireInstallationMutex
  StrCpy $TransactionRecord "$INSTDIR.ccbox-installation.json"
  ${If} ${FileExists} "$TransactionRecord"
    SetErrorLevel 2
    Abort "$(CagePendingTransaction)"
  ${EndIf}
  !insertmacro InstallPhase "checking_destination"
  Call CheckDestination
  !insertmacro InstallPhase "preparing_staging_directory"
  ${GetParent} "$INSTDIR" $0
  StrCmp $0 "" stage_failed
  ClearErrors
  CreateDirectory "$0\"
  IfErrors stage_failed
  GetTempFileName $StageDir "$0\"
  IfErrors stage_failed
  StrCmp $StageDir "" stage_failed
  Delete "$StageDir"
  IfErrors stage_failed
  ; Only clean up a directory created by this run. Never reuse an existing path.
  System::Call 'kernel32::CreateDirectoryW(w "$StageDir", p 0) i .r1'
  StrCmp $1 0 stage_failed
  SetOutPath "$StageDir"
  IfErrors stage_cleanup
  GetTempFileName $1 "$StageDir"
  IfErrors stage_cleanup
  StrCmp $1 "" stage_cleanup
  Delete "$1"
  IfErrors stage_cleanup stage_ready
  stage_cleanup:
    SetOutPath "$TEMP"
    RMDir "$StageDir"
  stage_failed:
    SetErrorLevel 2
    MessageBox MB_OK|MB_ICONSTOP "$(CageStageFailed)" /SD IDOK
    Abort "$(CageStageFailed)"
  stage_ready:
  !insertmacro InstallPhase "unpacking_application"
  SetDetailsPrint textonly
  DetailPrint "正在安装 CCBox 组件…"
  SetDetailsPrint listonly
  ClearErrors
!ifdef CCBOX_FULL_INSTALL
  ; QCOW2 clusters are already compressed. Avoid compressing them again.
  File /r /x base-images "${APP_DIR}\*"
  SetOutPath "$StageDir\resources\base-images"
  SetCompress off
  File "${APP_DIR}\resources\base-images\ccbox-base-debian13-amd64.qcow2"
  SetCompress auto
  SetOutPath "$StageDir"
!else
!ifdef NSIS_WIN32_MAKENSIS
  File /r "${APP_DIR}\*"
!else
  File /r "${APP_DIR}/*"
!endif
!endif
  SetDetailsPrint both
  WriteUninstaller "$StageDir\Uninstall.exe"
  ${If} ${Errors}
    SetOutPath "$TEMP"
    RMDir /r "$StageDir"
    SetErrorLevel 2
    Abort "$(CageUnpackFailed)"
  ${EndIf}

  !insertmacro InstallPhase "detecting_webview_runtime"
!ifdef CCBOX_LITE_INSTALL
  ; The staged launcher can run native setup without WebView2 or a CCBox profile.
  StrCpy $1 "interactive"
  ${If} ${Silent}
    StrCpy $1 "silent"
  ${EndIf}
  ClearErrors
  ExecWait '"$StageDir\CCBox.exe" --setup-webview2 $LANGUAGE $1' $0
  ${If} ${Errors}
    StrCpy $0 1
  ${EndIf}
  StrCpy $HelperExit $0
  Call WriteInstallDiagnostic
  ${If} $0 != 0
    SetOutPath "$TEMP"
    RMDir /r "$StageDir"
    ${If} $0 == 1602
      SetErrorLevel 1602
      Quit
    ${EndIf}
    SetErrorLevel 2
    Abort "$(CageWebViewFailed)"
  ${EndIf}
!else
  SetRegView 32
  ReadRegStr $0 HKLM "SOFTWARE\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_APP_ID}" "pv"
  ReadRegStr $1 HKCU "Software\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_APP_ID}" "pv"
  SetRegView 64
  ${If} $0 == ""
  ${OrIf} $0 == "0.0.0.0"
    ${If} $1 == ""
    ${OrIf} $1 == "0.0.0.0"
      DetailPrint "$(CageInstallingWebView)"
      !insertmacro InstallPhase "installing_webview_runtime"
!ifdef CCBOX_LIGHT_UPDATE
      ; The existing application requires WebView2. If it has been removed,
      ; stop before replacing any files. Only the full installer can repair it.
      StrCpy $0 1
!else
      ExecWait '"$StageDir\resources\runtime\MicrosoftEdgeWebView2RuntimeInstallerX64.exe" /silent /install' $0
!endif
      StrCpy $HelperExit $0
      Call WriteInstallDiagnostic
      ${If} $0 != 0
        SetOutPath "$TEMP"
        RMDir /r "$StageDir"
        SetErrorLevel 2
        Abort "$(CageWebViewFailed)"
      ${EndIf}
    ${EndIf}
  ${EndIf}
!endif

  SetOutPath "$TEMP"
  StrCpy $BackupDir ""
  ${If} $ExistingInstall == "1"
    ${GetParent} "$INSTDIR" $0
    GetTempFileName $BackupDir "$0"
    Delete "$BackupDir"
  ${EndIf}
  InitPluginsDir
  SetOutPath "$PLUGINSDIR"
  File /oname=installation-files.ps1 "installation-files.ps1"
  File /oname=verified-file-deletion.cs "verified-file-deletion.cs"
  ; Keep NSIS's System.dll out of the PowerShell compiler working directory.
  SetOutPath "$TEMP"
  DetailPrint "$(CageCheckingFiles)"
  !insertmacro InstallPhase "preparing_file_transaction"
  ; Keep current and legacy data paths in place even if a VM holds a disk open.
  nsExec::ExecToStack '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File "$PLUGINSDIR\installation-files.ps1" -Operation prepare -Target "$StageDir" -Source "$INSTDIR" -Backup "$BackupDir" -Receipt "$TransactionRecord" -KeepApplicationData $DiagnosticArguments'
  Pop $0
  Pop $1
  StrCpy $HelperExit $0
  Call WriteInstallDiagnostic

  ${If} $0 != 0
    RMDir /r "$StageDir"
    SetErrorLevel 2
    Abort "$(CagePreservationFailed)"
  ${EndIf}
  ${If} $ExistingInstall == "1"
    !insertmacro InstallPhase "moving_previous_application"
    ; The installation folder itself stays; only its program and personal
    ; entries move, so kept data and open handles below it are untouched.
    nsExec::ExecToStack '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File "$PLUGINSDIR\installation-files.ps1" -Operation detach -Target "$BackupDir" -Source "$INSTDIR" -Receipt "$TransactionRecord" $DiagnosticArguments'
    Pop $0
    Pop $1
    StrCpy $HelperExit $0
    Call WriteInstallDiagnostic
    ${If} $0 != 0

      nsExec::ExecToStack '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File "$PLUGINSDIR\installation-files.ps1" -Operation complete -Target "$INSTDIR" -Receipt "$TransactionRecord" $DiagnosticArguments'
      Pop $0
      Pop $1
      RMDir /r "$StageDir"
      SetErrorLevel 2
      Abort "$(CageMoveFailed)"
    ${EndIf}
    DetailPrint "$(CageRestoringPersonalFiles)"
    !insertmacro InstallPhase "moving_personal_files"
    nsExec::ExecToStack '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File "$PLUGINSDIR\installation-files.ps1" -Operation move -Target "$StageDir" -Source "$BackupDir" -Receipt "$TransactionRecord" $DiagnosticArguments'
    Pop $0
    Pop $1
    StrCpy $HelperExit $0
    Call WriteInstallDiagnostic

    ${If} $0 != 0
      Call RestorePreservedFiles
      RMDir /r "$StageDir"
      SetErrorLevel 2
      Abort "$(CagePersonalFilesFailed)"
    ${EndIf}
  ${Else}
    RMDir "$INSTDIR"
  ${EndIf}
  !insertmacro InstallPhase "publishing_application"
  ClearErrors
  ${If} $BackupDir != ""
  ${OrIf} ${FileExists} "$INSTDIR\*.*"
    ; The kept installation folder receives the staged entries one by one.
    ; This also works when another process holds a pre-created empty folder open.
    StrCpy $2 ""
    ${If} $BackupDir == ""
      StrCpy $2 "-RequireEmptyDestination"
    ${EndIf}
    nsExec::ExecToStack '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File "$PLUGINSDIR\installation-files.ps1" -Operation attach -Target "$INSTDIR" -Source "$StageDir" $2 $DiagnosticArguments'
    Pop $0
    Pop $1
    StrCpy $HelperExit $0
    Call WriteInstallDiagnostic
    ${If} $0 != 0

      SetErrors
    ${EndIf}
  ${Else}
    Rename "$StageDir" "$INSTDIR"
  ${EndIf}
  ${If} ${Errors}
    ${If} $BackupDir != ""
      Call RestorePreservedFiles
      RMDir /r "$StageDir"
      SetErrorLevel 2
      Abort "$(CageInstallRolledBack)"
    ${EndIf}
    nsExec::ExecToStack '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File "$PLUGINSDIR\installation-files.ps1" -Operation abandon -Target "$INSTDIR" -Receipt "$TransactionRecord" $DiagnosticArguments'
    Pop $0
    Pop $1
    ${If} $0 != 0

      SetErrorLevel 2
      Abort "$(CageInstallReviewRequired)"
    ${EndIf}
    RMDir /r "$StageDir"
    SetErrorLevel 2
    Abort "$(CageInstallFailed)"
  ${EndIf}
  ${If} $BackupDir != ""
    !insertmacro InstallPhase "cleaning_previous_application"
    DetailPrint "$(CageCleaningFiles)"
    nsExec::ExecToStack '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File "$PLUGINSDIR\installation-files.ps1" -Operation cleanup -Target "$INSTDIR" -Source "$BackupDir" -Receipt "$TransactionRecord" $DiagnosticArguments'
    Pop $0
    Pop $1
    StrCpy $HelperExit $0
    Call WriteInstallDiagnostic

    ${If} $0 != 0
      DetailPrint "$(CageRetainedFiles)"
      SetErrorLevel 2
      Abort "$(CageFilesRestoreRequired)"
    ${EndIf}
  ${Else}
    !insertmacro InstallPhase "completing_file_transaction"
    nsExec::ExecToStack '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File "$PLUGINSDIR\installation-files.ps1" -Operation complete -Target "$INSTDIR" -Receipt "$TransactionRecord" $DiagnosticArguments'
    Pop $0
    Pop $1
    StrCpy $HelperExit $0
    Call WriteInstallDiagnostic
    ${If} $0 != 0
      SetErrorLevel 2
      Abort "$(CageReceiptFailed)"
    ${EndIf}
  ${EndIf}
  !insertmacro InstallPhase "registering_installation"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "CCBox"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "Publisher" "CCBox"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "URLInfoAbout" "https://ccbox.org/"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" '$\"$INSTDIR\Uninstall.exe$\"'
  WriteRegStr HKCU "${UNINSTALL_KEY}" "QuietUninstallString" '$\"$INSTDIR\Uninstall.exe$\" /S'
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\$RegisteredLauncher,0"
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" 1
  SetOutPath "$INSTDIR"
  ${If} $DesktopShortcut == 1
    CreateShortcut "$DESKTOP\CCBox.lnk" "$INSTDIR\$RegisteredLauncher"
  ${Else}
    Delete "$DESKTOP\CCBox.lnk"
  ${EndIf}
  ${If} $StartMenuShortcuts == 1
    CreateDirectory "$SMPROGRAMS\CCBox"
    CreateShortcut "$SMPROGRAMS\CCBox\CCBox.lnk" "$INSTDIR\$RegisteredLauncher"
    Delete "$SMPROGRAMS\CCBox\Uninstall CCBox.lnk"
    CreateShortcut "$SMPROGRAMS\CCBox\卸载 CCBox.lnk" "$INSTDIR\Uninstall.exe"
  ${Else}
    Delete "$SMPROGRAMS\CCBox\CCBox.lnk"
    Delete "$SMPROGRAMS\CCBox\Uninstall CCBox.lnk"
    Delete "$SMPROGRAMS\CCBox\卸载 CCBox.lnk"
    RMDir "$SMPROGRAMS\CCBox"
  ${EndIf}
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "DesktopShortcut" $DesktopShortcut
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "StartMenuShortcuts" $StartMenuShortcuts
  !insertmacro InstallPhase "completed"
  SetErrorLevel 0
SectionEnd

Function un.EnvironmentOptions
  !insertmacro MUI_HEADER_TEXT "卸载 CCBox" "请选择要在这台电脑上保留的内容。"
  nsDialogs::Create 1018
  Pop $0
  ${If} $0 == error
    SetErrorLevel 2
    Quit
  ${EndIf}
  ${NSD_CreateLabel} 0 0 100% 30u "将从以下目录卸载 CCBox：$\r$\n$INSTDIR"
  Pop $0
  ${NSD_CreateCheckbox} 0 38u 100% 16u "保留我的 Debian 环境（推荐）"
  Pop $KeepEnvironmentControl
  ${NSD_SetState} $KeepEnvironmentControl ${BST_CHECKED}
  ${NSD_CreateLabel} 0 60u 100% 78u "保留虚拟磁盘、已安装的软件和文件，重装 CCBox 后可以继续使用。$\r$\n$\r$\n取消勾选并再次确认后，将永久删除本机的 Debian 环境。主机上的项目、共享文件夹和账户设置仍会保留。"
  Pop $0
  nsDialogs::Show
FunctionEnd

Function un.ReadEnvironmentOptions
  ${NSD_GetState} $KeepEnvironmentControl $KeepEnvironment
FunctionEnd

Function un.onInit
  StrCpy $KeepEnvironment ${BST_CHECKED}
  StrCpy $InstallOutcome "running"
  StrCpy $HelperExit ""
  StrCpy $DiagnosticArguments ""
  ${GetParameters} $0
  ${GetOptions} $0 "/DIAGNOSTICS=" $DiagnosticFile
  ${If} $DiagnosticFile != ""
    StrCpy $DiagnosticArguments '-Diagnostics "$DiagnosticFile.helper.json"'
  ${EndIf}
  !insertmacro UninstallPhase "checking_installation_identity"
  SetShellVarContext current
  SetRegView 64
  FileOpen $0 "$INSTDIR\ccBox.install-id" r
  FileRead $0 $1
  FileClose $0
  ${If} $1 != "${APP_ID}"
    StrCpy $HelperExit "identity_mismatch"
    Call un.WriteInstallDiagnostic
    SetErrorLevel 2
    Abort "$(CageInvalidInstallFolder)"
  ${EndIf}
FunctionEnd

Section "Uninstall"
  !insertmacro UninstallPhase "acquiring_installation_lock"
  !insertmacro AcquireInstallationMutex
  !insertmacro UninstallPhase "checking_pending_transaction"
  ${If} ${FileExists} "$INSTDIR.ccbox-installation.json"
    StrCpy $HelperExit "pending_install_transaction"
    Call un.WriteInstallDiagnostic
    SetErrorLevel 2
    Abort "$(CageUninstallPendingTransaction)"
  ${EndIf}
  InitPluginsDir
  SetOutPath "$PLUGINSDIR"
  File /oname=installation-files.ps1 "installation-files.ps1"
  File /oname=verified-file-deletion.cs "verified-file-deletion.cs"
  File /oname=install-files.json "${FILE_MANIFEST}"
  ; PowerShell 5.1 Add-Type must not resolve NSIS's native System.dll as a
  ; managed compiler reference from the plugin working directory.
  SetOutPath "$TEMP"
  !insertmacro UninstallPhase "checking_stopped_processes"
  !insertmacro CheckStopped "CCBox.exe"
  !insertmacro CheckStopped "Cage.exe"
  !insertmacro CheckStopped "resources\runtime\qemu\qemu-system-x86_64.exe"
  !insertmacro UninstallPhase "releasing_idle_controller"
  nsExec::ExecToStack '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File "$PLUGINSDIR\installation-files.ps1" -Operation retire -Target "$INSTDIR" -Manifest "$PLUGINSDIR\install-files.json" $DiagnosticArguments'
  Pop $0
  Pop $1
  ${If} $0 != 0
    StrCpy $HelperExit $0
    Call un.WriteInstallDiagnostic
    SetErrorLevel 2
    MessageBox MB_OK|MB_ICONEXCLAMATION "$(CageQuitBeforeInstall)" /SD IDOK
    Abort "$(CageQuitBeforeInstall)"
  ${EndIf}
  !insertmacro CheckStopped "CCBox.exe"
  !insertmacro CheckStopped "Cage.exe"
  !insertmacro CheckStopped "resources\ccbox-core.exe"
  !insertmacro CheckStopped "resources\cage.exe"
  !insertmacro CheckStopped "resources\mihomo.exe"
  !insertmacro CheckStopped "resources\runtime\qemu\qemu-system-x86_64.exe"
  ; Only an explicit interactive opt-out may start the separate confirmation.
  ${IfNot} ${Silent}
  ${AndIf} $KeepEnvironment == ${BST_UNCHECKED}
    !insertmacro UninstallPhase "confirming_debian_removal"
    nsExec::ExecToStack '"$INSTDIR\resources\ccbox-core.exe" uninstall-debian'
    Pop $0
    Pop $1
    ${If} $0 != 0
      StrCpy $HelperExit $0
      Call un.WriteInstallDiagnostic
      SetErrorLevel 2
      ${If} $0 == 3
        Abort "已取消卸载，原有环境已保留。"
      ${EndIf}
      Abort "未能安全删除 Debian 环境。请检查存储位置并停止正在运行的环境。如只需卸载 CCBox，请勾选保留环境。"
    ${EndIf}
  ${EndIf}
  !insertmacro UninstallPhase "removing_owned_files"
  nsExec::ExecToStack '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File "$PLUGINSDIR\installation-files.ps1" -Operation uninstall -Target "$INSTDIR" -Manifest "$PLUGINSDIR\install-files.json" $DiagnosticArguments'
  Pop $0
  Pop $1
  StrCpy $HelperExit $0
  Call un.WriteInstallDiagnostic

  ${If} $0 != 0
    SetErrorLevel 2
    Abort "$(CageUninstallFilesInUse)"
  ${EndIf}
  !insertmacro UninstallPhase "removing_shortcuts_and_registration"
  Delete "$DESKTOP\CCBox.lnk"
  Delete "$SMPROGRAMS\CCBox\CCBox.lnk"
  Delete "$SMPROGRAMS\CCBox\Uninstall CCBox.lnk"
  Delete "$SMPROGRAMS\CCBox\卸载 CCBox.lnk"
  RMDir "$SMPROGRAMS\CCBox"
  DeleteRegKey HKCU "${UNINSTALL_KEY}"
  !insertmacro UninstallPhase "removing_install_directory"
  RMDir "$INSTDIR"
SectionEnd
