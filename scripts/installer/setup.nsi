; 银狼 · Silver Wolf Launcher —— Windows 安装包（NSIS / Modern UI 2）
;
; 由 scripts/installer/build-installer.ps1 调用，不要直接 makensis。
; 传入的 define：APP_VERSION APP_VERSION4 SOURCE_DIR OUTFILE ICON_FILE ASSETS_DIR
; 版本号只有一个来源：internal/version/version.go。
;
; 三条不能动的边界：
;   1) RequestExecutionLevel user —— 安装全程不需要管理员权限，不碰 HKLM、
;      不改系统代理 / hosts / 证书存储 / Defender 排除项、不动游戏目录。
;      私服模式需要的 UAC 由启动器自己按需申请，与安装无关。
;   2) 程序装在 %LOCALAPPDATA%\Programs\SilverWolfLauncher；用户数据在
;      %APPDATA%\SilverWolfLauncher（代码里的 config.Dir()）。两者互不包含，
;      所以卸载删程序目录不会碰到配置、日志、路径、MOD。
;   3) 包里只有本程序自己的 exe 和文档。XXMI / SRMI / 3DMigoto /
;      March7thHoney / 游戏本体一律不进包，也不因为用户配过某个目录就把它复制进来。

Unicode true
; 不加 ManifestDPIAware：DPI 感知会让 NSIS 按新字体度量放大控件，
; 却不放大对话框本身（实测 150% 缩放下正文被窗口右边切掉）。
; 不感知则由 Windows 整体虚拟化缩放，布局正确，代价是位图略微变软——
; 这也是绝大多数安装包的实际表现。
RequestExecutionLevel user
SetCompressor /SOLID lzma
SetCompressorDictSize 32

; 构建参数（版本号、暂存目录、输出路径、图标、位图）由 build-installer.ps1
; 写进 .local\installer-defines.nsh，这里 !include 进来。
;
; 为什么不走命令行的 /DNAME=value：仓库路径里有空格（"Silver Wolf Launcher"），
; 而 makensis 的 /D 解析不把值里的引号当分组符——命令行传路径必炸。
; 写进文件里就没有这层转义问题。
!ifndef SW_DEFINES
  !define SW_DEFINES "..\..\.local\installer-defines.nsh"
!endif

!ifndef APP_VERSION
  !include "${SW_DEFINES}"
!endif

!ifndef APP_VERSION
  !error "APP_VERSION 未定义——不要直接 makensis，用 scripts\installer\build-installer.ps1"
!endif
!ifndef SOURCE_DIR
  !error "SOURCE_DIR 未定义——安装包内容必须来自打包暂存目录"
!endif
!ifndef OUTFILE
  !error "OUTFILE 未定义"
!endif
!ifndef ICON_FILE
  !error "ICON_FILE 未定义"
!endif
!ifndef ASSETS_DIR
  !define ASSETS_DIR "assets"
!endif

!define APP_DISPLAY "Silver Wolf Launcher"
!define APP_EXE "SilverWolf.exe"
; main.go 里 Wails 主窗口的标题。运行检测先靠它找窗口，找不到再靠文件锁。
!define APP_TITLE "银狼 · Silver Wolf"
!define APP_PUBLISHER "Jim Qiu"
!define APP_URL "https://github.com/Jimqiu1003/silver-wolf-launcher"
!define REG_UNINST "Software\Microsoft\Windows\CurrentVersion\Uninstall\SilverWolfLauncher"

Name "${APP_DISPLAY} ${APP_VERSION}"
OutFile "${OUTFILE}"
BrandingText "SILVER WOLF"
InstallDir "$LOCALAPPDATA\Programs\SilverWolfLauncher"
; 升级：读回上次装在哪，默认就用那里，不另起一个目录
InstallDirRegKey HKCU "${REG_UNINST}" "InstallLocation"

VIProductVersion "${APP_VERSION4}"
VIAddVersionKey "ProductName" "${APP_DISPLAY}"
VIAddVersionKey "FileDescription" "${APP_DISPLAY} 安装程序"
VIAddVersionKey "FileVersion" "${APP_VERSION}"
VIAddVersionKey "ProductVersion" "${APP_VERSION}"
VIAddVersionKey "CompanyName" "${APP_PUBLISHER}"
VIAddVersionKey "LegalCopyright" "Character art belongs to HoYoverse; personal non-commercial use only"

; ---- 外观 ---------------------------------------------------------------
; 安装页要显示真实步骤，而不是一个"显示详情"折叠条
ShowInstDetails show

