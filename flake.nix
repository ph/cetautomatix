{
  description = "svd.org";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.05";
    # Only for tools that need newer versions than stable (gh, gh-stack, spec-kit,
    # gopls, govulncheck).
    nixpkgs-unstable.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
    flake-utils.url = "github:numtide/flake-utils";
    claude-code.url = "github:sadjow/claude-code-nix";
  };

  outputs =
    {
      nixpkgs,
      nixpkgs-unstable,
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
        pkgsUnstable = nixpkgs-unstable.legacyPackages.${system};

        # gh only discovers extensions under $XDG_DATA_HOME/gh/extensions, not on
        # PATH, so wrap gh to point at a store dir holding our pinned extensions.
        ghExtensions = pkgs.linkFarm "gh-extensions" [
          {
            name = "gh/extensions/gh-stack/gh-stack";
            path = "${pkgsUnstable.gh-stack}/bin/gh-stack";
          }
        ];
        ghWithExtensions = pkgs.symlinkJoin {
          name = "gh-with-extensions";
          paths = [ pkgsUnstable.gh ];
          nativeBuildInputs = [ pkgs.makeWrapper ];
          postBuild = ''
            wrapProgram $out/bin/gh --set XDG_DATA_HOME ${ghExtensions}
          '';
        };

        # The quality gates' tools, shared by both shells so their versions never differ.
        gateTools = with pkgs; [
          go_1_27 # The default `go` (1.26.10) has known net/http vulnerabilities.
          golangci-lint
          # govulncheck reads Go source, so it must be built with the same Go minor version
          # as the toolchain; the stable build uses Go 1.26.
          pkgsUnstable.govulncheck
          oapi-codegen # Generates services/mimir/client from openapi.yaml (spec 004).
          statix # Nix lint.
          gitMinimal # `scripts/check nix-fmt` diffs the tree.
          nodejs_24 # The search page in services/mimir/web (spec 007): build, lint, tests.
        ];
      in
      {
        formatter = pkgs.nixfmt-tree;

        # `nix develop .#ci`: only what `scripts/check` needs, for CI and quick local runs.
        devShells.ci = pkgs.mkShell { packages = gateTools; };

        devShells.default = pkgs.mkShell {
          packages =
            gateTools
            ++ (with pkgs; [
              opentofu
              google-cloud-sdk # gcloud / bq cli.
              tflint # terraform linting.
              ghWithExtensions # GitHub cli (PRs, checks) + gh-stack for stacked PRs.
              pkgs.claude-code # use explicit pkgs so it doesn't collide with input.
              pkgsUnstable.spec-kit # `specify` CLI (github/spec-kit); stable is too old.

              # Go services (toolchain, linter and vulnerability scanner are in gateTools).
              # gopls reads Go source, so it must be built with the same Go minor version as
              # the toolchain; the stable build uses Go 1.26.
              pkgsUnstable.gopls
              ko

              # Nix formatting and lint (statix is in gateTools); `nix fmt` runs the formatter output.
              nixfmt
              deadnix
            ]);
        };
      }
    );
}
