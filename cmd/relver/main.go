// SPDX-License-Identifier: GPL-2.0-or-later

// relver maps release versions for the release workflows:
//
//	relver apk <semver>                          apk version of a release
//	relver nightly <base> <RFC3339 time> <sha>   "semver apk" of a nightly build
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/dangreco/uow/internal/release"
)

const usage = "usage: relver apk <semver> | relver nightly <base> <RFC3339 time> <sha>"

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
