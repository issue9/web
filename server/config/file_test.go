// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package config

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/issue9/assert/v6"
	"github.com/issue9/filter"

	"github.com/issue9/web"
	"github.com/issue9/web/locales"
)

func TestLoadConfigOf(t *testing.T) {
	a := assert.New(t, false)
	configDir := "./testdata"

	valid := func(a *assert.Assertion, conf *configOf[empty]) {
		a.Equal(conf.HTTP.Port, ":8082").
			Equal(conf.Timezone, "Africa/Addis_Ababa").
			Length(conf.HTTP.Headers, 2).
			Length(conf.MediaTypes, 3)
	}

	files := []string{"web.hjson", "web.huml", "web.json", "web.jsonc", "web.kdl", "web.toml", "web.xml", "web.yaml"}
	for _, file := range files {
		t.Run(file, func(t *testing.T) {
			a := a.New(t)

			conf, err := loadConfig[empty](configDir, file, false)
			a.NotError(err).NotNil(conf)
			valid(a, conf)
		})
	}

	conf, err := loadConfig[empty](configDir, "invalid-web.xml", false)
	a.Error(err).Nil(conf)
	merr := filter.Map{"o.http.acme.domains": []web.LocaleStringer{locales.CanNotBeEmpty}}
	a.Equal(err, errors.Join(web.NewError("file %[1]s has following errors:\n%[2]s", "invalid-web.xml", merr)))

	conf, err = loadConfig[empty]("./testdata/not-exists", "web.yaml", false)
	a.ErrorIs(err, fs.ErrNotExist).Nil(conf)

	customConf, err := loadConfig[userData](configDir, "user.xml", false)
	a.NotError(err).NotNil(customConf)
	a.Equal(customConf.User.ID, 1)
}
