// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package server

import (
	"testing"
	"time"

	"github.com/issue9/assert/v6"
	"github.com/issue9/mux/v10/header"
	"golang.org/x/text/language"

	"github.com/issue9/web"
)

func TestSanitizeOptions(t *testing.T) {
	a := assert.New(t, false)

	o, err := sanitizeOptions()
	a.NotError(err).NotNil(o).
		Equal(o.location, time.Local).
		NotNil(o.logs).
		NotNil(o.idGenerator).
		Equal(o.requestIDKey, header.XRequestID).
		NotNil(o.negotiation).
		NotZero(len(o.plugins))

	o, err = sanitizeOptions(
		WithNegotiation(web.NewNegotiation(language.MustParse("zh-Hant"), nil)),
	)
	a.NotError(err).NotNil(o).Equal(o.negotiation.Language(), language.MustParse("zh-Hant"))

	a.PanicString(func() {
		sanitizeOptions(WithLogs(nil))
	}, "参数 h 不能为 nil")
}
