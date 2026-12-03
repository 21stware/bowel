#!/usr/bin/env bash
# Prints the Homebrew cask of a release, for Casks/bowel.rb in
# 21stware/homebrew-tap.
#
#   scripts/render-cask.sh 0.2.0 <sha256 of the arm64 dmg> <sha256 of the amd64 dmg> >Casks/bowel.rb
set -euo pipefail
VERSION="$1"
ARM64="$2"
AMD64="$3"

cat <<EOF
cask "bowel" do
  arch arm: "arm64", intel: "amd64"

  version "$VERSION"
  sha256 arm:   "$ARM64",
         intel: "$AMD64"

  url "https://github.com/21stware/bowel/releases/download/v#{version}/bowel-#{version}-#{arch}.dmg"
  name "bowel"
  desc "Desktop client for mihomo"
  homepage "https://bowel.dev/"

  livecheck do
    url :url
    strategy :github_latest
  end

  auto_updates true
  depends_on macos: :monterey

  app "bowel.app"
  binary "#{appdir}/bowel.app/Contents/MacOS/bowel"

  uninstall quit: "dev.moho.app"

  zap trash: "~/Library/Application Support/bowel"
end
EOF
