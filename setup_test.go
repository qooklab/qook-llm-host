package main

import (
	"os"
	"regexp"
	"testing"
)

// A plan-only run stops before downloading, so a missing helper shows only on a
// real install. Every function the setup scripts call must be defined in them.
func TestSetupScriptsDefineWhatTheyCall(t *testing.T) {
	for file, check := range map[string]struct{ calls, defined []string }{
		"setup-windows.ps1": {[]string{"Add-Asset", "Add-Listed", "Get-VerifiedAsset"}, []string{"function Add-Asset", "function Add-Listed", "function Get-VerifiedAsset"}},
		"setup-linux.sh":    {[]string{"add", "listed", "fetch", "unpack"}, []string{`(?m)^add\(\)`, `(?m)^listed\(\)`, `(?m)^fetch\(\)`, `(?m)^unpack\(\)`}},
	} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for i, pattern := range check.defined {
			if !regexp.MustCompile(pattern).Match(b) {
				t.Error(file, "calls but does not define", check.calls[i])
			}
		}
	}
}
