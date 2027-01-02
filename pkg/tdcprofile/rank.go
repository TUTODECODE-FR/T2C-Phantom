// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2027 TUTODECODE Association <contact@tutodecode.org>

// Package tdcprofile est l'implémentation Go du socle de profil TUTODECODE
// (série, XP, rang, certificats), partagé entre les apps via un fichier JSON.
//
// Il suit la spécification neutre du dépôt tdc_profile (SPEC.md), dont le
// paquet Dart du même nom est l'implémentation de référence. Le format et la
// sémantique sont identiques, afin que la progression investie d'un
// utilisateur soit réellement partagée sur une machine.
package tdcprofile

// Rank est un rang du parcours, atteint à partir d'un seuil d'XP.
//
// Les rangs sont un pur dérivé de l'XP : ils ne se stockent pas dans le profil,
// ils se calculent. Un clone peut copier l'échelle ; il ne peut pas copier l'XP
// réellement accumulée.
type Rank struct {
	ID    string
	Label string
	MinXP int
}

// DefaultRanks est l'échelle par défaut, du premier lancement à l'expertise.
// Ordonnée par MinXP croissant — invariant dont dépendent RankForXP et
// NextRankAfter.
var DefaultRanks = []Rank{
	{"novice", "Novice", 0},
	{"initie", "Initié", 200},
	{"apprenti", "Apprenti", 500},
	{"technicien", "Technicien", 1000},
	{"operateur", "Opérateur", 2000},
	{"analyste", "Analyste", 4000},
	{"expert", "Expert", 8000},
	{"architecte", "Architecte", 16000},
}

// RankForXP renvoie le rang courant pour un montant d'xp : le plus haut dont le
// seuil est atteint.
func RankForXP(xp int, ladder []Rank) Rank {
	if len(ladder) == 0 {
		ladder = DefaultRanks
	}
	current := ladder[0]
	for _, r := range ladder {
		if xp >= r.MinXP {
			current = r
		} else {
			break
		}
	}
	return current
}

// NextRankAfter renvoie le prochain rang à atteindre et true, ou un rang vide et
// false si xp est déjà au sommet.
func NextRankAfter(xp int, ladder []Rank) (Rank, bool) {
	if len(ladder) == 0 {
		ladder = DefaultRanks
	}
	for _, r := range ladder {
		if xp < r.MinXP {
			return r, true
		}
	}
	return Rank{}, false
}
