{
  description = "svd.org";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.05";
    flake-utils.url = "github:numtide/flake-utils";
    claude-code.url = "github:sadjow/claude-code-nix";
  };

  outputs =
    {
      nixpkgs,
      flake-utils,
      claude-code,
      ...
    }:
    flake-utils.lib.eachDefaultSystem (
      system:
      let
        pkgs = import nixpkgs {
          inherit system;
          overlays = [ claude-code.overlays.default ];

          # Allow claude-code explicitly
          config.allowUnfreePredicate = pkg: builtins.elem (nixpkgs.lib.getName pkg) [ "claude-code" ];
        };
        inherit (pkgs) lib;
      in
      {
        formatter = pkgs.nixfmt-tree;

        devShells.default = pkgs.mkShell {
          packages = with pkgs; [
            opentofu
            google-cloud-sdk # gcloud / bq cli.
            tflint # terraform linting.
            gh # GitHub cli (PRs, checks).
            pkgs.claude-code # use explicit pkgs so it doesn't collide with input.

            # Nix formatting and lint; `nix fmt` runs the formatter output.
            nixfmt
            statix
            deadnix
          ];
        };
      }
    );
}
