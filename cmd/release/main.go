package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

const extensionID = "com.lumenlan.kite"
const packageBase = "https://plugins.lumenlan.com/v1/packages"

var platforms = []string{
	"any", "darwin-amd64", "darwin-arm64", "linux-amd64", "linux-arm64", "windows-amd64", "windows-arm64",
}

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,39}$`)
var versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)

type artifact struct {
	Platform string `json:"platform"`
	URL      string `json:"url"`
	SHA256   string `json:"sha256"`
}

type release struct {
	Name           string     `json:"name"`
	Version        string     `json:"version"`
	Protocol       string     `json:"protocol"`
	MinCore        string     `json:"minCore"`
	Source         string     `json:"source"`
	ManifestSHA256 string     `json:"manifestSha256"`
	Artifacts      []artifact `json:"artifacts"`
}

func main() {
	tag, hasTag := os.LookupEnv("RELEASE_TAG")
	if err := run(os.Args[1:], tag, hasTag); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, tag string, hasTag bool) error {
	if len(args) == 0 || args[0] != "build" {
		return errors.New("usage: release build -dist dist")
	}
	flags := flag.NewFlagSet("build", flag.ContinueOnError)
	dist := flags.String("dist", "dist", "directory containing the platform packages")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 || *dist == "" {
		return errors.New("usage: release build -dist dist")
	}
	return build(*dist, tag, hasTag)
}

func build(dist, tag string, hasTag bool) error {
	manifest, err := os.ReadFile("plugin.json")
	if err != nil {
		return err
	}
	var info struct {
		Name       string `json:"name"`
		Version    string `json:"version"`
		Extensions map[string]struct {
			Protocol string `json:"protocol"`
		} `json:"extensions"`
	}
	if err := json.Unmarshal(manifest, &info); err != nil {
		return fmt.Errorf("decode plugin.json: %w", err)
	}
	protocol := info.Extensions[extensionID].Protocol
	if !namePattern.MatchString(info.Name) || !versionPattern.MatchString(info.Version) || protocol != "1.0" {
		return errors.New("plugin.json must specify a valid name, version, and protocol 1.0")
	}
	expectedTag := "v" + info.Version
	if hasTag && tag != expectedTag {
		return fmt.Errorf("release tag %q does not match manifest version (expected %q)", tag, expectedTag)
	}
	digest := sha256.Sum256(manifest)
	result := release{
		Name: info.Name, Version: info.Version, Protocol: protocol, MinCore: "v0.50.0",
		Source: "official", ManifestSHA256: hex.EncodeToString(digest[:]),
		Artifacts: make([]artifact, 0, len(platforms)),
	}
	sortedPlatforms := slices.Clone(platforms)
	slices.Sort(sortedPlatforms)
	for _, platform := range sortedPlatforms {
		filename := fmt.Sprintf("%s-%s-%s.zip", info.Name, info.Version, platform)
		checksum, err := fileDigest(filepath.Join(dist, filename))
		if err != nil {
			return err
		}
		result.Artifacts = append(result.Artifacts, artifact{
			Platform: platform, URL: packageBase + "/" + info.Name + "/" + info.Version + "/" + filename, SHA256: checksum,
		})
	}
	contents, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dist, "plugin.json"), manifest, 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dist, "release.json"), append(contents, '\n'), 0o644)
}

func fileDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, f); err != nil {
		return "", fmt.Errorf("hash %s: %w", path, err)
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}
