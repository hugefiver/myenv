{ buildGoModule, lib }:
buildGoModule {
  pname = "mihomotui";
  version = "0.1.0";
  src = ./.;
  vendorHash = "sha256-BRBdiynp42/+tNxIMjkSK5RFZ3qXchB2SKrHkrJEbiE=";
  meta = {
    description = "TUI for mihomo external-controller API";
    mainProgram = "mihomotui";
    license = lib.licenses.mit;
  };
}