!define MUI_ICON "${ICON_FILE}"
!define MUI_UNICON "${ICON_FILE}"
!define MUI_ABORTWARNING

; ---- 配色 ---------------------------------------------------------------
;
; 为什么是「深色标题带 + 浅色内容区」而不是整窗深色：
;
; NSIS 的 SetCtlColors 只对 STATIC 生效。EDIT / BUTTON / CHECKBOX 的颜色改不动，
; 它们永远按系统标准控件的配色画。整窗深色时这些控件的文字仍是黑色——深底黑字，
; 实测在 Windows 11 深色主题下完全不可读（复选框文字、浏览按钮、路径框）。
;
; 反过来，只要内容区是浅色，所有原生控件的对比度天然是对的，也不受系统主题影响。
; 品牌感交给左边那块 164x314 的深色面板和顶部深色标题带，两者都是位图/STATIC，
; 颜色完全可控。
!define SW_PAGE_BG "F7F8FA"   ; 内容区底色
!define SW_PAGE_FG "16181D"   ; 内容区正文
!define SW_MUTED   "5C6270"   ; 次级说明
!define SW_LINE    "DDE0E8"   ; 分隔线
!define SW_HDR_BG  "12141C"   ; 顶部标题带（必须与 header.bmp 逐像素一致）
!define SW_HDR_FG  "F2F3F7"
!define SW_HDR_SUB "9AA0B8"
!define SW_OK      "1F7A4D"
!define SW_WARN    "8A5A00"

; 欢迎页与完成页的整页底色 / 文字色
!define MUI_BGCOLOR "${SW_PAGE_BG}"
!define MUI_TEXTCOLOR "${SW_PAGE_FG}"
!define MUI_HEADERIMAGE
!define MUI_HEADERIMAGE_RIGHT
!define MUI_HEADERIMAGE_BITMAP "${ASSETS_DIR}\header.bmp"
!define MUI_WELCOMEFINISHPAGE_BITMAP "${ASSETS_DIR}\sidebar.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "${ASSETS_DIR}\sidebar.bmp"
!define MUI_CUSTOMFUNCTION_GUIINIT SwGuiInit
!define MUI_CUSTOMFUNCTION_UNGUIINIT un.SwGuiInit

; 进度页沿用系统默认配色：深色覆盖会让日志框变深、正文仍是黑的
!define MUI_INSTFILESPAGE_PROGRESSBAR smooth

!include MUI2.nsh
!include LogicLib.nsh
!include FileFunc.nsh
!include WinMessages.nsh

!define MUI_WELCOMEPAGE_TITLE "$(STR_WELCOME_TITLE)"
!define MUI_WELCOMEPAGE_TEXT "$(STR_WELCOME_TEXT)"
!define MUI_WELCOMEPAGE_TITLE_3LINES
!define MUI_FINISHPAGE_TITLE "$(STR_FINISH_TITLE)"
!define MUI_FINISHPAGE_TEXT "$(STR_FINISH_TEXT)"
!define MUI_FINISHPAGE_RUN "$INSTDIR\${APP_EXE}"
!define MUI_FINISHPAGE_RUN_TEXT "$(STR_FINISH_RUN)"
!define MUI_FINISHPAGE_NOREBOOTSUPPORT
!define MUI_UNCONFIRMPAGE_TEXT_TOP "$(STR_UNCONFIRM)"

; ---- 页面 ---------------------------------------------------------------
!insertmacro MUI_PAGE_WELCOME
Page custom SwInstallShow SwInstallLeave
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

; 语言必须在 LangString 之前加载：${LANG_SIMPCHINESE} 是 LoadLanguageFile 给出的
; 常量，没加载就全落到默认的 1033，中文字符串会被静默丢弃。
; 顺序也必须是 pages → languages → LangString：MUI 自己的页面字符串在
; MUI_PAGE_* 里注册，反了那几个页面标题会变空。
!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "English"

; ---- 文案（中英双语，按系统语言自动选，不弹语言选择框）------------------
LangString STR_WELCOME_TITLE ${LANG_SIMPCHINESE} "欢迎使用 ${APP_DISPLAY}"
LangString STR_WELCOME_TITLE ${LANG_ENGLISH}     "Welcome to ${APP_DISPLAY}"

