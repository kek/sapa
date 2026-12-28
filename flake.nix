{
  description = "Email client based on Himalaya and Bubble Tea";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
    # sapa depends on the JSON output. Run the tests when changing this.
    himalaya.url = "github:pimalaya/himalaya/v3.0.0";
  };

  outputs =
    {
      self,
      nixpkgs,
      himalaya,
    }:
    let
      inherit (nixpkgs) lib;
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "aarch64-darwin"
      ];
      eachSystem =
        f:
        lib.genAttrs systems (
          system: f nixpkgs.legacyPackages.${system} himalaya.packages.${system}.default
        );
      # Where to find WebKitGTK, the GIO TLS module it needs for https
      # images, and the GSettings schemas it needs to draw at all (what
      # wrapGAppsHook would add), which NixOS has no system-wide paths for.
      webkitFlags = pkgs: [
        "-X=main.webkitLibrary=${lib.getLib pkgs.webkitgtk_4_1}/lib/libwebkit2gtk-4.1.so.0"
        "-X=main.gioModules=${pkgs.glib-networking}/lib/gio/modules"
        "-X=main.schemaDirs=${pkgs.gsettings-desktop-schemas}/share/gsettings-schemas/${pkgs.gsettings-desktop-schemas.name}:${pkgs.gtk3}/share/gsettings-schemas/${pkgs.gtk3.name}"
      ];
    in
    {
      packages = eachSystem (pkgs: himalayaCli: {
        default = pkgs.buildGoModule {
          pname = "sapa";
          version = "0-unstable-${builtins.substring 0 8 self.lastModifiedDate}";
          src = lib.fileset.toSource {
            root = ./.;
            fileset = lib.fileset.unions [
              ./go.mod
              ./go.sum
              (lib.fileset.fileFilter (file: file.hasExt "go") ./.)
            ];
          };
          # Update after changing go.mod: set to lib.fakeHash and build.
          vendorHash = "sha256-ufW6az8kUUDA7LjByKspHXhixF1BTJv0fhxB+eyuRdg=";

          ldflags = lib.optionals pkgs.stdenv.hostPlatform.isLinux (webkitFlags pkgs);
          nativeBuildInputs = [ pkgs.makeWrapper ];
          nativeCheckInputs = [ himalayaCli ];
          # Use the tested himalaya even if PATH has another version.
          postInstall = ''
            wrapProgram $out/bin/sapa --prefix PATH : ${lib.makeBinPath [ himalayaCli ]}
          '';

          meta = {
            description = "Email client based on Himalaya and Bubble Tea";
            homepage = "https://github.com/kek/sapa";
            mainProgram = "sapa";
          };
        };
      });

      devShells = eachSystem (pkgs: himalayaCli: {
        default = pkgs.mkShell {
          packages = [
            pkgs.go
            himalayaCli
          ];
          # Lets go run and go build open HTML mail too.
          GOFLAGS = lib.optionalString pkgs.stdenv.hostPlatform.isLinux "'-ldflags=${toString (webkitFlags pkgs)}'";
        };
      });
    };
}
