package service

import (
	"strconv"
	"strings"
)

// semver est une version MAJOR.MINOR.PATCH avec un éventuel suffixe de pré-release.
// Les métadonnées de build (+xxx) sont ignorées, comme le prévoit la spec SemVer 2.0.
type semver struct {
	major, minor, patch int
	prerelease          []string
}

// parseSemver accepte "1.2.3", "v1.2.3", "1.2.3-beta.1" et "1.2.3+build".
func parseSemver(s string) (semver, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}

	var pre string
	if i := strings.IndexByte(s, '-'); i >= 0 {
		s, pre = s[:i], s[i+1:]
		if pre == "" {
			return semver{}, false
		}
	}

	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return semver{}, false
	}

	nums := [3]int{}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return semver{}, false
		}
		nums[i] = n
	}

	v := semver{major: nums[0], minor: nums[1], patch: nums[2]}
	if pre != "" {
		v.prerelease = strings.Split(pre, ".")
	}
	return v, true
}

// compareSemver renvoie -1 si a < b, 0 si a == b et 1 si a > b.
func compareSemver(a, b semver) int {
	for _, d := range [3]int{a.major - b.major, a.minor - b.minor, a.patch - b.patch} {
		if d != 0 {
			return sign(d)
		}
	}

	// Une version sans pré-release est plus grande que la même avec pré-release.
	switch {
	case len(a.prerelease) == 0 && len(b.prerelease) == 0:
		return 0
	case len(a.prerelease) == 0:
		return 1
	case len(b.prerelease) == 0:
		return -1
	}

	for i := 0; i < len(a.prerelease) && i < len(b.prerelease); i++ {
		if c := comparePrereleaseID(a.prerelease[i], b.prerelease[i]); c != 0 {
			return c
		}
	}
	return sign(len(a.prerelease) - len(b.prerelease))
}

func comparePrereleaseID(a, b string) int {
	an, aErr := strconv.Atoi(a)
	bn, bErr := strconv.Atoi(b)
	switch {
	case aErr == nil && bErr == nil:
		return sign(an - bn)
	case aErr == nil:
		return -1 // les identifiants numériques passent avant les alphanumériques
	case bErr == nil:
		return 1
	default:
		return strings.Compare(a, b)
	}
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	default:
		return 0
	}
}

// isNewerVersion indique si latest est plus récente que current.
// Si l'une des deux n'est pas une version semver valide, on signale une mise à jour
// dès que les deux chaînes diffèrent.
func isNewerVersion(latest, current string) bool {
	l, okL := parseSemver(latest)
	c, okC := parseSemver(current)
	if !okL || !okC {
		return strings.TrimSpace(latest) != strings.TrimSpace(current)
	}
	return compareSemver(l, c) > 0
}