; MUI 的标签是 SS_LEFT，只在空格处断行；中文没有空格，一整段会被右边裁掉。
; 所以中文文案一律手写 $\r$\n 断行，单行不超过约 22 个汉字。
LangString STR_WELCOME_TEXT ${LANG_SIMPCHINESE} "${APP_DISPLAY} ${APP_VERSION}$\r$\n$\r$\n星穹铁道的统一启动器。$\r$\n官方服与私服一键切换，$\r$\nXXMI / SRMI / 3DMigoto 集中管理。$\r$\n$\r$\n安装到当前用户目录，$\r$\n不需要管理员权限。$\r$\n$\r$\n点击「下一步」继续。"
LangString STR_WELCOME_TEXT ${LANG_ENGLISH}     "${APP_DISPLAY} ${APP_VERSION}$\r$\n$\r$\nOne launcher for Honkai: Star Rail.$\r$\nSwitch between the official and$\r$\nprivate servers. XXMI / SRMI /$\r$\n3DMigoto in one place.$\r$\n$\r$\nInstalls into your user profile:$\r$\nno administrator rights.$\r$\n$\r$\nClick Next to continue."

LangString STR_INSTALL_TITLE ${LANG_SIMPCHINESE} "安装位置与快捷方式"
LangString STR_INSTALL_TITLE ${LANG_ENGLISH}     "Install location and shortcuts"

LangString STR_SUB_NEW ${LANG_SIMPCHINESE} "选择程序装在哪里，以及要创建哪些快捷方式。"
LangString STR_SUB_NEW ${LANG_ENGLISH}     "Choose install location and shortcuts."
LangString STR_SUB_UP  ${LANG_SIMPCHINESE} "在现有安装上升级到 ${APP_VERSION}，保留全部配置。"
LangString STR_SUB_UP  ${LANG_ENGLISH}     "Upgrading this install to ${APP_VERSION}, settings kept."

LangString STR_INTRO      ${LANG_SIMPCHINESE} "程序文件放在下面的目录；配置与日志在$\r$\n%APPDATA%\SilverWolfLauncher，卸载时不会删除。"
LangString STR_INTRO      ${LANG_ENGLISH}     "Program files go to the folder below.$\r$\nSettings and logs live in$\r$\n%APPDATA%\SilverWolfLauncher and survive uninstall."
LangString STR_WHERE      ${LANG_SIMPCHINESE} "安装位置"
LangString STR_WHERE      ${LANG_ENGLISH}     "Install location"
LangString STR_HINT       ${LANG_SIMPCHINESE} "只写入当前用户目录与 HKCU，不会请求管理员权限。"
LangString STR_HINT       ${LANG_ENGLISH}     "Writes only to your user profile and HKCU; never asks for administrator rights."
LangString STR_SHORTCUTS  ${LANG_SIMPCHINESE} "快捷方式"
LangString STR_SHORTCUTS  ${LANG_ENGLISH}     "Shortcuts"
LangString STR_DESKTOP    ${LANG_SIMPCHINESE} "创建桌面快捷方式"
LangString STR_DESKTOP    ${LANG_ENGLISH}     "Create a desktop shortcut"
LangString STR_STARTMENU  ${LANG_SIMPCHINESE} "创建开始菜单快捷方式"
LangString STR_STARTMENU  ${LANG_ENGLISH}     "Create a Start menu shortcut"
LangString STR_BROWSE     ${LANG_SIMPCHINESE} "浏览…"
LangString STR_BROWSE     ${LANG_ENGLISH}     "Browse…"
LangString STR_CHOOSE_DIR ${LANG_SIMPCHINESE} "选择安装目录"
LangString STR_CHOOSE_DIR ${LANG_ENGLISH}     "Choose install folder"

LangString STR_WV2_OK ${LANG_SIMPCHINESE} "WebView2 运行时：已就绪"
LangString STR_WV2_OK ${LANG_ENGLISH}     "WebView2 runtime: ready"
LangString STR_WV2_NO ${LANG_SIMPCHINESE} "WebView2 运行时：未检测到"
LangString STR_WV2_NO ${LANG_ENGLISH}     "WebView2 runtime: not detected"

LangString STR_EMPTY_DIR ${LANG_SIMPCHINESE} "安装位置不能为空。"
LangString STR_EMPTY_DIR ${LANG_ENGLISH}     "The install location cannot be empty."
LangString STR_BAD_CHARS ${LANG_SIMPCHINESE} "路径里不能包含这些字符：  < > | ? * $\""
LangString STR_BAD_CHARS ${LANG_ENGLISH}     "A path cannot contain any of:  < > | ? * $\""
LangString STR_BAD_DIR   ${LANG_SIMPCHINESE} "无法在这个位置创建目录：$\r$\n$\r$\n$0$\r$\n$\r$\n换一个位置，或者先把父目录建好。"
LangString STR_BAD_DIR   ${LANG_ENGLISH}     "Cannot create a folder at:$\r$\n$\r$\n$0$\r$\n$\r$\nPick another location, or create the parent folder first."

