// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2027 TUTODECODE Association <contact@tutodecode.org>

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"t2c/pkg/tdcprofile"
)

// TestTouchProfileCreatesAndExposes vérifie le point d'appel réel : au lancement
// TouchProfile crée/entretient le profil partagé, et /api/profile le restitue.
func TestTouchProfileCreatesAndExposes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tutodecode", "profile.json")
	t.Setenv(tdcprofile.EnvProfilePath, path)

	d := NewDashboard()

	// Profil absent : l'interface le signale.
	req := httptest.NewRequest(http.MethodGet, "/api/profile", nil)
	rec := httptest.NewRecorder()
	d.handleProfile(rec, req)
	var before map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &before); err != nil {
		t.Fatalf("json: %v", err)
	}
	if before["exists"] != false {
		t.Fatalf("profil inattendu avant lancement : %v", before)
	}

	// Lancement : crée le profil et ouvre la série du jour.
	d.TouchProfile()

	p, found, err := tdcprofile.Load(path)
	if err != nil || !found {
		t.Fatalf("profil non créé : found=%v err=%v", found, err)
	}
	if p.StreakDays != 1 {
		t.Errorf("série = %d, veut 1", p.StreakDays)
	}
	if p.ID == "" {
		t.Error("id local vide")
	}

	// Idempotent sur la journée : relancer ne double pas la série.
	d.TouchProfile()
	if p2, _, _ := tdcprofile.Load(path); p2.StreakDays != 1 {
		t.Errorf("série après 2e lancement = %d, veut 1", p2.StreakDays)
	}

	// L'interface expose désormais le profil.
	rec = httptest.NewRecorder()
	d.handleProfile(rec, httptest.NewRequest(http.MethodGet, "/api/profile", nil))
	var after map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &after); err != nil {
		t.Fatalf("json: %v", err)
	}
	if after["exists"] != true {
		t.Fatalf("profil absent après lancement : %v", after)
	}
	if after["streakDays"].(float64) != 1 {
		t.Errorf("streakDays exposé = %v, veut 1", after["streakDays"])
	}
	rank, _ := after["rank"].(map[string]any)
	if rank["id"] != "novice" {
		t.Errorf("rang initial = %v, veut novice", rank["id"])
	}
}

// TestProfileRejectsNonGet vérifie la garde de méthode.
func TestProfileRejectsNonGet(t *testing.T) {
	d := NewDashboard()
	rec := httptest.NewRecorder()
	d.handleProfile(rec, httptest.NewRequest(http.MethodPost, "/api/profile", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("code = %d, veut 405", rec.Code)
	}
}
