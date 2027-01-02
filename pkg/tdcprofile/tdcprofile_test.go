// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2027 TUTODECODE Association <contact@tutodecode.org>

package tdcprofile

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func day(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 12, 0, 0, 0, time.UTC)
}

func TestRankForXP(t *testing.T) {
	cases := []struct {
		xp   int
		want string
	}{
		{0, "novice"},
		{199, "novice"},
		{200, "initie"},
		{300, "initie"},
		{499, "initie"},
		{500, "apprenti"},
		{16000, "architecte"},
		{999999, "architecte"},
	}
	for _, c := range cases {
		if got := RankForXP(c.xp, nil).ID; got != c.want {
			t.Errorf("RankForXP(%d) = %q, veut %q", c.xp, got, c.want)
		}
	}
}

func TestNextRankAfter(t *testing.T) {
	if r, ok := NextRankAfter(0, nil); !ok || r.ID != "initie" {
		t.Errorf("NextRankAfter(0) = %q,%v ; veut initie,true", r.ID, ok)
	}
	if r, ok := NextRankAfter(300, nil); !ok || r.ID != "apprenti" {
		t.Errorf("NextRankAfter(300) = %q,%v ; veut apprenti,true", r.ID, ok)
	}
	if _, ok := NextRankAfter(16000, nil); ok {
		t.Error("NextRankAfter(16000) devrait être au sommet (false)")
	}
}

func TestProfileRankDerived(t *testing.T) {
	p := Fresh("u1", "Max", day(2027, 1, 1)).AddXP(300)
	if p.Rank().ID != "initie" {
		t.Errorf("Rank = %q, veut initie", p.Rank().ID)
	}
	if r, ok := p.NextRank(); !ok || r.ID != "apprenti" {
		t.Errorf("NextRank = %q,%v ; veut apprenti,true", r.ID, ok)
	}
}

func TestAddXPIgnoresNonPositiveAndIsImmutable(t *testing.T) {
	p := Fresh("u1", "Max", day(2027, 1, 1))
	p2 := p.AddXP(50)
	if p.XP != 0 {
		t.Errorf("original modifié : XP = %d, veut 0", p.XP)
	}
	if p2.XP != 50 {
		t.Errorf("AddXP(50) = %d, veut 50", p2.XP)
	}
	if got := p2.AddXP(0).AddXP(-10).XP; got != 50 {
		t.Errorf("montant <= 0 ignoré attendu, XP = %d, veut 50", got)
	}
}

func TestRegisterActivityStreak(t *testing.T) {
	p := Fresh("u1", "Max", day(2027, 1, 1))

	// Première activité : série = 1.
	p = p.RegisterActivity(day(2027, 1, 1))
	if p.StreakDays != 1 {
		t.Fatalf("1re activité : série = %d, veut 1", p.StreakDays)
	}

	// Même jour (heure différente) : inchangée.
	again := p.RegisterActivity(time.Date(2027, 1, 1, 23, 59, 0, 0, time.UTC))
	if again.StreakDays != 1 {
		t.Errorf("même jour : série = %d, veut 1", again.StreakDays)
	}

	// Lendemain : +1.
	p = p.RegisterActivity(day(2027, 1, 2))
	if p.StreakDays != 2 {
		t.Errorf("lendemain : série = %d, veut 2", p.StreakDays)
	}

	// Trou de 2 jours : remise à 1.
	p = p.RegisterActivity(day(2027, 1, 5))
	if p.StreakDays != 1 {
		t.Errorf("série cassée : série = %d, veut 1", p.StreakDays)
	}

	// Horloge en arrière : inchangée.
	back := p.RegisterActivity(day(2027, 1, 3))
	if back.StreakDays != 1 || !back.LastActiveDay.Equal(civilDate(day(2027, 1, 5))) {
		t.Errorf("horloge en arrière : série/jour = %d/%v inattendus", back.StreakDays, back.LastActiveDay)
	}
}

func TestWithCertificateNoDuplicateAndImmutable(t *testing.T) {
	p := Fresh("u1", "Max", day(2027, 1, 1))
	c := Certificate{CourseID: "big-o", CourseTitle: "Big-O", IssuedAt: day(2027, 1, 2)}
	p2 := p.WithCertificate(c)
	if len(p.Certificates) != 0 {
		t.Errorf("original modifié : %d certificats", len(p.Certificates))
	}
	if len(p2.Certificates) != 1 || !p2.HasCertificate("big-o") {
		t.Fatalf("certificat non ajouté : %+v", p2.Certificates)
	}
	// Doublon sur courseId refusé.
	p3 := p2.WithCertificate(Certificate{CourseID: "big-o", CourseTitle: "Autre", IssuedAt: day(2027, 1, 3)})
	if len(p3.Certificates) != 1 {
		t.Errorf("doublon accepté : %d certificats", len(p3.Certificates))
	}
}

