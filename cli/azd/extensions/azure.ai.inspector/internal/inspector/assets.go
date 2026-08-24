// Copyright (c) Microsoft Corporation. All rights reserved.
// Licensed under the MIT License.

// Package inspector serves the embedded Agent Inspector SPA and proxies
// its localhost calls over a JSON-RPC WebSocket.
package inspector

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
)

const assetsDirEnvVar = "AZD_AI_INSPECTOR_ASSETS_DIR"

//go:embed all:assets
var embeddedAssets embed.FS

// Assets returns the SPA bundle rooted at the assets directory.
func Assets() (fs.FS, error) {
	if assetsDir := os.Getenv(assetsDirEnvVar); assetsDir != "" {
		externalAssets := os.DirFS(assetsDir)
		indexInfo, err := fs.Stat(externalAssets, "index.html")
		if err != nil {
			return nil, fmt.Errorf(
				"%s=%q must contain a readable index.html: %w",
				assetsDirEnvVar,
				assetsDir,
				err,
			)
		}
		if !indexInfo.Mode().IsRegular() {
			return nil, fmt.Errorf(
				"%s=%q must contain a regular index.html file",
				assetsDirEnvVar,
				assetsDir,
			)
		}
		if _, err := fs.ReadFile(externalAssets, "index.html"); err != nil {
			return nil, fmt.Errorf(
				"%s=%q must contain a readable index.html: %w",
				assetsDirEnvVar,
				assetsDir,
				err,
			)
		}

		return externalAssets, nil
	}

	sub, err := fs.Sub(embeddedAssets, "assets")
	if err != nil {
		return nil, fmt.Errorf("load embedded inspector assets: %w", err)
	}
	return sub, nil
}
