// SPDX-License-Identifier: GPL-2.0-or-later

package platform

import "io/fs"

type missingFS struct{}

func (missingFS) Open(string) (fs.File, error) { return nil, fs.ErrNotExist }
