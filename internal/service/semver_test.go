package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		name            string
		latest, current string
		want            bool
	}{
		{"patch supérieur", "1.0.1", "1.0.0", true},
		{"mineure supérieure", "1.2.0", "1.1.9", true},
		{"majeure supérieure", "2.0.0", "1.9.9", true},
		{"comparaison numérique et non textuelle", "1.10.0", "1.9.0", true},
		{"version identique", "1.0.0", "1.0.0", false},
		{"version installée plus récente", "1.0.0", "1.2.0", false},
		{"préfixe v accepté", "v1.1.0", "1.0.0", true},
		{"release > pré-release", "1.0.0", "1.0.0-beta.1", true},
		{"pré-release < release", "1.0.0-beta.1", "1.0.0", false},
		{"pré-release numérique", "1.0.0-beta.2", "1.0.0-beta.1", true},
		{"rc > beta (ordre alphabétique)", "1.0.0-rc.1", "1.0.0-beta.9", true},
		{"métadonnées de build ignorées", "1.0.0+build.5", "1.0.0", false},
		{"non semver différent : mise à jour signalée", "latest-build", "1.0.0", true},
		{"non semver identique : pas de mise à jour", "nightly", "nightly", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, isNewerVersion(tc.latest, tc.current))
		})
	}
}

func TestParseSemver_Invalide(t *testing.T) {
	for _, v := range []string{"", "1", "1.2", "1.2.3.4", "a.b.c", "1.2.-3", "1.2.3-"} {
		_, ok := parseSemver(v)
		assert.False(t, ok, v)
	}
}
