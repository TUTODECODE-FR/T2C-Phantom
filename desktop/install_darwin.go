//go:build darwin

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const appName = "T2C Phantom.app"

// bundlePath : …/T2C Phantom.app à partir de …/Contents/MacOS/T2C-Phantom.
func bundlePath(exe string) string {
	return filepath.Dir(filepath.Dir(filepath.Dir(exe)))
}

func installPlan(exe string) *installer {
	bundle := bundlePath(exe)
	if !strings.HasSuffix(bundle, ".app") {
		return nil
	}
	home, _ := os.UserHomeDir()
	for _, dir := range []string{"/Applications", filepath.Join(home, "Applications")} {
		if strings.HasPrefix(bundle, dir+"/") {
			return nil // déjà dans Applications
		}
	}
	// Déjà installée (souvent : l'original du zip relancé depuis Téléchargements
	// ou le Dock) : ouvrir la copie installée si elle est au moins aussi récente.
	mine := bundleVersion(bundle)
	for _, dir := range []string{"/Applications", filepath.Join(home, "Applications")} {
		installed := filepath.Join(dir, appName)
		if v := bundleVersion(installed); v != "" && mine != "" && !versionLess(v, mine) {
			return &installer{openExisting: func() error { return startDetached("open", installed) }}
		}
	}
	// Lancée depuis le zip téléchargé : macOS l'exécute depuis une copie
	// temporaire en lecture seule (« App Translocation ») qu'on ne peut pas
	// déplacer ; on la copie, et l'original reste dans Téléchargements.
	translocated := strings.Contains(bundle, "/AppTranslocation/")
	return &installer{
		title:   "Déplacer dans Applications ?",
		message: "T2C Phantom n'est pas dans le dossier Applications. Le déplacer pour le retrouver dans le Launchpad et le Dock ?",
		install: func() (string, error) {
			dst := filepath.Join("/Applications", appName)
			if !writable("/Applications") {
				dst = filepath.Join(home, "Applications", appName)
				_ = os.MkdirAll(filepath.Dir(dst), 0o755)
			}
			// copie à côté, puis remplacement : l'ancienne version reste en
			// place tant que la nouvelle n'est pas entièrement copiée
			tmp := dst + ".installation"
			if err := os.RemoveAll(tmp); err != nil {
				return "", fmt.Errorf("impossible de préparer %s : %v", tmp, err)
			}
			if err := copyBundle(bundle, tmp); err != nil {
				_ = os.RemoveAll(tmp)
				if translocated {
					// ouvre le dossier cible pour un glisser-déposer manuel ; le
					// message d'erreur suffit si Finder ne s'ouvre pas
					_ = exec.Command("open", filepath.Dir(dst)).Start()
					return "", fmt.Errorf("macOS a lancé T2C Phantom depuis une copie protégée (App Translocation) qui ne peut pas être copiée. "+
						"Glisse « %s » depuis ton dossier Téléchargements dans le dossier %s qui vient de s'ouvrir, puis relance-la depuis là. (%v)",
						appName, filepath.Dir(dst), err)
				}
				return "", fmt.Errorf("copie vers %s : %v", dst, err)
			}
			old := dst + ".ancienne"
			if err := os.RemoveAll(old); err != nil {
				return "", fmt.Errorf("impossible de préparer %s : %v", old, err)
			}
			if _, err := os.Stat(dst); err == nil {
				if err := os.Rename(dst, old); err != nil {
					_ = os.RemoveAll(tmp)
					return "", fmt.Errorf("impossible de remplacer %s : %v", dst, err)
				}
			}
			if err := os.Rename(tmp, dst); err != nil {
				_ = os.Rename(old, dst) // remet l'ancienne version
				return "", fmt.Errorf("impossible d'installer %s : %v", dst, err)
			}
			_ = os.RemoveAll(old)
			if !translocated {
				_ = os.RemoveAll(bundle) // déplacement : on retire l'original
			}
			return dst, nil
		},
	}
}

var shortVersionRe = regexp.MustCompile(`<key>CFBundleShortVersionString</key>\s*<string>([^<]*)</string>`)

// bundleVersion : CFBundleShortVersionString du bundle ("" si illisible).
func bundleVersion(bundle string) string {
	b, err := os.ReadFile(filepath.Join(bundle, "Contents", "Info.plist"))
	if err != nil {
		return ""
	}
	if m := shortVersionRe.FindSubmatch(b); m != nil {
		return strings.TrimSpace(string(m[1]))
	}
	return ""
}

// versionLess : a < b en comparant les nombres séparés par des points.
func versionLess(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x < y
		}
	}
	return false
}

// copyBundle : ditto (garde attributs et signature) ; sous App Translocation,
// ditto peut échouer (« Cannot get the real path for source ») : cp -Rp en secours.
func copyBundle(src, dst string) error {
	out, err := exec.Command("ditto", src, dst).CombinedOutput()
	if err == nil {
		return nil
	}
	_ = os.RemoveAll(dst)
	if out2, err2 := exec.Command("cp", "-Rp", src, dst).CombinedOutput(); err2 != nil {
		return fmt.Errorf("ditto : %v %s ; cp : %v %s", err, strings.TrimSpace(string(out)), err2, strings.TrimSpace(string(out2)))
	}
	return nil
}

func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".t2c-write-test-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

// relaunch ouvre la nouvelle copie (nouvelle instance) ; l'appelant quitte ensuite.
func relaunch(appPath string) error {
	return startDetached("open", "-n", appPath)
}

func detach(*exec.Cmd) {}
