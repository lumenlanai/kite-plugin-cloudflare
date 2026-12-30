package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBuildRelease(t *testing.T) {
	t.Chdir(t.TempDir())
	manifest := []byte("{\n  \"name\": \"sample\", \"version\": \"1.2.3\",\n  \"extensions\": {\"com.lumenlan.kite\": {\"protocol\": \"1.3\"}}\n}\n")
	if err := os.WriteFile("plugin.json", manifest, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir("packages", 0o755); err != nil {
		t.Fatal(err)
	}
	expectedPlatforms := []string{"any", "darwin-amd64", "darwin-arm64", "linux-amd64", "linux-arm64", "windows-amd64", "windows-arm64"}
	for _, platform := range expectedPlatforms {
		filename := "sample-1.2.3-" + platform + ".zip"
		if err := os.WriteFile(filepath.Join("packages", filename), []byte("fixture:"+platform), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := run([]string{"build", "-dist", "packages"}, "v1.2.3", true); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("packages/release.json")
	if err != nil {
		t.Fatal(err)
	}
	var output struct {
		Name           string `json:"name"`
		Version        string `json:"version"`
		Protocol       string `json:"protocol"`
		MinCore        string `json:"minCore"`
		Source         string `json:"source"`
		ManifestSHA256 string `json:"manifestSha256"`
		Artifacts      []struct {
			Platform string `json:"platform"`
			URL      string `json:"url"`
			SHA256   string `json:"sha256"`
		} `json:"artifacts"`
	}
	if err := json.Unmarshal(raw, &output); err != nil {
		t.Fatal(err)
	}
	if output.Name != "sample" || output.Version != "1.2.3" || output.Protocol != "1.3" ||
		output.MinCore != "v0.53.0" || output.Source != "official" ||
		output.ManifestSHA256 != fmt.Sprintf("%x", sha256.Sum256(manifest)) ||
		len(output.Artifacts) != len(expectedPlatforms) {
		t.Fatalf("invalid release: %s", raw)
	}
	for i, platform := range expectedPlatforms {
		entry := output.Artifacts[i]
		wantURL := "https://plugins.lumenlan.com/v1/packages/sample/1.2.3/sample-1.2.3-" + platform + ".zip"
		wantSHA := fmt.Sprintf("%x", sha256.Sum256([]byte("fixture:"+platform)))
		if entry.Platform != platform || entry.URL != wantURL || entry.SHA256 != wantSHA {
			t.Fatalf("artifact %d: %+v, want %s %s %s", i, entry, platform, wantURL, wantSHA)
		}
	}
	copied, err := os.ReadFile("packages/plugin.json")
	if err != nil || !bytes.Equal(copied, manifest) {
		t.Fatalf("manifest copy differs from input: %v", err)
	}
	if err := run([]string{"build", "-dist", "packages"}, "", false); err != nil {
		t.Fatalf("rehearsal without a tag: %v", err)
	}
	for _, tag := range []string{"v9.9.9", ""} {
		if err := run([]string{"build", "-dist", "packages"}, tag, true); err == nil ||
			!strings.Contains(err.Error(), "does not match manifest version") {
			t.Fatalf("mismatched release tag %q returned %v", tag, err)
		}
	}
}

// Kite refuses a protocol 1.3 package with tools that has no skills/<name>/SKILL.md.
// The same source must also package to the same bytes in any time zone at any time.
func TestPackagesCarryTheGuide(t *testing.T) {
	raw, err := os.ReadFile("../../plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct{ Name, Version string }
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	// The real package recipe, with its output elsewhere and no compiling.
	pack := func(zone string) string {
		out := t.TempDir()
		command := exec.Command("make", "-C", "../..", "package", "CURDIR="+out, "GO=true")
		command.Env = append(os.Environ(), "TZ="+zone)
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("make package: %v\n%s", err, output)
		}
		return filepath.Join(out, "dist")
	}
	first := pack("UTC")
	time.Sleep(2 * time.Second) // zip stores times in two-second steps
	second := pack("Asia/Shanghai")
	stamp := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	guide := "skills/" + manifest.Name + "/SKILL.md"
	for _, platform := range []string{"any", "darwin-amd64", "darwin-arm64", "linux-amd64", "linux-arm64", "windows-amd64", "windows-arm64"} {
		filename := manifest.Name + "-" + manifest.Version + "-" + platform + ".zip"
		original, err := os.ReadFile(filepath.Join(first, filename))
		if err != nil {
			t.Fatal(err)
		}
		repeated, err := os.ReadFile(filepath.Join(second, filename))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(original, repeated) {
			t.Fatalf("%s: packaging the same source twice produced different bytes", platform)
		}
		archive, err := zip.NewReader(bytes.NewReader(original), int64(len(original)))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range archive.File {
			if strings.HasPrefix(entry.Name, "./") || !entry.Modified.Equal(stamp) {
				t.Fatalf("%s: entry %q modified %s", platform, entry.Name, entry.Modified)
			}
		}
		file, err := archive.Open(guide)
		if err != nil {
			t.Fatalf("%s: package has no %s: %v", platform, guide, err)
		}
		body, err := io.ReadAll(file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(body), "---\nname: "+manifest.Name+"\ndescription: ") {
			t.Fatalf("%s: %s must be named after the plugin", platform, guide)
		}
	}
	// make reads these, not this process: open them so a cached result notices a change.
	for _, input := range []string{"../../Makefile", "../../" + guide} {
		if _, err := os.ReadFile(input); err != nil {
			t.Fatal(err)
		}
	}
}
