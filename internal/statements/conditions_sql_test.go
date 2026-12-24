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

func TestQuoteReplacerPerDialect(t *testing.T) {
	tests := []struct {
		db   schemas.DBType
		want string
	}{
		{schemas.POSTGRES, `"a" = '` + "`b`" + `' AND "c" > ?`},
		{schemas.MSSQL, `[a] = '` + "`b`" + `' AND [c] > ?`},
		{schemas.MYSQL, "`a` = '`b`' AND `c` > ?"},
	}
	for _, tt := range tests {
		t.Run(string(tt.db), func(t *testing.T) {
			s := newTypedStatement(t, tt.db)
			w := builder.NewWriter()
			// backticks inside single-quoted literals must be left untouched
			n, err := s.QuoteReplacer(w).Write([]byte("`a` = '`b`' AND `c` > ?"))
			assert.NoError(t, err)
			assert.Equal(t, tt.want, w.String())
			assert.Equal(t, len(tt.want), n)
		})
	}
}

func TestWriteWhereDialectQuotingAndArgOrder(t *testing.T) {
	s := newTypedStatement(t, schemas.POSTGRES)
	s.Where("`age` > ?", 18).
		And(map[string]any{"name": "bob"}).
		In("id", []int{3, 1, 3}).
		NotIn("role", []string{})
	assert.NoError(t, s.LastError)

	w := builder.NewWriter()
	assert.NoError(t, s.writeWhere(w))
	// map keys go through the dialect quoter, raw backticks through QuoteReplacer,
	// slice IN values are deduplicated in order, and an empty NOT IN is a tautology.
	assert.Equal(t, ` WHERE ("age" > ?) AND "name"=? AND "id" IN (?,?) AND 0=0`, w.String())
	assert.Equal(t, []any{18, "bob", 3, 1}, w.Args())
}

func TestEmptyInAndInvalidConditions(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	// Without variadic arguments, builder drops both conditions before rendering.
	s.In("id").NotIn("role")
	assert.NoError(t, s.LastError)
	assert.False(t, s.Conds().IsValid())

	// An explicit empty slice is one argument and must match no rows.
	s.In("code", []string{})
	q, args, err := builder.ToSQL(s.Conds())
	assert.NoError(t, err)
	assert.Equal(t, "0=1", q)
	assert.Empty(t, args)

	// empty expressions and empty conds are dropped and produce no WHERE
	s = newTypedStatement(t, schemas.MYSQL)
	s.Where("").And(builder.NewCond()).Or("")
	assert.NoError(t, s.LastError)
	assert.False(t, s.Conds().IsValid())
	w := builder.NewWriter()
	assert.NoError(t, s.writeWhere(w))
	assert.Empty(t, w.String())
	assert.Empty(t, w.Args())
}

func TestConditionTypeErrorIsSticky(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	s.Where("a=?", 1).And(struct{}{})
	assert.ErrorIs(t, s.LastError, ErrConditionType)

	// the rejected condition is not merged, later valid ones still are,
	// and the error is not cleared by subsequent calls
	s.And("b=?", 2)
	assert.ErrorIs(t, s.LastError, ErrConditionType)
	q, args, err := builder.ToSQL(s.Conds())
	assert.NoError(t, err)
	assert.Equal(t, "(a=?) AND (b=?)", q)
	assert.Equal(t, []any{1, 2}, args)
}

func TestBuilderCondIgnoresNonCondExtras(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	s.And(builder.Eq{"a": 1}, "junk", builder.Neq{"b": 2}, 5)
	assert.NoError(t, s.LastError)
	q, args, err := builder.ToSQL(s.Conds())
	assert.NoError(t, err)
	assert.Equal(t, "a=? AND b<>?", q)
	assert.Equal(t, []any{1, 2}, args)

	s = newTypedStatement(t, schemas.MYSQL)
	s.Or(builder.Eq{"a": 1}, nil, builder.Eq{"b": 2})
	assert.NoError(t, s.LastError)
	q, args, err = builder.ToSQL(s.Conds())
	assert.NoError(t, err)
	assert.Equal(t, "a=? OR b=?", q)
	assert.Equal(t, []any{1, 2}, args)
}

func TestMultiKeyMapOrPrecedence(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	s.And(map[string]any{"b": 2, "a": 1}).Or(map[string]any{"d": 4, "c": 3})
	assert.NoError(t, s.LastError)
	q, args, err := builder.ToSQL(s.Conds())
	assert.NoError(t, err)
	// keys are sorted and each multi-key group is parenthesized under OR
	assert.Equal(t, "(`a`=? AND `b`=?) OR (`c`=? AND `d`=?)", q)
	assert.Equal(t, []any{1, 2, 3, 4}, args)
}
