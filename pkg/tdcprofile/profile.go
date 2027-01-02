// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2027 TUTODECODE Association <contact@tutodecode.org>

package tdcprofile

import (
	"encoding/json"
	"fmt"
	"time"
)

// SchemaVersion est la version du format persistant. À incrémenter lors d'une
// migration.
const SchemaVersion = 1

// Profile est le profil TUTODECODE d'un utilisateur, partagé entre les apps.
//
// Les mutations (AddXP, RegisterActivity, WithCertificate) renvoient une copie
// modifiée sans toucher au profil d'origine, à l'image de l'immuabilité de
// l'implémentation Dart de référence. C'est la progression investie — série,
// XP, rang, certificats — qui ne se copie pas avec le code.
type Profile struct {
	ID          string
	DisplayName string
	CreatedAt   time.Time
	XP          int
	StreakDays  int
	// LastActiveDay est le jour (date civile) de la dernière activité, ou nil.
	LastActiveDay *time.Time
	Certificates  []Certificate
}

// Fresh crée un profil vierge à l'instant now (time.Now() si now est zéro).
func Fresh(id, displayName string, now time.Time) Profile {
	if now.IsZero() {
		now = time.Now()
	}
	return Profile{ID: id, DisplayName: displayName, CreatedAt: now}
}

// Rank renvoie le rang courant, dérivé de l'XP.
func (p Profile) Rank() Rank { return RankForXP(p.XP, nil) }

// NextRank renvoie le prochain rang à viser, ou false au sommet.
func (p Profile) NextRank() (Rank, bool) { return NextRankAfter(p.XP, nil) }

// AddXP ajoute amount points d'XP (un montant négatif ou nul est ignoré).
func (p Profile) AddXP(amount int) Profile {
	if amount <= 0 {
		return p
	}
	p.XP += amount
	return p
}

// RegisterActivity enregistre une activité à la date now et met à jour la
// série : inchangée si déjà comptée aujourd'hui, +1 si la dernière était hier,
// remise à 1 au-delà (série cassée). Première activité : série = 1.
func (p Profile) RegisterActivity(now time.Time) Profile {
	today := civilDate(now)
	if p.LastActiveDay == nil {
		p.StreakDays = 1
		p.LastActiveDay = &today
		return p
	}
	gap := dayDiff(civilDate(*p.LastActiveDay), today)
	if gap <= 0 {
		return p // déjà compté aujourd'hui (ou horloge en arrière)
	}
	if gap == 1 {
		p.StreakDays++
	} else {
		p.StreakDays = 1
	}
	p.LastActiveDay = &today
	return p
}

// WithCertificate ajoute un certificat, sans doublon sur CourseID.
func (p Profile) WithCertificate(cert Certificate) Profile {
	if p.HasCertificate(cert.CourseID) {
		return p
	}
	next := make([]Certificate, 0, len(p.Certificates)+1)
	next = append(next, p.Certificates...)
	next = append(next, cert)
	p.Certificates = next
	return p
}

// HasCertificate indique si un certificat existe pour ce cours.
func (p Profile) HasCertificate(courseID string) bool {
	for _, c := range p.Certificates {
		if c.CourseID == courseID {
			return true
		}
	}
	return false
}

type profileJSON struct {
	Schema        int           `json:"schema"`
	ID            string        `json:"id"`
	DisplayName   string        `json:"displayName"`
	CreatedAt     string        `json:"createdAt"`
	XP            int           `json:"xp"`
	StreakDays    int           `json:"streakDays"`
	LastActiveDay string        `json:"lastActiveDay,omitempty"`
	Certificates  []Certificate `json:"certificates"`
}

// MarshalJSON sérialise le profil au format partagé (SPEC.md).
func (p Profile) MarshalJSON() ([]byte, error) {
	certs := p.Certificates
	if certs == nil {
		certs = []Certificate{}
	}
	out := profileJSON{
		Schema:       SchemaVersion,
		ID:           p.ID,
		DisplayName:  p.DisplayName,
		CreatedAt:    formatTimestamp(p.CreatedAt),
		XP:           p.XP,
		StreakDays:   p.StreakDays,
		Certificates: certs,
	}
	if p.LastActiveDay != nil {
		out.LastActiveDay = formatCivilDate(civilDate(*p.LastActiveDay))
	}
	return json.Marshal(out)
}

// UnmarshalJSON lit un profil du format partagé.
func (p *Profile) UnmarshalJSON(data []byte) error {
	var raw profileJSON
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	created, err := parseTimestamp(raw.CreatedAt)
	if err != nil {
		return fmt.Errorf("tdcprofile: createdAt: %w", err)
	}
	p.ID = raw.ID
	p.DisplayName = raw.DisplayName
	p.CreatedAt = created
	p.XP = raw.XP
	p.StreakDays = raw.StreakDays
	p.Certificates = raw.Certificates
	p.LastActiveDay = nil
	if raw.LastActiveDay != "" {
		day, err := parseCivilDate(raw.LastActiveDay)
		if err != nil {
			return fmt.Errorf("tdcprofile: lastActiveDay: %w", err)
		}
		p.LastActiveDay = &day
	}
	return nil
}

// --- Dates (voir SPEC.md §3) ---

// formatTimestamp rend un horodatage RFC 3339 UTC avec la milliseconde.
func formatTimestamp(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z07:00")
}

// parseTimestamp lit un horodatage RFC 3339 (0 à 9 fractions), en UTC.
func parseTimestamp(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}

// civilDate ramène t à minuit UTC de sa date civile (heure et fuseau ignorés).
func civilDate(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// formatCivilDate rend une date civile au format canonique YYYY-MM-DD.
func formatCivilDate(t time.Time) string {
	return t.Format("2006-01-02")
}

// parseCivilDate lit une date civile : format canonique YYYY-MM-DD, ou, toléré,
// un horodatage complet (émission héritée de Dart) dont on ne retient que la
// date.
func parseCivilDate(s string) (time.Time, error) {
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return civilDate(t), nil
	}
	if t, err := parseTimestamp(s); err == nil {
		return civilDate(t), nil
	}
	for _, layout := range []string{"2006-01-02T15:04:05.999999999", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return civilDate(t), nil
		}
	}
	return time.Time{}, fmt.Errorf("date invalide %q", s)
}

// dayDiff renvoie l'écart en jours entiers entre deux dates civiles (minuit
// UTC), b - a.
func dayDiff(a, b time.Time) int {
	return int(b.Sub(a).Hours()) / 24
}
