// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2027 TUTODECODE Association <contact@tutodecode.org>

package tdcprofile

import (
	"encoding/json"
	"time"
)

// Certificate est un certificat de fin de cours, délivré hors-ligne.
//
// v1 : structure + sérialisation seulement. Le champ Signature est prévu mais
// n'est pas encore rempli par une vraie crypto : le schéma de signature
// hors-ligne vérifiable (p. ex. Ed25519 avec la clé de l'association) reste à
// décider. Tant qu'il est vide, un certificat prouve une progression locale,
// pas une authenticité opposable.
type Certificate struct {
	CourseID    string
	CourseTitle string
	IssuedAt    time.Time
	// Signature hors-ligne (à venir). Vide tant que non signé.
	Signature string
}

// IsSigned indique si le certificat porte une signature.
func (c Certificate) IsSigned() bool { return c.Signature != "" }

type certificateJSON struct {
	CourseID    string `json:"courseId"`
	CourseTitle string `json:"courseTitle"`
	IssuedAt    string `json:"issuedAt"`
	Signature   string `json:"signature,omitempty"`
}

// MarshalJSON sérialise le certificat au format partagé (SPEC.md).
func (c Certificate) MarshalJSON() ([]byte, error) {
	return json.Marshal(certificateJSON{
		CourseID:    c.CourseID,
		CourseTitle: c.CourseTitle,
		IssuedAt:    formatTimestamp(c.IssuedAt),
		Signature:   c.Signature,
	})
}

// UnmarshalJSON lit un certificat du format partagé.
func (c *Certificate) UnmarshalJSON(data []byte) error {
	var raw certificateJSON
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	issued, err := parseTimestamp(raw.IssuedAt)
	if err != nil {
		return err
	}
	c.CourseID = raw.CourseID
	c.CourseTitle = raw.CourseTitle
	c.IssuedAt = issued
	c.Signature = raw.Signature
	return nil
}
