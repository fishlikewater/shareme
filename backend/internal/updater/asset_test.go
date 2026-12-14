package updater

import (
	"strings"
	"testing"
)

func TestAssetNameMapping(t *testing.T) {
	cases := []struct {
		goos, goarch, tag string
		want              string
	}{
		{goos: "windows", goarch: "amd64", tag: "v0.0.4", want: "shareme-setup-0.0.4.exe"},
		{goos: "windows", goarch: "arm64", tag: "v0.0.4", want: "shareme-setup-0.0.4.exe"},
		{goos: "darwin", goarch: "amd64", tag: "v0.0.4", want: "shareme-darwin-amd64.dmg"},
		{goos: "darwin", goarch: "arm64", tag: "v0.0.4", want: "shareme-darwin-arm64.dmg"},
		{goos: "linux", goarch: "amd64", tag: "v0.0.4", want: "shareme-linux-amd64.tar.gz"},
		{goos: "linux", goarch: "arm64", tag: "v0.0.4", want: "shareme-linux-arm64.tar.gz"},
	}
	for _, tc := range cases {
		got, err := AssetName(tc.goos, tc.goarch, tc.tag)
		if err != nil {
			t.Fatalf("AssetName(%s, %s, %s) error = %v", tc.goos, tc.goarch, tc.tag, err)
		}
		if got != tc.want {
			t.Fatalf("AssetName(%s, %s, %s) = %q, want %q", tc.goos, tc.goarch, tc.tag, got, tc.want)
		}
	}

	if _, err := AssetName("freebsd", "amd64", "v0.0.4"); err == nil {
		t.Fatal("expected unsupported platform error")
	}
	if _, err := AssetName("windows", "386", "v0.0.4"); err == nil {
		t.Fatal("expected unsupported arch error")
	}
}

func releaseFixture() Release {
	return Release{
		TagName: "v0.0.4",
		HTMLURL: "https://github.com/fishlikewater/shareme/releases/tag/v0.0.4",
		Assets: []Asset{
			{Name: checksumsAssetName, BrowserDownloadURL: "https://example.test/SHA256SUMS"},
			{Name: "shareme-setup-0.0.4.exe", BrowserDownloadURL: "https://example.test/setup.exe"},
			{Name: "shareme-linux-arm64.tar.gz", BrowserDownloadURL: "https://example.test/linux.tar.gz"},
		},
	}
}

func TestSelectAssetPicksMappedAsset(t *testing.T) {
	asset, err := SelectAsset(releaseFixture(), "windows", "amd64")
	if err != nil {
		t.Fatalf("SelectAsset() error = %v", err)
	}
	if asset.Name != "shareme-setup-0.0.4.exe" {
		t.Fatalf("SelectAsset() = %q, want windows installer", asset.Name)
	}
	if asset.Name == checksumsAssetName {
		t.Fatal("SHA256SUMS must never be selected as the install artifact")
	}

	asset, err = SelectAsset(releaseFixture(), "linux", "arm64")
	if err != nil {
		t.Fatalf("SelectAsset() error = %v", err)
	}
	if asset.Name != "shareme-linux-arm64.tar.gz" {
		t.Fatalf("SelectAsset() = %q, want linux tar.gz", asset.Name)
	}
}

func TestSelectAssetMissingPlatformAsset(t *testing.T) {
	if _, err := SelectAsset(releaseFixture(), "darwin", "arm64"); err == nil {
		t.Fatal("expected missing asset error")
	}
	if _, err := SelectAsset(releaseFixture(), "plan9", "amd64"); err == nil {
		t.Fatal("expected unsupported platform error")
	}

	release := releaseFixture()
	release.TagName = "v0.0.5"
	release.Assets = release.Assets[:2]
	_, err := SelectAsset(release, "windows", "amd64")
	if err == nil || !strings.Contains(err.Error(), "shareme-setup-0.0.5.exe") {
		t.Fatalf("SelectAsset() error = %v, want expected asset name in message", err)
	}
}

// TestSelectAssetDarwinPicksPerArchDMG 锁定按芯片分开打包后的资产选择：
// arm64/amd64 各自匹配自己的 dmg，不再有 universal 回退。
func TestSelectAssetDarwinPicksPerArchDMG(t *testing.T) {
	release := Release{
		TagName: "v0.0.4",
		Assets: []Asset{
			{Name: "shareme-darwin-amd64.dmg"},
			{Name: "shareme-darwin-arm64.dmg"},
		},
	}
	for _, arch := range []string{"amd64", "arm64"} {
		asset, err := SelectAsset(release, "darwin", arch)
		if err != nil {
			t.Fatalf("SelectAsset(darwin, %s) error = %v", arch, err)
		}
		want := "shareme-darwin-" + arch + ".dmg"
		if asset.Name != want {
			t.Fatalf("SelectAsset(darwin, %s) = %q, want %q", arch, asset.Name, want)
		}
	}
}

func TestSelectChecksums(t *testing.T) {
	asset, err := SelectChecksums(releaseFixture())
	if err != nil {
		t.Fatalf("SelectChecksums() error = %v", err)
	}
	if asset.Name != checksumsAssetName {
		t.Fatalf("SelectChecksums() = %q, want %q", asset.Name, checksumsAssetName)
	}

	release := releaseFixture()
	release.Assets = release.Assets[1:]
	if _, err := SelectChecksums(release); err == nil {
		t.Fatal("expected missing SHA256SUMS error")
	}
}
