# Dev environment for ezlang. Run `nix-shell` in this folder.
{ pkgs ? import <nixpkgs> { } }:

pkgs.mkShell {
  packages = with pkgs; [
    go # compiler and test runner
    gopls # editor support: go to definition, hover docs
    delve # debugger: `dlv test ./parser` or `dlv debug . -- file.ez`
    gotools # goimports and friends
    golangci-lint # catches common Go mistakes beyond `go vet`
    gnumake
    git
  ];
}
