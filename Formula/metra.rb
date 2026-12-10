class Metra < Formula
  desc "Lightweight terminal system monitor"
  homepage "https://github.com/raywcm/metra"
  version "0.7.4"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/raywcm/metra/releases/download/v0.7.4/metra_0.7.4_darwin_arm64.tar.gz"
      sha256 "4aa79f46f15a3d074627ffd85f230d9c1e295fa552aa64866e581995596eebe7"
    end
    on_intel do
      url "https://github.com/raywcm/metra/releases/download/v0.7.4/metra_0.7.4_darwin_amd64.tar.gz"
      sha256 "fcae18b6d61b6af0140c9c5379bccc2bc134ad2f0db2b55f5fb726a7ee112686"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/raywcm/metra/releases/download/v0.7.4/metra_0.7.4_linux_arm64.tar.gz"
      sha256 "1b3d1dda19c56bba87b6df2425b0eb3654d1aafe747244f50319fbd539a83495"
    end
    on_intel do
      url "https://github.com/raywcm/metra/releases/download/v0.7.4/metra_0.7.4_linux_amd64.tar.gz"
      sha256 "1156c5a9ebf43326b8bfb6b179b26901ea117888a49d99bd8080fe0ef0f87654"
    end
  end

  def install
    bin.install "metra"
  end

  test do
    assert_match "metra", shell_output("#{bin}/metra --version")
  end
end
