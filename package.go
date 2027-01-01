//go:build ignore

// Builds the install bundles and their hashes into dist/. Run: go run package.go
// Models, the engine and personal settings are never put in a bundle; the setup
// script fetches the engine on the target computer.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func main() {
	raw, err := os.ReadFile("VERSION")
	check(err)
	version := strings.TrimSpace(string(raw))
	check(os.MkdirAll("dist", 0755))
	goTool := os.Getenv("GO")
	if goTool == "" {
		goTool = "go"
	}
	common := []string{"README.md", "INSTALL.md", "INSTALL.ko.md", "INSTALL.en.md", "extra-models.txt"}
	sums := ""
	for _, target := range []struct {
		os, binary string
		scripts    []string
	}{
		{"windows", "qook-llm-host.exe", []string{"setup-windows.ps1", "update-windows.ps1"}},
		{"linux", "qook-llm-host", []string{"setup-linux.sh", "update-linux.sh"}},
	} {
		built := filepath.Join("dist", "build-"+target.os, target.binary)
		cmd := exec.Command(goTool, "build", "-trimpath", "-o", built, ".")
		cmd.Env = append(os.Environ(), "GOOS="+target.os, "GOARCH=amd64", "CGO_ENABLED=0")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		check(cmd.Run())

		name := "qook-" + version + "-" + target.os + "-x64.zip"
		var bundle bytes.Buffer
		z := zip.NewWriter(&bundle)
		add := func(path, as string, mode os.FileMode) {
			data, err := os.ReadFile(path)
			check(err)
			// A shell script with Windows line ends does not run.
			if strings.HasSuffix(as, ".sh") {
				data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
			}
			header := &zip.FileHeader{Name: as, Method: zip.Deflate}
			header.SetMode(mode)
			w, err := z.CreateHeader(header)
			check(err)
			_, err = io.Copy(w, bytes.NewReader(data))
			check(err)
		}
		add(built, target.binary, 0755)
		for _, f := range target.scripts {
			add(f, f, 0755)
		}
		for _, f := range common {
			add(f, f, 0644)
		}
		check(z.Close())
		check(os.WriteFile(filepath.Join("dist", name), bundle.Bytes(), 0644))
		sums += fmt.Sprintf("%x  %s\n", sha256.Sum256(bundle.Bytes()), name)
		check(os.RemoveAll(filepath.Dir(built)))
		fmt.Println(name, bundle.Len()>>10, "KB")
	}
	check(os.WriteFile("dist/SHA256SUMS", []byte(sums), 0644))
}
