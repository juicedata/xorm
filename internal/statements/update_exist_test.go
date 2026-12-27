// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package statements

import (
	"database/sql"
	"reflect"
	"strings"
	"testing"
	"time"

	"xorm.io/xorm/contexts"

	"github.com/stretchr/testify/assert"
	"xorm.io/builder"
	"xorm.io/xorm/schemas"
)

func updatesFor(t *testing.T, bean *condBean, opts ...func(*Statement)) ([]string, []any) {
	t.Helper()
	s := newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(bean).Elem()))
	for _, o := range opts {
		o(s)
	}
	cols, args, err := s.BuildUpdates(reflect.ValueOf(bean).Elem(), false, false, false, true, true)
	assert.NoError(t, err)
	assert.Equal(t, len(cols), len(args))
	return cols, args
}

func argOf(cols []string, args []any, col string) (any, bool) {
	for i, c := range cols {
		if c == "`"+col+"` = ?" || c == "`"+col+"`=?" {
			return args[i], true
		}
	}
	return nil, false
}

func TestBuildUpdatesKinds(t *testing.T) {
	v := 3
	ts := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	bean := &condBean{
		Name: "n", MyName: "m", Int: 1, Uint: 2, Float: 1.5, When: ts, PtrInt: &v,
		NullStr: sql.NullString{String: "s", Valid: true},
		Tags:    []string{"a"}, Raw: []byte("xyz"), Meta: map[string]int{"k": 1},
	}
	cols, args := updatesFor(t, bean)
	for col, want := range map[string]any{
		"name": "n", "my_name": "m", "i": 1, "u": uint(2), "f": 1.5,
		"pi": 3, "ns": "s", "tags": `["a"]`, "raw": []byte("xyz"), "meta": `{"k":1}`,
	} {
		got, ok := argOf(cols, args, col)
		assert.True(t, ok, col)
		assert.Equal(t, want, got, col)
	}
	_, ok := argOf(cols, args, "when")
	assert.True(t, ok)
	// false bool and empty array are skipped
	_, ok = argOf(cols, args, "flag")
	assert.False(t, ok)
	_, ok = argOf(cols, args, "arr")
	assert.False(t, ok)

	// bools are included when requested
	bean = &condBean{Flag: false}
	cols, args = updatesFor(t, bean, func(s *Statement) { s.UseBool("flag") })
	got, ok := argOf(cols, args, "flag")
	assert.True(t, ok)
	assert.Equal(t, false, got)

	// zero values with MustCols
	cols, _ = updatesFor(t, &condBean{}, func(s *Statement) { s.MustCols("name", "i", "u", "f") })
	for _, c := range []string{"name", "i", "u", "f"} {
		_, ok = argOf(cols, nil2(cols), c)
		assert.True(t, ok, c)
	}
}

func nil2(cols []string) []any { return make([]any, len(cols)) }

func TestBuildUpdatesNilAndNullable(t *testing.T) {
	// nil pointer is skipped by default
	cols, _ := updatesFor(t, &condBean{})
	_, ok := argOf(cols, nil2(cols), "pi")
	assert.False(t, ok)

	// AllCols includes nil pointers as NULL
	cols, args := updatesFor(t, &condBean{}, func(s *Statement) { s.AllCols() })
	got, ok := argOf(cols, args, "pi")
	assert.True(t, ok)
	assert.Nil(t, got)

	// Nullable turns zero values of nullable columns into NULL
	cols, args = updatesFor(t, &condBean{}, func(s *Statement) { s.Nullable("name") })
	got, ok = argOf(cols, args, "name")
	assert.True(t, ok)
	assert.Nil(t, got)

	// MustCols with value false skips the column even if set
	cols, _ = updatesFor(t, &condBean{Name: "n"}, func(s *Statement) { s.MustColumnMap["name"] = false })
	_, ok = argOf(cols, nil2(cols), "name")
	assert.False(t, ok)
}