LangString STR_RUNNING ${LANG_SIMPCHINESE} "${APP_DISPLAY} 正在运行。$\r$\n$\r$\n点「重试」会请它正常关闭（和点窗口右上角的叉一样），然后继续；你也可以自己关掉再重试。$\r$\n$\r$\n不会强制结束进程。"
LangString STR_RUNNING ${LANG_ENGLISH}     "${APP_DISPLAY} is running.$\r$\n$\r$\nRetry asks it to close the way its window's X button would, then continues. You can also close it yourself and retry.$\r$\n$\r$\nNothing is force-killed."
LangString STR_UNRUNNING ${LANG_SIMPCHINESE} "${APP_DISPLAY} 正在运行，程序文件删不掉。$\r$\n$\r$\n请先关闭它，再点「重试」。"
LangString STR_UNRUNNING ${LANG_ENGLISH}     "${APP_DISPLAY} is running, so its files cannot be removed.$\r$\n$\r$\nClose it, then click Retry."

LangString STR_WV2_PROMPT ${LANG_SIMPCHINESE} "没有检测到 Microsoft Edge WebView2 运行时。$\r$\n$\r$\n${APP_DISPLAY} 的界面靠它渲染；Windows 11 一般自带，精简系统可能没有。$\r$\n$\r$\n现在打开微软官方下载页吗？（装好之后回来重新运行本安装包）"
LangString STR_WV2_PROMPT ${LANG_ENGLISH}     "Microsoft Edge WebView2 Runtime was not found.$\r$\n$\r$\n${APP_DISPLAY} uses it to render its window. Windows 11 normally ships it; trimmed images may not.$\r$\n$\r$\nOpen Microsoft's official download page now? (Install it, then run this setup again)"

LangString STR_COPY  ${LANG_SIMPCHINESE} "正在复制程序文件…"
LangString STR_COPY  ${LANG_ENGLISH}     "Copying program files…"
LangString STR_LINKS ${LANG_SIMPCHINESE} "正在创建快捷方式…"
LangString STR_LINKS ${LANG_ENGLISH}     "Creating shortcuts…"
LangString STR_REG   ${LANG_SIMPCHINESE} "正在注册卸载信息…"
LangString STR_REG   ${LANG_ENGLISH}     "Registering uninstall information…"
LangString STR_DONE  ${LANG_SIMPCHINESE} "正在完成安装…"
LangString STR_DONE  ${LANG_ENGLISH}     "Finishing…"

LangString STR_FINISH_TITLE ${LANG_SIMPCHINESE} "安装完成"
LangString STR_FINISH_TITLE ${LANG_ENGLISH}     "Installation complete"
LangString STR_FINISH_TEXT  ${LANG_SIMPCHINESE} "${APP_DISPLAY} ${APP_VERSION} 已安装。$\r$\n配置与日志仍在 AppData，$\r$\n升级与卸载都不会删除。"
LangString STR_FINISH_TEXT  ${LANG_ENGLISH}     "${APP_DISPLAY} ${APP_VERSION} is installed.$\r$\n$\r$\nSettings and logs stay in AppData,$\r$\nacross upgrades and uninstall."
LangString STR_FINISH_RUN   ${LANG_SIMPCHINESE} "立即运行 ${APP_DISPLAY}"
LangString STR_FINISH_RUN   ${LANG_ENGLISH}     "Run ${APP_DISPLAY} now"

LangString STR_UNCONFIRM ${LANG_SIMPCHINESE} "这会移除 ${APP_DISPLAY} 的程序文件与快捷方式。$\r$\n$\r$\n配置、日志、游戏路径、服务端路径和 MOD 都会保留。"
LangString STR_UNCONFIRM ${LANG_ENGLISH}     "This removes ${APP_DISPLAY}'s program files and shortcuts.$\r$\n$\r$\nSettings, logs, game and server paths, and mods are kept."

LangString STR_SEC_MAIN ${LANG_SIMPCHINESE} "${APP_DISPLAY} 程序文件"
LangString STR_SEC_MAIN ${LANG_ENGLISH}     "${APP_DISPLAY} program files"



