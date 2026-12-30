// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package statements

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"xorm.io/builder"
	"xorm.io/xorm/schemas"
)

func TestJoinBuilderAlias(t *testing.T) {
	newSub := func() *builder.Builder {
		return builder.Select("`id`").From("`sub`").Where(builder.Eq{"a": 1})
	}
	tests := []struct {
		name  string
		db    schemas.DBType
		table any
		sql   string
	}{
		{"pointer", schemas.SQLITE, []any{newSub(), "s"}, "(SELECT `id` FROM `sub` WHERE a=?) `s`"},
		{"value", schemas.SQLITE, []any{*newSub(), "s"}, "(SELECT `id` FROM `sub` WHERE a=?) `s`"},
		{"reserved word", schemas.MYSQL, []any{newSub(), "order"}, "(SELECT `id` FROM `sub` WHERE a=?) `order`"},
		{"unicode", schemas.MYSQL, []any{newSub(), "别名_1"}, "(SELECT `id` FROM `sub` WHERE a=?) `别名_1`"},
		{"common quotes", schemas.POSTGRES, []any{newSub(), "`s`"}, `(SELECT "id" FROM "sub" WHERE a=?) "s"`},
		{"dialect quotes", schemas.MSSQL, []any{newSub(), "[s]"}, "(SELECT [id] FROM [sub] WHERE a=?) [s]"},
		{"oracle", schemas.ORACLE, []any{newSub(), "s"}, `(SELECT "id" FROM "sub" WHERE a=?) "s"`},
		{"bare pointer", schemas.POSTGRES, newSub(), `(SELECT "id" FROM "sub" WHERE a=?) "sub"`},
		{"bare value", schemas.POSTGRES, *newSub(), `(SELECT "id" FROM "sub" WHERE a=?) "sub"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTypedStatement(t, tt.db)
			s.Join("LEFT", tt.table, "x.id=? AND x.b=?", 2, 3)
			w := builder.NewWriter()
			assert.NoError(t, s.writeJoins(w))
			assert.Equal(t, " LEFT JOIN "+tt.sql+" ON x.id=? AND x.b=?", w.String())
			assert.Equal(t, []any{1, 2, 3}, w.Args())
		})
	}

	// table name aliases keep their existing behavior
	s := newTypedStatement(t, schemas.MYSQL)
	s.Join("LEFT", []any{"other", "o"}, "o.id=1").Join("LEFT", []any{TestType{}, "tt"}, "tt.id=1")
	w := builder.NewWriter()
	assert.NoError(t, s.writeJoins(w))
	assert.Equal(t, " LEFT JOIN `other` AS `o` ON o.id=1 LEFT JOIN `TestTable` AS `tt` ON tt.id=1", w.String())
}

func TestJoinBuilderAliasInvalid(t *testing.T) {
	sub := builder.Select("id").From("sub")
	var nilSub *builder.Builder
	tests := []struct {
		name  string
		table any
	}{
		{"nil builder", []any{nilSub, "s"}},
		{"bare nil builder", nilSub},
		{"nil table", nil},
		{"nil table with alias", []any{nil, "s"}},
		{"missing alias", []any{sub}},
		{"missing alias of value", []any{*sub}},
		{"extra element", []any{sub, "s", "t"}},
		{"nil alias", []any{sub, nil}},
		{"non-string alias", []any{sub, 1}},
		{"empty", []any{sub, ""}},
		{"empty quoted", []any{sub, "``"}},
		{"lone quote", []any{sub, "`"}},
		{"blank", []any{sub, " "}},
		{"qualified", []any{sub, "a.b"}},
		{"two words", []any{sub, "AS s"}},
		{"embedded quote", []any{sub, "s` ON 1=1 --"}},
		{"embedded quote in quotes", []any{sub, "`a`b`"}},
		{"injection", []any{sub, "s;DROP"}},
		{"comment", []any{sub, "s--"}},
		{"placeholder", []any{sub, "s?"}},
		{"star", []any{sub, "*"}},
		{"leading digit", []any{sub, "1s"}},
		{"invalid utf8", []any{sub, "s\xff"}},
		{"empty builder", []any{builder.Builder{}, "s"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTypedStatement(t, schemas.MYSQL)
			s.Join("LEFT", tt.table, "1=1")
			assert.NotPanics(t, func() {
				assert.Error(t, s.writeJoins(builder.NewWriter()))
			})
		})
	}
}