func TestBuildUpdatesSpecialColumns(t *testing.T) {
	type special struct {
		ID      int64     `xorm:"id pk autoincr"`
		Name    string    `xorm:"name"`
		Version int       `xorm:"version"`
		Created time.Time `xorm:"created"`
		Updated time.Time `xorm:"updated"`
		Deleted time.Time `xorm:"deleted"`
	}
	now := time.Now()
	bean := special{ID: 1, Name: "n", Version: 2, Created: now, Updated: now, Deleted: now}

	build := func(version, updated, autoIncr bool, opts ...func(*Statement)) []string {
		s := newTypedStatement(t, schemas.MYSQL)
		assert.NoError(t, s.SetRefValue(reflect.ValueOf(bean)))
		for _, o := range opts {
			o(s)
		}
		cols, _, err := s.BuildUpdates(reflect.ValueOf(bean), version, updated, false, autoIncr, true)
		assert.NoError(t, err)
		return cols
	}

	cols := build(false, false, false)
	assert.Equal(t, []string{"`name` = ?"}, cols)

	cols = build(true, true, true)
	assert.Contains(t, cols, "`version` = ?")
	assert.Contains(t, cols, "`updated` = ?")
	assert.Contains(t, cols, "`id` = ?")
	assert.NotContains(t, cols, "`created` = ?")
	assert.NotContains(t, cols, "`deleted` = ?")

	// created is only updated when explicitly selected; deleted when unscoped
	cols = build(false, false, false, func(s *Statement) { s.Cols("created", "name") })
	assert.Contains(t, cols, "`created` = ?")
	cols = build(false, false, false, func(s *Statement) { s.SetUnscoped() })
	assert.Contains(t, cols, "`deleted` = ?")

	// columns used by Incr/Decr/Expr are not set again
	cols = build(false, false, false, func(s *Statement) { s.Incr("name") })
	assert.NotContains(t, cols, "`name` = ?")
	cols = build(false, false, false, func(s *Statement) { s.Decr("name") })
	assert.NotContains(t, cols, "`name` = ?")
	cols = build(false, false, false, func(s *Statement) { s.SetExpr("name", "x") })
	assert.NotContains(t, cols, "`name` = ?")
	cols = build(false, false, false, func(s *Statement) { s.Omit("name") })
	assert.NotContains(t, cols, "`name` = ?")
}

func TestOrWhere(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	s.Where("a=?", 1).Or("b=?", 2).Or(builder.Eq{"c": 3}, builder.Eq{"d": 4}).Or(map[string]any{"e": 5})
	assert.NoError(t, s.LastError)
	q, args, err := builder.ToSQL(s.cond)
	assert.NoError(t, err)
	assert.Equal(t, "((a=?)) OR (b=?) OR c=? OR d=? OR `e`=?", q)
	assert.Equal(t, []any{1, 2, 3, 4, 5}, args)

	s.Or(123)
	assert.ErrorIs(t, s.LastError, ErrConditionType)

	s = newTypedStatement(t, schemas.MYSQL)
	s.And(builder.Eq{"a": 1}, builder.Eq{"b": 2}).And(map[string]any{"c": 3}).And(1.5)
	assert.ErrorIs(t, s.LastError, ErrConditionType)
}

func TestSQLSetter(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	s.SQL(builder.Select("id").From("t").Where(builder.Eq{"a": 1}))
	assert.NoError(t, s.LastError)
	assert.Equal(t, "SELECT id FROM t WHERE a=?", s.RawSQL)
	assert.Equal(t, []any{1}, s.RawParams)

	s = newTypedStatement(t, schemas.MYSQL)
	s.SQL(builder.Select("id")) // missing table: invalid builder
	assert.Error(t, s.LastError)

	s = newTypedStatement(t, schemas.MYSQL)
	s.SQL(123)
	assert.ErrorIs(t, s.LastError, ErrUnSupportedSQLType)
}

func TestGenInsertMapSQLWithConds(t *testing.T) {
	// "insert where": INSERT ... SELECT ... FROM ... WHERE
	s := newTypedStatement(t, schemas.MYSQL)
	s.Where("Code1=?", "x")
	s.SetExpr("Code2", "now()")
	sql, args, err := s.GenInsertMapSQL([]string{"Caption"}, []any{"a"})
	assert.NoError(t, err)
	assert.Equal(t, "INSERT INTO `TestTable` (`Caption`,`Code2`) SELECT ?,now() FROM `TestTable` WHERE (Code1=?)", sql)
	assert.Equal(t, []any{"a", "x"}, args)

	s = newTypedStatement(t, schemas.MYSQL)
	s.Where("Code1=?", "x")
	sql, args, err = s.GenInsertMapSQL([]string{"Caption"}, []any{"a"})
	assert.NoError(t, err)
	assert.Equal(t, "INSERT INTO `TestTable` (`Caption`) SELECT ? FROM `TestTable` WHERE (Code1=?)", sql)
	assert.Equal(t, []any{"a", "x"}, args)
}

func TestWriteInsertOutput(t *testing.T) {
	type auto struct {
		ID   int64  `xorm:"id pk autoincr"`
		Name string `xorm:"name"`
	}
	s := newTypedStatement(t, schemas.MSSQL)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(auto{})))
	var b strings.Builder
	assert.NoError(t, s.writeInsertOutput(&b, s.RefTable))
	assert.Equal(t, " OUTPUT Inserted.[id]", b.String())

	// other dialects write nothing
	s = newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(auto{})))
	b.Reset()
	assert.NoError(t, s.writeInsertOutput(&b, s.RefTable))
	assert.Equal(t, "", b.String())
}

