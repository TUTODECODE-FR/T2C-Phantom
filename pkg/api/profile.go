// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2027 TUTODECODE Association <contact@tutodecode.org>

package api

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"

	"t2c/pkg/tdcprofile"
)

// Le profil TUTODECODE est une progression LOCALE (série/XP/rang/certificats)
// partagée entre les apps de bureau de l'association via un seul fichier
// (voir pkg/tdcprofile/SharedProfilePath). Il est volontairement détaché de
// l'identité réseau de Phantom, qui reste pseudonyme et jetable : l'id du
// profil ne quitte jamais la machine.

// newLocalProfileID tire un identifiant local aléatoire pour un nouveau profil.
func newLocalProfileID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// repli improbable : l'horloge suffit à distinguer une création locale
		return fmt.Sprintf("local-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// TouchProfile enregistre une activité du jour dans le profil partagé au
// lancement de Phantom : ouvrir l'app entretient la série TUTODECODE commune à
// toutes les apps. Crée un profil vierge s'il n'en existe pas encore. Toute
// erreur est non bloquante (l'app démarre quand même) et seulement signalée.
func (d *Dashboard) TouchProfile() {
	path, err := tdcprofile.SharedProfilePath()
	if err != nil {
		fmt.Println("profil TUTODECODE : chemin indisponible :", err)
		return
	}
	p, found, err := tdcprofile.Load(path)
	if err != nil {
		fmt.Println("profil TUTODECODE : lecture impossible :", err)
		return
	}
	if !found {
		p = tdcprofile.Fresh(newLocalProfileID(), "Invité", time.Now())
	}
	p = p.RegisterActivity(time.Now())
	if err := tdcprofile.Save(path, p); err != nil {
		fmt.Println("profil TUTODECODE : écriture impossible :", err)
	}
}

// handleProfile expose le profil partagé à l'interface (lecture seule).
func (d *Dashboard) handleProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET attendu", http.StatusMethodNotAllowed)
		return
	}
	path, err := tdcprofile.SharedProfilePath()
	if err != nil {
		writeJSON(w, map[string]any{"exists": false, "error": err.Error()})
		return
	}
	p, found, err := tdcprofile.Load(path)
	if err != nil {
		writeJSON(w, map[string]any{"exists": false, "error": err.Error()})
		return
	}
	if !found {
		writeJSON(w, map[string]any{"exists": false})
		return
	}

	out := map[string]any{
		"exists":       true,
		"displayName":  p.DisplayName,
		"xp":           p.XP,
		"streakDays":   p.StreakDays,
		"rank":         map[string]any{"id": p.Rank().ID, "label": p.Rank().Label},
		"certificates": len(p.Certificates),
	}
	if next, ok := p.NextRank(); ok {
		out["nextRank"] = map[string]any{
			"id":        next.ID,
			"label":     next.Label,
			"xpToReach": next.MinXP - p.XP,
		}
	}
	if p.LastActiveDay != nil {
		out["lastActiveDay"] = p.LastActiveDay.Format("2006-01-02")
	}
	writeJSON(w, out)
}
