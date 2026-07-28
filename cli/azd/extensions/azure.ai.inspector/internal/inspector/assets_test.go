// Copyright (c) Microsoft Corporation. All rights reserved.
// Licensed under the MIT License.

package inspector

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAssetsUsesEmbeddedAssetsByDefault(t *testing.T) {
	t.Setenv(assetsDirEnvVar, "")

	assets, err := Assets()
	if err != nil {
		t.Fatalf("Assets() returned error: %v", err)
	}

	index, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		t.Fatalf("read embedded index.html: %v", err)
	}
	if !strings.Contains(strings.ToLower(string(index)), "<html") {
		t.Fatalf("embedded index.html does not look like HTML")
	}
}

func TestAssetsUsesExternalAssetsDirectory(t *testing.T) {
	assetsDir := t.TempDir()
	writeAssetFile(t, assetsDir, "index.html", "<html>external</html>")
	writeAssetFile(t, assetsDir, "marker.txt", "external marker")
	t.Setenv(assetsDirEnvVar, assetsDir)

	assets, err := Assets()
	if err != nil {
		t.Fatalf("Assets() returned error: %v", err)
	}

	marker, err := fs.ReadFile(assets, "marker.txt")
	if err != nil {
		t.Fatalf("read external marker: %v", err)
	}
	if got := string(marker); got != "external marker" {
		t.Fatalf("marker = %q, want %q", got, "external marker")
	}
}

func TestAssetsRejectsInvalidExternalAssetsDirectory(t *testing.T) {
	tests := []struct {
		name      string
		prepare   func(t *testing.T) string
		wantError string
	}{
		{
			name: "missing directory",
			prepare: func(t *testing.T) string {
				return filepath.Join(t.TempDir(), "missing")
			},
			wantError: "index.html",
		},
		{
			name: "missing index",
			prepare: func(t *testing.T) string {
				return t.TempDir()
			},
			wantError: "index.html",
		},
		{
			name: "index is directory",
			prepare: func(t *testing.T) string {
				dir := t.TempDir()
				if err := os.Mkdir(filepath.Join(dir, "index.html"), 0o700); err != nil {
					t.Fatalf("create index.html directory: %v", err)
				}
				return dir
			},
			wantError: "regular index.html",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assetsDir := test.prepare(t)
			t.Setenv(assetsDirEnvVar, assetsDir)

			_, err := Assets()
			if err == nil {
				t.Fatal("Assets() returned nil error")
			}
			if !strings.Contains(err.Error(), assetsDirEnvVar) {
				t.Fatalf("error = %q, want environment variable name", err)
			}
			if !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("error = %q, want %q", err, test.wantError)
			}
		})
	}
}

func TestAssetsHandlerReloadsExternalIndex(t *testing.T) {
	assetsDir := t.TempDir()
	writeAssetFile(t, assetsDir, "index.html", "<html>first</html>")
	t.Setenv(assetsDirEnvVar, assetsDir)

	assets, err := Assets()
	if err != nil {
		t.Fatalf("Assets() returned error: %v", err)
	}
	handler := assetsHandler(assets, 8087)

	assertIndexContains(t, handler, "first")
	writeAssetFile(t, assetsDir, "index.html", "<html>second</html>")
	assertIndexContains(t, handler, "second")
}

func TestServerStartRejectsInvalidExternalAssetsDirectory(t *testing.T) {
	assetsDir := t.TempDir()
	t.Setenv(assetsDirEnvVar, assetsDir)

	err := New(Config{Port: pickFreePort(t)}).Start(t.Context(), nil)
	if err == nil {
		t.Fatal("Start() returned nil error")
	}
	if !strings.Contains(err.Error(), assetsDirEnvVar) ||
		!strings.Contains(err.Error(), "index.html") {
		t.Fatalf("error = %q, want actionable external assets error", err)
	}
}

func writeAssetFile(t *testing.T, dir, name, contents string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func assertIndexContains(t *testing.T, handler http.Handler, want string) {
	t.Helper()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", response.Code)
	}
	if !strings.Contains(response.Body.String(), want) {
		t.Fatalf("GET / body = %q, want it to contain %q", response.Body.String(), want)
	}
}
