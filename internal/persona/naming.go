// SPDX-License-Identifier: GPL-2.0-or-later

package persona

import (
	"fmt"
	"strings"
)

// Naming is how the controller names the VAPs of a persona's chip family.
// It is sealed: the two implementations below are all there is.
//
//sumtype:decl
type Naming interface{ naming() }

// QualcommNaming is the builder for Qualcomm chips.
type QualcommNaming struct{}

// MediaTekNaming is the controller's MediaTek builder, which names each VAP
// after its radio (see RadioNames).
type MediaTekNaming struct{}

func (QualcommNaming) naming() {}
func (MediaTekNaming) naming() {}

// ParseNaming reads "qualcomm" or "mediatek", in any case.
func ParseNaming(s string) (Naming, error) {
	switch strings.ToLower(s) {
	case "qualcomm":
		return QualcommNaming{}, nil
	case "mediatek":
		return MediaTekNaming{}, nil
	}
	return nil, fmt.Errorf("unknown naming %q", s)
}

// NamingName is the spelling ParseNaming reads, "" for a nil Naming.
func NamingName(n Naming) string {
	switch n.(type) {
	case QualcommNaming:
		return "qualcomm"
	case MediaTekNaming:
		return "mediatek"
	}
	return ""
}