; ---- 变量 ---------------------------------------------------------------
Var dlg
Var pathEdit
Var wv2Label
Var chkDesktop
Var chkStartMenu
Var running
Var appHwnd
Var isSilent
Var isUpgrade
Var descState
Var startState
Var charIdx
Var charOne
Var sizeKb
Var uiFont
Var uiFontBold

; ---- 通用函数 -----------------------------------------------------------

; 顶部标题带与底部品牌字的着色。
;
; 只碰 STATIC（1034 背景 / 1037 标题 / 1038 副标题 / 1256 品牌字），
; **绝不碰 $HWNDPARENT**：给外层对话框设颜色会连带把孩子控件画成无主题状态，
; 按钮和复选框会变成深底黑字。
Function SwGuiInit
  GetDlgItem $0 $HWNDPARENT 1034
  SetCtlColors $0 "" "${SW_HDR_BG}"
  GetDlgItem $0 $HWNDPARENT 1037
  SetCtlColors $0 "${SW_HDR_FG}" "${SW_HDR_BG}"
  GetDlgItem $0 $HWNDPARENT 1038
  SetCtlColors $0 "${SW_HDR_SUB}" "${SW_HDR_BG}"
  GetDlgItem $0 $HWNDPARENT 1256
  SetCtlColors $0 "6B7180" "${SW_PAGE_BG}"
FunctionEnd

Function un.SwGuiInit
  GetDlgItem $0 $HWNDPARENT 1034
  SetCtlColors $0 "" "${SW_HDR_BG}"
  GetDlgItem $0 $HWNDPARENT 1037
  SetCtlColors $0 "${SW_HDR_FG}" "${SW_HDR_BG}"
  GetDlgItem $0 $HWNDPARENT 1038
  SetCtlColors $0 "${SW_HDR_SUB}" "${SW_HDR_BG}"
  GetDlgItem $0 $HWNDPARENT 1256
  SetCtlColors $0 "6B7180" "${SW_PAGE_BG}"
FunctionEnd

; 卸载器里的 Call 只认 un. 前缀的函数，所以这段要有一份 un. 的副本

; WebView2 运行时检测。微软文档给的做法就是查这三个位置的 pv，
; 0.0.0.0 表示装了但没落地，等同没有。不下载、不静默安装，只判断与提示。
Function CheckWebView2
  StrCpy $0 ""
  ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  ${If} $0 == ""
    ReadRegStr $0 HKLM "SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  ${EndIf}
  ${If} $0 == ""
    ReadRegStr $0 HKCU "Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  ${EndIf}
  ${If} $0 == ""
  ${OrIf} $0 == "0.0.0.0"
    StrCpy $1 "0"
  ${Else}
    StrCpy $1 "1"
  ${EndIf}
FunctionEnd

; 判断程序是否在跑。两条独立证据：
;   a) 主窗口标题命中 —— 还能顺手拿到 HWND，用来礼貌关窗；
;   b) 程序文件被独占 —— 映像映射中时打不开写句柄。
; 只用 a 会在标题改字后失效；只用 b 拿不到 HWND。
Function CheckRunning
  StrCpy $running "0"
  StrCpy $appHwnd 0
  FindWindow $appHwnd "" "${APP_TITLE}"
  ${If} $appHwnd != 0
    StrCpy $running "1"
    Return
  ${EndIf}
  ; 只有文件确实存在时，"打不开写句柄"才等价于"正在运行"。
  ; 文件不存在也会让 FileOpen 报错，那是另一回事，不能当成在跑。
  ${If} ${FileExists} "$INSTDIR\${APP_EXE}"
    ClearErrors
    FileOpen $0 "$INSTDIR\${APP_EXE}" a
    ${If} ${Errors}
      StrCpy $running "1"
    ${Else}
      FileClose $0
    ${EndIf}
  ${EndIf}
FunctionEnd

; 请程序自己退出，被拒才问用户。全程不发 WM_KILL / taskkill。
Function EnsureNotRunning
  Call CheckRunning
  ${If} $running == "0"
    Return
  ${EndIf}

  ${If} $appHwnd != 0
    SendMessage $appHwnd 0x0010 0 0
  ${EndIf}
  Sleep 1500
  Call CheckRunning
  ${If} $running == "0"
    Return
  ${EndIf}

  ${If} $isSilent == "1"
    SetErrorLevel 2
    Quit
  ${EndIf}

sw.loop:
  MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(STR_RUNNING)" IDRETRY sw.retry IDCANCEL sw.cancel
sw.retry:
  ${If} $appHwnd != 0
    SendMessage $appHwnd 0x0010 0 0
  ${EndIf}
  Sleep 1500
  Call CheckRunning
  ${If} $running == "0"
    Return
  ${EndIf}
  Goto sw.loop
