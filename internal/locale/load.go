// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package locale

import (
	"io/fs"

	"github.com/issue9/config"
	"github.com/issue9/messages/serialize"
	"golang.org/x/text/message/catalog"
)

// Load 加载本地化内容到 b
func Load(s config.Serializers, b *catalog.Builder, glob string, fsys ...fs.FS) error {
	search := func(p string) serialize.UnmarshalFunc {
		if ss, found := s.GetByFilename(p); found && ss != nil {
			return ss.Unmarshal
		}
		return nil
	}
	langs, err := serialize.LoadFSGlob(search, glob, fsys...)
	if err != nil {
		return err
	}

	for _, lang := range langs {
		if err := lang.Catalog(b); err != nil {
			return err
		}
	}
	return nil
}
