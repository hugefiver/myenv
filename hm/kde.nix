{ pkgs, lib, ... }: let
  kwrite = "${pkgs.kdePackages.kconfig}/bin/kwriteconfig6";
  kread = "${pkgs.kdePackages.kconfig}/bin/kreadconfig6";

  # 与 Hyprland / Wayle / WezTerm (Kanagawa) 保持一致的暖暗色板
  warmAmberColors = ''
    [ColorEffects:Disabled]
    Color=46,41,36
    ColorAmount=0
    ColorEffect=0
    ContrastAmount=0.65
    ContrastEffect=1
    Enable=
    IntensityAmount=0.1
    IntensityEffect=2

    [ColorEffects:Inactive]
    ChangeSelectionColor=true
    Color=112,102,92
    ColorAmount=0.025
    ColorEffect=2
    ContrastAmount=0.1
    ContrastEffect=2
    Enable=false
    IntensityAmount=0
    IntensityEffect=0

    [Colors:Button]
    BackgroundAlternate=62,53,44
    BackgroundNormal=48,42,36
    DecorationFocus=219,168,107
    DecorationHover=219,168,107
    ForegroundActive=219,168,107
    ForegroundInactive=163,151,139
    ForegroundLink=127,180,202
    ForegroundNegative=242,139,130
    ForegroundNeutral=230,195,132
    ForegroundNormal=230,221,212
    ForegroundPositive=152,187,108
    ForegroundVisited=184,148,200

    [Colors:Complementary]
    BackgroundAlternate=53,47,40
    BackgroundNormal=36,32,28
    DecorationFocus=219,168,107
    DecorationHover=219,168,107
    ForegroundActive=219,168,107
    ForegroundInactive=163,151,139
    ForegroundLink=127,180,202
    ForegroundNegative=242,139,130
    ForegroundNeutral=230,195,132
    ForegroundNormal=230,221,212
    ForegroundPositive=152,187,108
    ForegroundVisited=184,148,200

    [Colors:Header]
    BackgroundAlternate=36,32,28
    BackgroundNormal=42,37,32
    DecorationFocus=219,168,107
    DecorationHover=219,168,107
    ForegroundActive=219,168,107
    ForegroundInactive=163,151,139
    ForegroundLink=127,180,202
    ForegroundNegative=242,139,130
    ForegroundNeutral=230,195,132
    ForegroundNormal=230,221,212
    ForegroundPositive=152,187,108
    ForegroundVisited=184,148,200

    [Colors:Header][Inactive]
    BackgroundAlternate=42,37,32
    BackgroundNormal=32,28,24
    DecorationFocus=219,168,107
    DecorationHover=219,168,107
    ForegroundActive=219,168,107
    ForegroundInactive=140,129,118
    ForegroundLink=127,180,202
    ForegroundNegative=242,139,130
    ForegroundNeutral=230,195,132
    ForegroundNormal=186,175,164
    ForegroundPositive=152,187,108
    ForegroundVisited=184,148,200

    [Colors:Selection]
    BackgroundAlternate=186,138,82
    BackgroundNormal=219,168,107
    DecorationFocus=219,168,107
    DecorationHover=230,184,128
    ForegroundActive=28,25,22
    ForegroundInactive=53,47,40
    ForegroundLink=28,25,22
    ForegroundNegative=122,34,30
    ForegroundNeutral=92,62,20
    ForegroundNormal=28,25,22
    ForegroundPositive=32,74,36
    ForegroundVisited=72,42,88

    [Colors:Tooltip]
    BackgroundAlternate=42,37,32
    BackgroundNormal=48,42,36
    DecorationFocus=219,168,107
    DecorationHover=219,168,107
    ForegroundActive=219,168,107
    ForegroundInactive=163,151,139
    ForegroundLink=127,180,202
    ForegroundNegative=242,139,130
    ForegroundNeutral=230,195,132
    ForegroundNormal=230,221,212
    ForegroundPositive=152,187,108
    ForegroundVisited=184,148,200

    [Colors:View]
    BackgroundAlternate=36,32,28
    BackgroundNormal=28,25,22
    DecorationFocus=219,168,107
    DecorationHover=219,168,107
    ForegroundActive=219,168,107
    ForegroundInactive=163,151,139
    ForegroundLink=127,180,202
    ForegroundNegative=242,139,130
    ForegroundNeutral=230,195,132
    ForegroundNormal=230,221,212
    ForegroundPositive=152,187,108
    ForegroundVisited=184,148,200

    [Colors:Window]
    BackgroundAlternate=46,41,36
    BackgroundNormal=36,32,28
    DecorationFocus=219,168,107
    DecorationHover=219,168,107
    ForegroundActive=219,168,107
    ForegroundInactive=163,151,139
    ForegroundLink=127,180,202
    ForegroundNegative=242,139,130
    ForegroundNeutral=230,195,132
    ForegroundNormal=230,221,212
    ForegroundPositive=152,187,108
    ForegroundVisited=184,148,200

    [General]
    ColorScheme=WarmAmberDark
    Name=Warm Amber Dark
    shadeSortColumn=true

    [KDE]
    contrast=4

    [WM]
    activeBackground=42,37,32
    activeBlend=230,221,212
    activeForeground=230,221,212
    inactiveBackground=32,28,24
    inactiveBlend=163,151,139
    inactiveForeground=163,151,139
  '';
  warmAmberColorsFile = pkgs.writeText "WarmAmberDark.colors" warmAmberColors;