sw.cancel:
  Abort
FunctionEnd

; ---- 初始化 -------------------------------------------------------------
Function .onInit
  SetShellVarContext current

  StrCpy $isSilent "0"
  IfSilent 0 +2
    StrCpy $isSilent "1"

  StrCpy $isUpgrade "0"
  ReadRegStr $0 HKCU "${REG_UNINST}" "DisplayVersion"
  ${If} $0 != ""
    StrCpy $isUpgrade "1"
  ${EndIf}

  ; 静默安装没有页面，选项的默认值必须在这里给：两个快捷方式都建
  StrCpy $descState "${BST_CHECKED}"
  StrCpy $startState "${BST_CHECKED}"

  ; 界面字体：系统默认的 MS Shell Dlg 在中文下是 8pt 宋体，偏小偏细。
  ; 句柄只在这里建一次、全程不删除——删了而控件仍握着它，重绘时整行会消失。
  CreateFont $uiFont "Microsoft YaHei UI" 10 400
  CreateFont $uiFontBold "Microsoft YaHei UI" 10 700

  ; 静默安装同样要做运行检测，否则删不掉正在跑的 exe
  ${If} $isSilent == "1"
    Call EnsureNotRunning
  ${EndIf}
FunctionEnd

Function un.onInit
  SetShellVarContext current
  StrCpy $isSilent "0"
  IfSilent 0 +2
    StrCpy $isSilent "1"
  Call un.EnsureNotRunning
FunctionEnd

; ---- 安装页（路径 + 快捷方式）------------------------------------------
Function SwInstallShow
  nsDialogs::Create 1018
  Pop $dlg
  ${If} $dlg == error
    Abort
  ${EndIf}

  ; 这里**不给页面对话框上色**：给 dialog 设颜色会让孩子控件退化成无主题绘制，
  ; 复选框 / 编辑框 / 按钮变成深底黑字（实测不可读）。页面用系统默认浅色，
  ; 只有 STATIC 文字显式指定颜色。
  ;
  ; 头部副标题按「全新安装 / 原位升级」二选一
  ${If} $isUpgrade == "1"
    !insertmacro MUI_HEADER_TEXT "$(STR_INSTALL_TITLE)" "$(STR_SUB_UP)"
  ${Else}
    !insertmacro MUI_HEADER_TEXT "$(STR_INSTALL_TITLE)" "$(STR_SUB_NEW)"
  ${EndIf}

  ${NSD_CreateLabel} 0 0 100% 34u "$(STR_INTRO)"
  Pop $0
  SetCtlColors $0 "${SW_MUTED}" transparent
  SendMessage $0 ${WM_SETFONT} $uiFont 0

  ${NSD_CreateLabel} 0 38u 100% 10u "$(STR_WHERE)"
  Pop $0
  SetCtlColors $0 "${SW_PAGE_FG}" transparent
  SendMessage $0 ${WM_SETFONT} $uiFontBold 0

  ${NSD_CreateText} 0 49u 165u 13u "$INSTDIR"
  Pop $pathEdit
  SendMessage $pathEdit ${WM_SETFONT} $uiFont 0

  ${NSD_CreateButton} 170u 49u 44u 13u "$(STR_BROWSE)"
  Pop $0
  SendMessage $0 ${WM_SETFONT} $uiFont 0
  ${NSD_OnClick} $0 SwBrowse

  ${NSD_CreateLabel} 0 65u 100% 11u "$(STR_HINT)"
  Pop $0
  SetCtlColors $0 "${SW_MUTED}" transparent
  SendMessage $0 ${WM_SETFONT} $uiFont 0

  ${NSD_CreateLabel} 0 80u 100% 10u "$(STR_SHORTCUTS)"
  Pop $0
  SetCtlColors $0 "${SW_PAGE_FG}" transparent
  SendMessage $0 ${WM_SETFONT} $uiFontBold 0

  ${NSD_CreateCheckbox} 0 90u 200u 12u "$(STR_DESKTOP)"
  Pop $chkDesktop
  SendMessage $chkDesktop ${WM_SETFONT} $uiFont 0
  ${NSD_Check} $chkDesktop

  ${NSD_CreateCheckbox} 0 103u 200u 12u "$(STR_STARTMENU)"
  Pop $chkStartMenu
  SendMessage $chkStartMenu ${WM_SETFONT} $uiFont 0
  ${NSD_Check} $chkStartMenu

  Call CheckWebView2
  ${If} $1 == "1"
    StrCpy $0 "$(STR_WV2_OK)"
    StrCpy $2 "${SW_OK}"
  ${Else}
    StrCpy $0 "$(STR_WV2_NO)"
    StrCpy $2 "${SW_WARN}"
  ${EndIf}
  ${NSD_CreateLabel} 0 118u 100% 11u "$0"
  Pop $wv2Label
  SetCtlColors $wv2Label "$2" transparent
  SendMessage $wv2Label ${WM_SETFONT} $uiFont 0

  nsDialogs::Show