func TestGenExistSQLNoRefTable(t *testing.T) {
	newNoRef := func(db schemas.DBType) *Statement {
		s := newTypedStatement(t, db)
		s.RefTable = nil
		s.tableName = "tbl"
		s.Where("a=?", 1)
		return s
	}

	sql, args, err := newNoRef(schemas.MYSQL).GenExistSQL()
	assert.NoError(t, err)
	assert.Equal(t, "SELECT 1 FROM `tbl` WHERE (a=?) LIMIT 1", sql)
	assert.Equal(t, []any{1}, args)

	sql, _, err = newNoRef(schemas.MSSQL).GenExistSQL()
	assert.NoError(t, err)
	assert.Equal(t, "SELECT TOP 1 * FROM [tbl] WHERE (a=?)", sql)

	sql, _, err = newNoRef(schemas.ORACLE).GenExistSQL()
	assert.NoError(t, err)
	assert.Equal(t, `SELECT * FROM "tbl" WHERE (a=?) AND ROWNUM=1`, sql)

	// oracle without conditions
	s := newNoRef(schemas.ORACLE)
	s.cond = builder.NewCond()
	sql, _, err = s.GenExistSQL()
	assert.NoError(t, err)
	assert.Equal(t, `SELECT * FROM "tbl" WHERE ROWNUM=1`, sql)

	// beans must be pointers
	s = newTypedStatement(t, schemas.MYSQL)
	_, _, err = s.GenExistSQL(TestType{})
	assert.Error(t, err)

	// missing table name
	s = newNoRef(schemas.MYSQL)
	s.tableName = ""
	_, _, err = s.GenExistSQL()
	assert.ErrorIs(t, err, ErrTableNotFound)

	// an ID cannot be resolved without a reference table, whatever the dialect
	for _, db := range []schemas.DBType{schemas.MYSQL, schemas.POSTGRES, schemas.SQLITE, schemas.MSSQL, schemas.ORACLE} {
		sql, args, err = newNoRef(db).ID(schemas.PK{1, 2}).GenExistSQL()
		assert.True(t, IsIDConditionWithNoTableErr(err), "%s: unexpected error: %v", db, err)
		assert.Empty(t, sql)
		assert.Nil(t, args)
	}

	// non-struct pointer beans don't set the ref table
	s = newTypedStatement(t, schemas.MYSQL)
	var n int
	sql, _, err = s.GenExistSQL(&n)
	assert.NoError(t, err)
	assert.Contains(t, sql, "LIMIT 1")
}

func TestWriteJoinTableVariants(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	sub := builder.Select("id").From("sub").Where(builder.Eq{"a": 1})
	s.Join("LEFT", *sub, "sub.id=TestTable.ID")
	w := builder.NewWriter()
	assert.NoError(t, s.writeJoins(w))
	assert.Contains(t, w.String(), "LEFT JOIN (SELECT")
	assert.Contains(t, w.String(), "`sub`")
	assert.Equal(t, []any{1}, w.Args())

	s = newTypedStatement(t, schemas.MYSQL)
	s.Join("LEFT", []string{"other", "o"}, "o.id=TestTable.ID")
	w = builder.NewWriter()
	assert.NoError(t, s.writeJoins(w))
	assert.Equal(t, " LEFT JOIN `other` AS `o` ON o.id=TestTable.ID", w.String())

	s = newTypedStatement(t, schemas.MYSQL)
	s.Join("LEFT", TestType{}, "x=y")
	w = builder.NewWriter()
	assert.NoError(t, s.writeJoins(w))
	assert.Contains(t, w.String(), "`TestTable`")
}

func TestWriteUpdateJoinAliasExpr(t *testing.T) {
	run := func(db schemas.DBType) (string, []any, error) {
		s := newTypedStatement(t, db)
		s.Alias("a").Join("INNER", "other o", "o.id=a.ID").
			SetExpr("Code1", "").
			SetExpr("Code2", builder.Select("x").From("y").Where(builder.Eq{"k": 1})).
			SetExpr("Code3", 7).
			Where("a.ID=?", 5)
		w := builder.NewWriter()
		err := s.WriteUpdate(w, s.cond, reflect.ValueOf(TestType{}), []string{"`Caption` = ?"}, []any{"z"})
		return w.String(), w.Args(), err
	}

	for _, db := range []schemas.DBType{schemas.MYSQL, schemas.POSTGRES, schemas.MSSQL, schemas.SQLITE} {
		sql, args, err := run(db)
		assert.NoError(t, err, db)
		assert.Contains(t, sql, "UPDATE", db)
		assert.Contains(t, sql, "= ''", db)
		assert.Contains(t, sql, "= (SELECT", db)
		assert.Contains(t, sql, "= ?", db)
		assert.Contains(t, args, "z", db)
		assert.Contains(t, args, 7, db)
		assert.Contains(t, args, 5, db)
	}

	sql, _, err := run(schemas.MSSQL)
	assert.NoError(t, err)
	assert.Contains(t, sql, "UPDATE a SET")
	assert.Contains(t, sql, "FROM [TestTable] a,")

	sql, _, err = run(schemas.POSTGRES)
	assert.NoError(t, err)
	assert.Contains(t, sql, `UPDATE "TestTable" AS a SET`)
	assert.Contains(t, sql, " FROM ")
}

func TestSetContextCache(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	cache := contexts.NewMemoryContextCache()
	s.SetContextCache(cache)
	assert.Equal(t, cache, s.Context)
}
