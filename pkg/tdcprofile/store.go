// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2027 TUTODECODE Association <contact@tutodecode.org>

package tdcprofile

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// EnvProfilePath est la variable d'environnement qui impose le chemin du
// fichier de profil partagé (levier de T2OS, « la maison »).
const EnvProfilePath = "TUTODECODE_PROFILE"

// SharedProfilePath renvoie l'emplacement canonique du fichier de profil
// partagé entre les apps de bureau (voir SPEC.md §1) :
//   - $TUTODECODE_PROFILE si défini ;
//   - sinon <données partagées>/tutodecode/profile.json, selon l'OS.
func SharedProfilePath() (string, error) {
	if p := os.Getenv(EnvProfilePath); p != "" {
		return p, nil
	}
	dir, err := sharedDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tutodecode", "profile.json"), nil
}

func sharedDataDir() (string, error) {
	switch runtime.GOOS {
	case "windows":
		if appData := os.Getenv("APPDATA"); appData != "" {
			return appData, nil
		}
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Application Support"), nil
	default: // linux et autres Unix
		if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
			return xdg, nil
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".local", "share"), nil
	}
	// Windows sans APPDATA : repli sur le dossier personnel.
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return home, nil
}

// Load lit le profil depuis path. Un fichier absent n'est pas une erreur :
// found vaut alors false et le profil est vide.
func Load(path string) (profile Profile, found bool, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Profile{}, false, nil
		}
		return Profile{}, false, err
	}
	if err := json.Unmarshal(data, &profile); err != nil {
		return Profile{}, false, err
	}
	return profile, true, nil
}

// Save écrit le profil dans path de façon atomique : fichier temporaire dans le
// même dossier, vidé sur disque, puis renommé. Le dossier parent est créé au
// besoin.
func Save(path string, p Profile) (err error) {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".profile-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		if err != nil {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