FunctionEnd

Function SwBrowse
  ${NSD_GetText} $pathEdit $0
  nsDialogs::SelectFolderDialog "$(STR_CHOOSE_DIR)" "$0"
  Pop $0
  ${If} $0 != error
    ${NSD_SetText} $pathEdit "$0"
  ${EndIf}
FunctionEnd

; 非法字符逐字符判：< > | ? * 和一个双引号。
; 不用正则——NSIS 没有正则，硬凑一个只会更难读。
Function SwCheckChars
  StrCpy $charIdx 0
sw.char.loop:
  StrCpy $charOne $0 1 $charIdx
  ${If} $charOne == ""
    Return
  ${EndIf}
  ${If} $charOne == "<"
  ${OrIf} $charOne == ">"
  ${OrIf} $charOne == "|"
  ${OrIf} $charOne == "?"
  ${OrIf} $charOne == "*"
  ${OrIf} $charOne == "$\""
    StrCpy $charOne "bad"
    Return
  ${EndIf}
  IntOp $charIdx $charIdx + 1
  Goto sw.char.loop
FunctionEnd

Function SwInstallLeave
  ${NSD_GetText} $pathEdit $0

  ; 去掉结尾反斜杠（"C:\X\" 与 "C:\X" 是同一个位置）
  StrCpy $1 $0 1 -1
  ${If} $1 == "\"
    StrCpy $0 $0 -1
  ${EndIf}

  ${If} $0 == ""
    MessageBox MB_ICONEXCLAMATION "$(STR_EMPTY_DIR)"
    Abort
  ${EndIf}

  StrCpy $charOne ""
  Call SwCheckChars
  ${If} $charOne == "bad"
    MessageBox MB_ICONEXCLAMATION "$(STR_BAD_CHARS)"
    Abort
  ${EndIf}

  ; 已存在就用它；不存在就当场建——建不出来立刻说，而不是复制到一半才失败
  ${IfNot} ${FileExists} "$0\*.*"
    ClearErrors
    CreateDirectory "$0"
    ${If} ${Errors}
      MessageBox MB_ICONEXCLAMATION "$(STR_BAD_DIR)"
      Abort
    ${EndIf}
  ${EndIf}

  ; 装到系统目录这种位置不是本安装包该做的事：只允许当前用户可写的位置
  StrCpy $INSTDIR "$0"

  ${NSD_GetState} $chkDesktop $descState
  ${NSD_GetState} $chkStartMenu $startState

  Call EnsureNotRunning
FunctionEnd