in {
  # 禁止 KDE 恢复上次 session（避免启动时自动打开设置/文件/终端等窗口）
  xdg.configFile."ksmserverrc".text = ''
    [General]
    loginMode=emptySession
  '';

  xdg.dataFile."color-schemes/WarmAmberDark.colors".source = warmAmberColorsFile;

  # 通过 kwriteconfig6 写入可编辑的 KDE/KWin 样式与布局配置，
  # 保留系统设置可修改能力且不破坏现有 KScreen 与面板插件 ID。
  home.activation.configureKdeAppearance = lib.hm.dag.entryAfter [ "linkGeneration" ] ''
    mkdir -p "$HOME/.config"

    # 同步 WarmAmberDark 配色至 kdeglobals（无图形会话时也能生效）
    _scheme="${warmAmberColorsFile}"
    if [ -r "$_scheme" ]; then
      _group=""
      while IFS= read -r _line; do
        case "$_line" in
          ""|\#*) continue ;;
          \[*\])
            _group="''${_line#\[}"
            _group="''${_group%\]}"
            ;;
          *=*)
            [ -n "$_group" ] || continue
            _key="''${_line%%=*}"
            _val="''${_line#*=}"
            case "$_group" in
              "Colors:Header][Inactive")
                ${kwrite} --file "$HOME/.config/kdeglobals" --group "Colors:Header" --group "Inactive" --key "$_key" "$_val"
                ;;
              *)
                ${kwrite} --file "$HOME/.config/kdeglobals" --group "$_group" --key "$_key" "$_val"
                ;;
            esac
            ;;
        esac
      done < "$_scheme"
    fi

    # 字体、图标、控件风格与动画节奏
    ${kwrite} --file "$HOME/.config/kdeglobals" --group General --key font "Noto Sans,11,-1,5,400,0,0,0,0,0"
    ${kwrite} --file "$HOME/.config/kdeglobals" --group General --key fixed "CaskaydiaCove Nerd Font Mono,11,-1,5,400,0,0,0,0,0"
    ${kwrite} --file "$HOME/.config/kdeglobals" --group General --key menuFont "Noto Sans,11,-1,5,400,0,0,0,0,0"
    ${kwrite} --file "$HOME/.config/kdeglobals" --group General --key toolBarFont "Noto Sans,10,-1,5,400,0,0,0,0,0"
    ${kwrite} --file "$HOME/.config/kdeglobals" --group General --key smallestReadableFont "Noto Sans,9,-1,5,400,0,0,0,0,0"
    ${kwrite} --file "$HOME/.config/kdeglobals" --group WM --key activeFont "Noto Sans,11,-1,5,600,0,0,0,0,0"
    ${kwrite} --file "$HOME/.config/kdeglobals" --group Icons --key Theme "Fluent-dark"
    ${kwrite} --file "$HOME/.config/kdeglobals" --group KDE --key widgetStyle "Breeze"
    ${kwrite} --file "$HOME/.config/kdeglobals" --group KDE --key SingleClick --type bool false
    ${kwrite} --file "$HOME/.config/kdeglobals" --group KDE --key AnimationDurationFactor "0.75"

    # 深色 Plasma 桌面主题与统一光标
    ${kwrite} --file "$HOME/.config/plasmarc" --group Theme --key name "breeze-dark"
    ${kwrite} --file "$HOME/.config/kcminputrc" --group Mouse --key cursorTheme "breeze_cursors"
    ${kwrite} --file "$HOME/.config/kcminputrc" --group Mouse --key cursorSize "24"

    # Breeze 窗口装饰：细轮廓、居中标题、暖暗阴影、紧凑按钮
    ${kwrite} --file "$HOME/.config/breezerc" --group Common --key OutlineIntensity "OutlineMedium"
    ${kwrite} --file "$HOME/.config/breezerc" --group Common --key ShadowSize "ShadowMedium"
    ${kwrite} --file "$HOME/.config/breezerc" --group Common --key ShadowStrength "140"
    ${kwrite} --file "$HOME/.config/breezerc" --group Common --key ShadowColor "20,14,8"
    ${kwrite} --file "$HOME/.config/breezerc" --group Windeco --key DrawBackgroundGradient --type bool false
    ${kwrite} --file "$HOME/.config/breezerc" --group Windeco --key DrawBorderOnMaximizedWindows --type bool false
    ${kwrite} --file "$HOME/.config/breezerc" --group Windeco --key TitleAlignment "AlignCenterFullWidth"
    ${kwrite} --file "$HOME/.config/breezerc" --group Windeco --key ButtonSize "ButtonSmall"

    # KWin 合成特效与窗口布局：Acrylic 毛玻璃、居中弹出、快速平铺间距
    ${kwrite} --file "$HOME/.config/kwinrc" --group Plugins --key blurEnabled --type bool true
    ${kwrite} --file "$HOME/.config/kwinrc" --group Plugins --key contrastEnabled --type bool true
    ${kwrite} --file "$HOME/.config/kwinrc" --group Plugins --key slideEnabled --type bool true
    ${kwrite} --file "$HOME/.config/kwinrc" --group Effect-blur --key BlurStrength "8"
    ${kwrite} --file "$HOME/.config/kwinrc" --group Effect-blur --key NoiseStrength "2"
    ${kwrite} --file "$HOME/.config/kwinrc" --group Windows --key Placement "Centered"
    ${kwrite} --file "$HOME/.config/kwinrc" --group Windows --key ElectricBorderMaximize --type bool true
    ${kwrite} --file "$HOME/.config/kwinrc" --group Windows --key ElectricBorderTiling --type bool true
    ${kwrite} --file "$HOME/.config/kwinrc" --group Tiling --key padding "8"
    ${kwrite} --file "$HOME/.config/kwinrc" --group org.kde.kdecoration2 --key BorderSize "Tiny"
    ${kwrite} --file "$HOME/.config/kwinrc" --group org.kde.kdecoration2 --key BorderSizeAuto --type bool false
    ${kwrite} --file "$HOME/.config/kwinrc" --group org.kde.kdecoration2 --key ButtonsOnLeft "M"
    ${kwrite} --file "$HOME/.config/kwinrc" --group org.kde.kdecoration2 --key ButtonsOnRight "IAX"

    # 若当前仅配置了 1 个虚拟桌面，扩展为 4 个水平桌面配合双屏工作流
    _desktops="$(${kread} --file "$HOME/.config/kwinrc" --group Desktops --key Number --default 1 2>/dev/null || echo 1)"
    if [ "''${_desktops:-1}" -le 1 ]; then
      ${kwrite} --file "$HOME/.config/kwinrc" --group Desktops --key Number "4"
      ${kwrite} --file "$HOME/.config/kwinrc" --group Desktops --key Rows "1"
    fi

    # 浮动面板保持舒适高度与自适应半透明
    if [ -f "$HOME/.config/plasmashellrc" ]; then
      ${kwrite} --file "$HOME/.config/plasmashellrc" --group "PlasmaViews" --group "Panel 2" --key floating "1"
      ${kwrite} --file "$HOME/.config/plasmashellrc" --group "PlasmaViews" --group "Panel 2" --key panelOpacity "2"
      ${kwrite} --file "$HOME/.config/plasmashellrc" --group "PlasmaViews" --group "Panel 2" --group "Defaults" --key thickness "42"
    fi
  '';

  home.packages = with pkgs.kdePackages; [
    ark
    dolphin
    falkon
    gwenview
    kate
    okular
    plasma-nm
  ];
}