func TestJSONRoundTrip(t *testing.T) {
	created := time.Date(2027, 1, 1, 22, 49, 28, 123000000, time.UTC)
	p := Fresh("u1", "Max", created).
		AddXP(350).
		RegisterActivity(day(2027, 1, 1)).
		WithCertificate(Certificate{
			CourseID:    "big-o",
			CourseTitle: "Big-O : la complexité",
			IssuedAt:    created,
			Signature:   "sig-xyz",
		})

	data, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var got Profile
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if got.ID != p.ID || got.DisplayName != p.DisplayName || got.XP != p.XP || got.StreakDays != p.StreakDays {
		t.Errorf("champs scalaires perdus : %+v", got)
	}
	if !got.CreatedAt.Equal(p.CreatedAt) {
		t.Errorf("createdAt : %v != %v", got.CreatedAt, p.CreatedAt)
	}
	if got.LastActiveDay == nil || !got.LastActiveDay.Equal(civilDate(day(2027, 1, 1))) {
		t.Errorf("lastActiveDay : %v", got.LastActiveDay)
	}
	if len(got.Certificates) != 1 || got.Certificates[0].Signature != "sig-xyz" ||
		!got.Certificates[0].IssuedAt.Equal(created) {
		t.Errorf("certificat perdu : %+v", got.Certificates)
	}
}

func TestMarshalEmptyCertificatesIsArray(t *testing.T) {
	p := Fresh("u1", "Max", day(2027, 1, 1))
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"certificates":[]`) {
		t.Errorf("certificats vides doivent donner [] : %s", data)
	}
	if strings.Contains(string(data), "lastActiveDay") {
		t.Errorf("lastActiveDay absent attendu quand jamais actif : %s", data)
	}
}

// TestReadReferenceFormat vérifie la lecture du format exact de la SPEC et la
// tolérance de l'émission héritée de Dart pour lastActiveDay (datetime complet).
func TestReadReferenceFormat(t *testing.T) {
	// lastActiveDay hérité : datetime local sans fuseau (sortie Dart actuelle).
	const legacy = `{
      "schema": 1,
      "id": "u1",
      "displayName": "Max",
      "createdAt": "2027-01-01T22:49:28.123Z",
      "xp": 350,
      "streakDays": 4,
      "lastActiveDay": "2027-01-01T00:00:00.000",
      "certificates": [
        {"courseId":"big-o","courseTitle":"Big-O","issuedAt":"2027-01-01T22:49:28.123Z"}
      ]
    }`
	var p Profile
	if err := json.Unmarshal([]byte(legacy), &p); err != nil {
		t.Fatalf("lecture format de référence : %v", err)
	}
	if p.XP != 350 || p.StreakDays != 4 || p.Rank().ID != "initie" {
		t.Errorf("valeurs inattendues : xp=%d série=%d rang=%s", p.XP, p.StreakDays, p.Rank().ID)
	}
	if p.LastActiveDay == nil || !p.LastActiveDay.Equal(civilDate(day(2027, 1, 1))) {
		t.Errorf("lastActiveDay hérité mal lu : %v", p.LastActiveDay)
	}
	if len(p.Certificates) != 1 || p.Certificates[0].IsSigned() {
		t.Errorf("certificat : %+v (ne doit pas être signé)", p.Certificates)
	}

	// Format canonique date seule.
	var p2 Profile
	canon := strings.Replace(legacy, "2027-01-01T00:00:00.000", "2027-01-02", 1)
	if err := json.Unmarshal([]byte(canon), &p2); err != nil {
		t.Fatalf("lecture date canonique : %v", err)
	}
	if p2.LastActiveDay == nil || !p2.LastActiveDay.Equal(civilDate(day(2027, 1, 2))) {
		t.Errorf("date canonique mal lue : %v", p2.LastActiveDay)
	}
}

func TestSaveLoadAtomicAndMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "profile.json")

	// Fichier absent : found == false, pas d'erreur.
	if _, found, err := Load(path); err != nil || found {
		t.Fatalf("fichier absent : found=%v err=%v", found, err)
	}

	p := Fresh("u1", "Max", day(2027, 1, 1)).AddXP(500).RegisterActivity(day(2027, 1, 1))
	if err := Save(path, p); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, found, err := Load(path)
	if err != nil || !found {
		t.Fatalf("Load après Save : found=%v err=%v", found, err)
	}
	if got.XP != 500 || got.Rank().ID != "apprenti" || got.StreakDays != 1 {
		t.Errorf("profil relu incorrect : %+v", got)
	}
}

func TestSharedProfilePathEnvOverride(t *testing.T) {
	t.Setenv(EnvProfilePath, "/tmp/forced/profile.json")
	got, err := SharedProfilePath()
	if err != nil {
		t.Fatal(err)
	}
	if got != "/tmp/forced/profile.json" {
		t.Errorf("override env ignoré : %q", got)
	}
}