; ---- 安装 ---------------------------------------------------------------
Section "$(STR_SEC_MAIN)"
  SetShellVarContext current
  SetOutPath "$INSTDIR"

  ; 只装这四个。外部工具（XXMI / SRMI / 3DMigoto / 服务端 / 游戏 / MOD）
  ; 属于用户自己的目录：不打包、不复制、不改动。
  DetailPrint "$(STR_COPY)"
  File "${SOURCE_DIR}\SilverWolf.exe"
  File "${SOURCE_DIR}\LICENSE"
  File "${SOURCE_DIR}\THIRD_PARTY_NOTICES.md"
  File "${SOURCE_DIR}\README.md"

  WriteUninstaller "$INSTDIR\uninstall.exe"

  DetailPrint "$(STR_LINKS)"
  ${If} $descState == ${BST_CHECKED}
    CreateShortCut "$DESKTOP\${APP_DISPLAY}.lnk" "$INSTDIR\${APP_EXE}" "" "$INSTDIR\${APP_EXE}" 0 SW_SHOWNORMAL "" "${APP_TITLE}"
  ${Else}
    Delete "$DESKTOP\${APP_DISPLAY}.lnk"
  ${EndIf}

  ${If} $startState == ${BST_CHECKED}
    CreateDirectory "$SMPROGRAMS\${APP_DISPLAY}"
    CreateShortCut "$SMPROGRAMS\${APP_DISPLAY}\${APP_DISPLAY}.lnk" "$INSTDIR\${APP_EXE}" "" "$INSTDIR\${APP_EXE}" 0 SW_SHOWNORMAL "" "${APP_TITLE}"
    CreateShortCut "$SMPROGRAMS\${APP_DISPLAY}\卸载 ${APP_DISPLAY}.lnk" "$INSTDIR\uninstall.exe"
  ${Else}
    Delete "$SMPROGRAMS\${APP_DISPLAY}\${APP_DISPLAY}.lnk"
    Delete "$SMPROGRAMS\${APP_DISPLAY}\卸载 ${APP_DISPLAY}.lnk"
    RMDir "$SMPROGRAMS\${APP_DISPLAY}"
  ${EndIf}

  DetailPrint "$(STR_REG)"
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntOp $sizeKb $0 + 1024

  WriteRegStr HKCU "${REG_UNINST}" "DisplayName" "${APP_DISPLAY}"
  WriteRegStr HKCU "${REG_UNINST}" "DisplayVersion" "${APP_VERSION}"
  WriteRegStr HKCU "${REG_UNINST}" "DisplayIcon" "$INSTDIR\${APP_EXE}"
  WriteRegStr HKCU "${REG_UNINST}" "Publisher" "${APP_PUBLISHER}"
  WriteRegStr HKCU "${REG_UNINST}" "URLInfoAbout" "${APP_URL}"
  WriteRegStr HKCU "${REG_UNINST}" "HelpLink" "${APP_URL}/issues"
  WriteRegStr HKCU "${REG_UNINST}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${REG_UNINST}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${REG_UNINST}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${REG_UNINST}" "NoModify" 1
  WriteRegDWORD HKCU "${REG_UNINST}" "NoRepair" 1
  WriteRegDWORD HKCU "${REG_UNINST}" "EstimatedSize" $sizeKb

  DetailPrint "$(STR_DONE)"
SectionEnd

; ---- 卸载 ---------------------------------------------------------------
;
; 只删安装器自己放进去的东西。%APPDATA%\SilverWolfLauncher（配置、日志、
; security 缓存、素材）、游戏目录、服务端目录、MOD 都不在删除范围里；
; $INSTDIR 也只在空了才被移除。
Section "Uninstall"
  SetShellVarContext current

  Delete "$DESKTOP\${APP_DISPLAY}.lnk"
  Delete "$SMPROGRAMS\${APP_DISPLAY}\${APP_DISPLAY}.lnk"
  Delete "$SMPROGRAMS\${APP_DISPLAY}\卸载 ${APP_DISPLAY}.lnk"
  RMDir "$SMPROGRAMS\${APP_DISPLAY}"

  Delete "$INSTDIR\SilverWolf.exe"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\THIRD_PARTY_NOTICES.md"
  Delete "$INSTDIR\README.md"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"

  DeleteRegKey HKCU "${REG_UNINST}"
SectionEnd

; 卸载前的运行检测。$INSTDIR 在卸载器里就是 uninstall.exe 所在目录，
; 不需要再去注册表里找。
Function un.EnsureNotRunning
  StrCpy $running "0"
  StrCpy $appHwnd 0
  FindWindow $appHwnd "" "${APP_TITLE}"
  ${If} $appHwnd != 0
    StrCpy $running "1"
  ${ElseIf} ${FileExists} "$INSTDIR\${APP_EXE}"
    ClearErrors
    FileOpen $0 "$INSTDIR\${APP_EXE}" a
    ${If} ${Errors}
      StrCpy $running "1"
    ${Else}
      FileClose $0
    ${EndIf}
  ${EndIf}
  ${If} $running == "0"
    Return
  ${EndIf}

  ${If} $appHwnd != 0
    SendMessage $appHwnd 0x0010 0 0
  ${EndIf}
  Sleep 1500

  FindWindow $appHwnd "" "${APP_TITLE}"
  ${If} $appHwnd == 0
    Return
  ${EndIf}

  ${If} $isSilent == "1"
    SetErrorLevel 2
    Quit
  ${EndIf}

un.sw.loop:
  MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(STR_UNRUNNING)" IDRETRY un.sw.retry IDCANCEL un.sw.cancel
un.sw.retry:
  SendMessage $appHwnd 0x0010 0 0
  Sleep 1500
  FindWindow $appHwnd "" "${APP_TITLE}"
  ${If} $appHwnd != 0
    Goto un.sw.loop
  ${EndIf}
  Return
un.sw.cancel:
  Abort
FunctionEnd
