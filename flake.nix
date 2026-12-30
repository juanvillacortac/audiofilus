# Entorno de desarrollo con `nix develop`: Go y las bibliotecas que el programa
# abre por su nombre en ejecución con purego (X11 y OpenGL para la ventana,
# ALSA, los decodificadores de internal/decode, libgme y SDL2 de
# internal/sdlmap). Ningún paquete del programa compila C contra ellas (cgo
# solo lo usan runtime/cgo, purego, net y os/user), así que no hacen falta
# cabeceras ni pkg-config.
# `nix develop .#tools` añade lo de tools/*.sh (zig, cmake...), las imágenes
# (imagemagick) y las releases (gh).
{
  description = "Audiofilus: entorno de desarrollo";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs =
    { nixpkgs, ... }:
    let
      lib = nixpkgs.lib;
      systems = [
        "x86_64-linux"
        "aarch64-linux"
      ];
      forAllSystems = f: lib.genAttrs systems (system: f (import nixpkgs { inherit system; }));

      # Las bibliotecas que la app abre por su nombre en ejecución (dlopen): la
      # ventana (el GLFW de Ebitengine, en Go, abre X11 y OpenGL), ALSA, los
      # decodificadores de internal/decode, libgme y SDL2 (internal/sdlmap).
      runtimeLibs = pkgs: with pkgs; [
        libGL
        libX11
        libXcursor
        libXrandr
        libXinerama
        libXi
        libXxf86vm
        alsa-lib
        SDL2
        mpg123
        opusfile
        fdk_aac
        libxmp
        game-music-emu
      ];
    in
    {
      devShells = forAllSystems (
        pkgs:
        let
          default = pkgs.mkShell {
            packages = with pkgs; [
              go_1_27 # go.mod pide 1.27.1; nixpkgs usa GOTOOLCHAIN=local
              gopls
              git # build.sh saca la versión de git describe
              zip # build.sh empaqueta el port de PortMaster
            ];
            shellHook = ''
              # purego busca las bibliotecas por nombre y NixOS no tiene /usr/lib:
              # hay que dárselas en LD_LIBRARY_PATH. /run/opengl-driver/lib es donde
              # NixOS pone el driver real de GL (libglvnd solo enruta al que toca).
              export LD_LIBRARY_PATH="${lib.makeLibraryPath (runtimeLibs pkgs)}:/run/opengl-driver/lib''${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
            '';
          };
        in
        {
          default = default;
          # Lo de tools/*.sh (zig, cmake), las imágenes (imagemagick) y las
          # releases (gh), sobre el entorno normal.
          tools = pkgs.mkShell {
            inputsFrom = [ default ];
            packages = with pkgs; [
              zig_0_15 # la misma versión que CI y tools/macos/libs.sh
              cmake
              gnumake
              curl
              gnutar
              xz
              zstd
              binutils # nm y objdump, que piden tools/windows/dlls.sh y tools/ffmpeg
              python3 # tools/windows/dlls.sh y tools/site/altstore.py
              imagemagick # magick, de tools/site/media.sh y los iconos
              gh # la skill de release
            ];
          };
        }
      );
    };
}
