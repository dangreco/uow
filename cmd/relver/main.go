// SPDX-License-Identifier: GPL-2.0-or-later

// relver maps release versions for the release workflows:
//
//	relver apk <semver>                          apk version of a release
//	relver nightly <base> <RFC3339 time> <sha>   "semver apk" of a nightly build
//	relver feed-plan                             "channel tag" lines from `gh release list --json tagName,name,isPrerelease,publishedAt` on stdin
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/dangreco/uow/internal/release"
)

const usage = "usage: relver apk <semver> | relver nightly <base> <RFC3339 time> <sha> | relver feed-plan < releases.json"

func main() {
	if len(os.Args) < 2 {
		usageExit()
	}
	args := os.Args[2:]
	switch os.Args[1] {
	case "apk":
		if len(args) != 1 {
			usageExit()
		}
		v, err := release.APK(args[0])
		if err != nil {
			fail(err)
		}
		fmt.Println(v)
	case "nightly":
		if len(args) != 3 {
			usageExit()
		}
		t, err := time.Parse(time.RFC3339, args[1])
		if err != nil {
			fail(err)
		}
		semver, apk, err := release.Nightly(args[0], t, args[2])
		if err != nil {
			fail(err)
		}
		fmt.Println(semver, apk)
	case "feed-plan":
		if len(args) != 0 {
			usageExit()
		}
		rs, err := release.ParseGHList(os.Stdin)
		if err != nil {
			fail(err)
		}
		// Releases with an unusable version are left out of the feed; say so
		// and carry on, one odd tag must not stop the others from shipping.
		lines, err := release.FeedPlan(rs)
		if err != nil {
			fmt.Fprintln(os.Stderr, "relver: warning:", err)
		}
		for _, l := range lines {
			fmt.Println(l)
		}
	default:
		usageExit()
	}
}

func usageExit() {
	fmt.Fprintln(os.Stderr, usage)
	os.Exit(2)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "relver:", err)
	os.Exit(1)
}
