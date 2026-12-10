class Metra < Formula
  desc "Lightweight terminal system monitor"
  homepage "https://github.com/raywcm/metra"
  version "0.7.5"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/raywcm/metra/releases/download/v0.7.5/metra_0.7.5_darwin_arm64.tar.gz"
      sha256 "9c481d5ce12b45de069f0ac894e7180e682abc078ec4ad1d86896347d7340bfd"
    end
    on_intel do
      url "https://github.com/raywcm/metra/releases/download/v0.7.5/metra_0.7.5_darwin_amd64.tar.gz"
      sha256 "2acc4f825eb4b802a5a1f788e2d22f6b823e048b8f9cff9e48c03e34a5fc7103"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/raywcm/metra/releases/download/v0.7.5/metra_0.7.5_linux_arm64.tar.gz"
      sha256 "b55bc986fdb32c8a4577b9a855b224f51eef68a58798e3072549bc3650a68626"
    end
    on_intel do
      url "https://github.com/raywcm/metra/releases/download/v0.7.5/metra_0.7.5_linux_amd64.tar.gz"
      sha256 "76f7a88c77fcc52ed28fc7612b7c6043a1c747c4367bb0447cbc66d67b5bd94d"
    end
  end

  def install
    bin.install "metra"
  end

  test do
    assert_match "metra", shell_output("#{bin}/metra --version")
  end
end
