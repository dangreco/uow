{
  description = "uow: UniFi controller management for OpenWrt access points";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
    git-hooks = {
      url = "github:cachix/git-hooks.nix";
      inputs.nixpkgs.follows = "nixpkgs";
    };
  };

  outputs = { self, nixpkgs, git-hooks }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" "x86_64-darwin" "aarch64-darwin" ];
      forAllSystems = f: nixpkgs.lib.genAttrs systems (system: f system nixpkgs.legacyPackages.${system});

      shellFiles = "^(packaging|tools)/.*\\.sh$|^packaging/files/usr/libexec/uow-update$|^packaging/files/etc/init\\.d/unifi-openwrt$";

      # go vet needs the module cache, which the check sandbox lacks; there it
      # runs in packages.uow's checkPhase instead.
      hooksFor = { sandbox ? false }: system: pkgs: git-hooks.lib.${system}.run {
        src = ./.;
        hooks = {
          gofmt.enable = true;
          govet.enable = !sandbox;
          shellcheck = {
            enable = true;
            files = shellFiles;
            types_or = [ "file" ];
            entry = "${pkgs.shellcheck}/bin/shellcheck -S warning";
          };
          commitizen.enable = true;
          branch-name = {
            enable = true;
            name = "branch-name";
            description = "Branch name follows Conventional Branch";
            entry = "${pkgs.writeShellScript "branch-name" ''
              exec sh tools/check-branch.sh "$(git branch --show-current)"
            ''}";
            language = "system";
            pass_filenames = false;
            always_run = true;
            stages = [ "pre-push" ];
          };
        };
      };
    in
    {
      packages = forAllSystems (system: pkgs: rec {
        uow = pkgs.buildGoModule {
          pname = "uow";
          version = "dev";
          src = ./.;
          vendorHash = "sha256-TyR54WBCgwIJ/Iqb56NOWeCyr6b1K8CsJl3xXtIc+qM=";
          env.CGO_ENABLED = "0";
          subPackages = [ "cmd/uow" ];
          ldflags = [ "-s" "-w" "-X main.version=dev" ];
          doCheck = true;
          checkPhase = ''
            runHook preCheck
            go vet ./...
            go test ./...
            runHook postCheck
          '';
          meta.mainProgram = "uow";
        };
        default = uow;
      });

      checks = forAllSystems (system: pkgs: {
        hooks = hooksFor { sandbox = true; } system pkgs;
        uow = self.packages.${system}.uow;
        lint = pkgs.runCommand "lint"
          { nativeBuildInputs = with pkgs; [ go golangci-lint ]; } ''
          cp -r ${./.} src
          chmod -R u+w src
          cd src
          cp -r ${self.packages.${system}.uow.goModules} vendor
          export HOME=$TMPDIR GOTOOLCHAIN=local GOFLAGS=-mod=vendor CGO_ENABLED=0
          export GOCACHE=$TMPDIR/go-cache GOLANGCI_LINT_CACHE=$TMPDIR/lint-cache
          golangci-lint run ./...
          touch $out
        '';
        check-branch = pkgs.runCommand "check-branch-test" { } ''
          cp -r ${./.} src
          chmod -R u+w src
          cd src
          sh tools/check-branch_test.sh
          touch $out
        '';
        feed-setup = pkgs.runCommand "feed-setup-test" { } ''
          cp -r ${./.} src
          chmod -R u+w src
          cd src
          sh packaging/test/feed_setup_test.sh
          touch $out
        '';
        uow-update = pkgs.runCommand "uow-update-test" { } ''
          cp -r ${./.} src
          chmod -R u+w src
          cd src
          UOW_TEST_SH="${pkgs.busybox}/bin/busybox sh" ${pkgs.busybox}/bin/busybox sh packaging/test/uow-update_test.sh
          touch $out
        '';
        mkfeed = pkgs.runCommand "mkfeed-test"
          { nativeBuildInputs = with pkgs; [ apk-tools openssl jq go ]; } ''
          cp -r ${./.} src
          chmod -R u+w src
          cd src
          export HOME=$TMPDIR GOTOOLCHAIN=local GOPROXY=off CGO_ENABLED=0
          sh tools/mkfeed_test.sh
          touch $out
        '';
      });

      devShells = forAllSystems (system: pkgs: {
        default = pkgs.mkShell {
          # The hooks live in the git dir shared by all worktrees, but the config
          # symlink is per worktree: reinstall the shims so a worktree that has not
          # entered the shell skips the hooks instead of failing.
          shellHook = let hooks = hooksFor { } system pkgs; in ''
            ${hooks.shellHook}
            for stage in pre-commit commit-msg pre-push; do
              ${pkgs.lib.getExe hooks.config.package} install --force --allow-missing-config \
                -c .pre-commit-config.yaml -t "$stage" >/dev/null
            done
            # git-hooks.nix writes a relative core.hooksPath (.git/hooks), which
            # does not exist in a linked worktree (.git is a file there): point
            # it at the hooks directory shared by all worktrees.
            git rev-parse --git-dir >/dev/null 2>&1 && \
              git config --local core.hooksPath "$(git rev-parse --path-format=absolute --git-common-dir)/hooks"
          '';
          packages = (hooksFor { } system pkgs).enabledPackages ++ (with pkgs; [
            go
            gopls
            apk-tools
            commitizen
            gh
            shellcheck
            jq
            golangci-lint
            actionlint
            nodejs
          ]);
        };
      });
    };
}
