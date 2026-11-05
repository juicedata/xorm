// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tags

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLooksLikeUnknownSQLType(t *testing.T) {
	cases := []struct {
		name   string
		tag    string
		params []string
		want   bool
	}{
		{"bare all-uppercase token is not flagged", "BIGNIT", nil, false},
		{"bare unknown type is not flagged", "SMALLSERIAL", nil, false},
		{"lowercase column name override", "mycolumn", nil, false},
		{"mixed case column name override", "MyColumn", nil, false},
		{"typo with digit params", "VARCAHR", []string{"255"}, true},
		{"typo with two digit params", "NUMERIX", []string{"10", "2"}, true},
		{"lowercase typo with digit params", "varcahr", []string{"255"}, true},
		{"digit params with non-digit param", "somefunc", []string{"'x'"}, false},
		{"digit params with quoted content", "name", []string{"'sub'"}, false},
		{"empty name", "", nil, false},
	}

	for _, kase := range cases {
		t.Run(kase.name, func(t *testing.T) {
			got := looksLikeUnknownSQLType(kase.tag, kase.params)
			assert.Equal(t, kase.want, got)
		})
	}
}

func TestUnknownSQLTypeWarningSuggestsQuoting(t *testing.T) {
	w := unknownSQLTypeWarning("Name", tag{name: "VARCAHR", params: []string{"255"}})
	assert.Equal(t, "VARCAHR(255)", w.Tag)
	assert.Contains(t, w.Message, `"VARCAHR(255)"`)
	assert.Contains(t, w.Message, "quote it as 'VARCAHR(255)'")
}
