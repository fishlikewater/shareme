package updater

import "testing"

func TestAssetNameMapping(t *testing.T) {
	cases := []struct {
		goos, goarch string
		want         string
	}{
		{goos: "windows", goarch: "amd64", want: "shareme-windows-amd64.zip"},
		{goos: "windows", goarch: "arm64", want: "shareme-windows-arm64.zip"},
		{goos: "darwin", goarch: "amd64", want: "shareme-darwin-universal.zip"},
		{goos: "darwin", goarch: "arm64", want: "shareme-darwin-universal.zip"},
		{goos: "linux", goarch: "amd64", want: "shareme-linux-amd64.tar.gz"},
		{goos: "linux", goarch: "arm64", want: "shareme-linux-arm64.tar.gz"},
	}
	for _, tc := range cases {
		got, err := AssetName(tc.goos, tc.goarch)
		if err != nil {
			t.Fatalf("AssetName(%s, %s) error = %v", tc.goos, tc.goarch, err)
		}
		if got != tc.want {
			t.Fatalf("AssetName(%s, %s) = %q, want %q", tc.goos, tc.goarch, got, tc.want)
		}
	}

	if _, err := AssetName("freebsd", "amd64"); err == nil {
		t.Fatal("expected unsupported platform error")
	}
	if _, err := AssetName("windows", "386"); err == nil {
		t.Fatal("expected unsupported arch error")
	}
}

func releaseFixture() Release {
	return Release{
		TagName: "v0.0.4",
		HTMLURL: "https://github.com/fishlikewater/shareme/releases/tag/v0.0.4",
		Assets: []Asset{
			{Name: checksumsAssetName, BrowserDownloadURL: "https://example.test/SHA256SUMS"},
			{Name: "shareme-windows-amd64.zip", BrowserDownloadURL: "https://example.test/win.zip"},
			{Name: "shareme-linux-arm64.tar.gz", BrowserDownloadURL: "https://example.test/linux.tar.gz"},
		},
	}
}

func TestSelectAssetPicksMappedAsset(t *testing.T) {
	asset, err := SelectAsset(releaseFixture(), "windows", "amd64")
	if err != nil {
		t.Fatalf("SelectAsset() error = %v", err)
	}
	if asset.Name != "shareme-windows-amd64.zip" {
		t.Fatalf("SelectAsset() = %q, want windows zip", asset.Name)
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
