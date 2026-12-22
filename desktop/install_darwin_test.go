//go:build darwin

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallPlanDarwin(t *testing.T) {
	home, _ := os.UserHomeDir()
	exe := func(dir string) string {
		return filepath.Join(dir, "T2C Phantom.app", "Contents", "MacOS", "T2C-Phantom")
	}
	if installPlan(exe("/Applications")) != nil {
		t.Fatal("déjà dans /Applications : rien à proposer")
	}
	if installPlan(exe(filepath.Join(home, "Applications"))) != nil {
		t.Fatal("déjà dans ~/Applications : rien à proposer")
	}
	if installPlan(exe(filepath.Join(home, "Downloads"))) == nil {
		t.Fatal("dans Téléchargements : il faut proposer le déplacement")
	}
	if installPlan("/usr/local/bin/T2C-Phantom") != nil {
		t.Fatal("hors bundle .app : rien à proposer")
	}
}

func TestBundleVersion(t *testing.T) {
	dir := t.TempDir()
	app := filepath.Join(dir, "T2C Phantom.app")
	if bundleVersion(app) != "" {
		t.Fatal("bundle absent : version vide attendue")
	}
	plist := "<dict>\n\t<key>CFBundleShortVersionString</key>\n\t<string>2.1.3</string>\n</dict>"
	if err := os.MkdirAll(filepath.Join(app, "Contents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	if v := bundleVersion(app); v != "2.1.3" {
		t.Fatalf("version lue %q, attendu 2.1.3", v)
	}
}

func TestVersionLess(t *testing.T) {
	for _, c := range []struct {
		a, b string
		less bool
	}{
		{"2.0.0", "2.0.1", true},
		{"2.0.10", "2.0.9", false},
		{"2.1", "2.1.0", false},
		{"2.1.0", "2.1.0", false},
		{"1.9.9", "2.0.0", true},
	} {
		if got := versionLess(c.a, c.b); got != c.less {
			t.Errorf("versionLess(%q, %q) = %v", c.a, c.b, got)
		}
	}
}
