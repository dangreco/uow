// SPDX-License-Identifier: GPL-2.0-or-later

// Package release maps release versions between SemVer (git tags, the uow
// binary) and apk-tools v3 version strings (OpenWrt packages).
package release

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

var semverRE = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)(-beta(\.(\d+))?)?$`)

// apkBase maps a SemVer to an apk version without the -rN revision:
// 0.4.0-beta.2 -> 0.4.0_beta2, 0.4.0-beta -> 0.4.0_beta.
func apkBase(semver string) (string, error) {
	m := semverRE.FindStringSubmatch(semver)
	if m == nil {
		return "", fmt.Errorf("version %q is not X.Y.Z or X.Y.Z-beta[.N]", semver)
	}
	v := m[1] + "." + m[2] + "." + m[3]
	if m[4] != "" {
		v += "_beta" + m[6]
	}
	return v, nil
}

// APK returns the apk package version for a release SemVer, with revision -r1.
func APK(semver string) (string, error) {
	v, err := apkBase(semver)
	if err != nil {
		return "", err
	}
	return v + "-r1", nil
}

// Nightly returns the SemVer and apk version of a nightly build of base (the
// latest release tag without its "v"). The SemVer carries the UTC build time
// and the first 7 characters of sha as build metadata; the apk version adds
// _p<time>, which sorts after base and before the next release.
func Nightly(base string, t time.Time, sha string) (semver, apk string, err error) {
	v, err := apkBase(base)
	if err != nil {
		return "", "", err
	}
	if t.IsZero() {
		return "", "", fmt.Errorf("nightly: no build time")
	}
	// apk orders a bare _beta above _beta1 and later, so a nightly of a bare
	// beta must count as beta 0 to sort below the next beta.
	if strings.HasSuffix(v, "_beta") {
		v += "0"
	}
	if len(sha) < 7 {
		return "", "", fmt.Errorf("nightly: commit %q is shorter than 7 characters", sha)
	}
	stamp := t.UTC().Format("200601021504")
	return base + "+nightly." + stamp + "." + sha[:7], v + "_p" + stamp + "-r1", nil
}
