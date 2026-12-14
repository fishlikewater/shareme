package updater

import (
	"fmt"
	"strings"
)

const checksumsAssetName = "SHA256SUMS"

// AssetName maps a platform to the fixed release asset name.
func AssetName(goos, goarch, releaseTag string) (string, error) {
	switch goos {
	case "windows":
		if goarch == "amd64" || goarch == "arm64" {
			version := strings.TrimPrefix(strings.TrimSpace(releaseTag), "v")
			return "shareme-setup-" + version + ".exe", nil
		}
	case "darwin":
		if goarch == "amd64" || goarch == "arm64" {
			return "shareme-darwin-" + goarch + ".dmg", nil
		}
	case "linux":
		if goarch == "amd64" || goarch == "arm64" {
			return "shareme-linux-" + goarch + ".tar.gz", nil
		}
	}
	return "", fmt.Errorf("不支持的更新平台: %s/%s", goos, goarch)
}

// SelectAsset picks the install artifact for the current platform.
func SelectAsset(release Release, goos, goarch string) (Asset, error) {
	name, err := AssetName(goos, goarch, release.TagName)
	if err != nil {
		return Asset{}, err
	}
	for _, asset := range release.Assets {
		if asset.Name == name {
			return asset, nil
		}
	}
	return Asset{}, fmt.Errorf("release %s 缺少资产 %s", release.TagName, name)
}

// SelectChecksums picks the SHA256SUMS asset that verifies the install artifact.
func SelectChecksums(release Release) (Asset, error) {
	for _, asset := range release.Assets {
		if asset.Name == checksumsAssetName {
			return asset, nil
		}
	}
	return Asset{}, fmt.Errorf("release %s 缺少 %s 校验文件", release.TagName, checksumsAssetName)
}
