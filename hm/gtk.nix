{ pkgs, unstable, config, ... }: {
  gtk = {
    enable = true;
    theme = {
      name = "Fluent-Dark";
      package = unstable.fluent-gtk-theme;
    };
    gtk3.extraConfig = {
      gtk-application-prefer-dark-theme = true;
      gtk-decoration-layout = "icon:minimize,maximize,close";
    };
    gtk4 = {
      theme = config.gtk.theme;
      extraConfig = {
        gtk-application-prefer-dark-theme = true;
      };
    };
    iconTheme = {
      name = "Fluent-dark";
      package = unstable.fluent-icon-theme;
    };
    font = {
      name = "Noto Sans";
      size = 11;
    };
  };

  home.pointerCursor = {
    enable = true;
    name = "breeze_cursors";
    package = pkgs.kdePackages.breeze;
    size = 24;
    gtk.enable = true;
    x11.enable = true;
  };

  qt = {
    enable = true;
    # 桌面核心应用以 KDE/Qt6 为主，使用 kde platformTheme 可在 Plasma 与 Hyprland 下
    # 统一读取 kdeglobals（WarmAmberDark 配色 + Fluent-dark 图标 + Breeze 风格），
    # 同时避免覆盖 Plasma 自身主题。
    platformTheme.name = "kde";
  };

  home.packages = with pkgs; [
    adwaita-icon-theme
    hicolor-icon-theme
    kdePackages.breeze-icons
  ];
}
