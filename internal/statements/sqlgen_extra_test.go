// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package statements

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"xorm.io/builder"
	"xorm.io/xorm/schemas"
)

func TestDateTimeStringMarshal(t *testing.T) {
	d := DateTimeString{Layout: "2006-01-02", Str: "2024-01-01"}
	v, err := d.Value()
	assert.NoError(t, err)
	assert.Equal(t, "2024-01-01", v)

	text, err := d.MarshalText()
	assert.NoError(t, err)
	assert.Equal(t, "2024-01-01", string(text))

	bs, err := d.MarshalJSON()
	assert.NoError(t, err)
	assert.Equal(t, `"2024-01-01"`, string(bs))

	bs, err = json.Marshal(d)
	assert.NoError(t, err)
	assert.Equal(t, `"2024-01-01"`, string(bs))
}

func TestIndexHints(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.IndexHint("use", "", "idx_a"))
	assert.NoError(t, s.IndexHint("force", "JOIN", "idx_b"))
	w := builder.NewWriter()
	assert.NoError(t, s.writeIndexHints(w))
	assert.Equal(t, " USE INDEX(idx_a) FORCE INDEX FOR JOIN(idx_b)", w.String())

	// invalid operator
	s = newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.IndexHint("bad", "", "idx"))
	err := s.writeIndexHints(builder.NewWriter())
	assert.Equal(t, ErrInvalidIndexHintOperator{Op: "BAD"}, err)
	assert.Equal(t, "invalid index hint operator: BAD", err.Error())

	// other dialects are not implemented
	s = newTypedStatement(t, schemas.POSTGRES)
	assert.NoError(t, s.IndexHint("use", "", "idx"))
	assert.ErrorIs(t, s.writeIndexHints(builder.NewWriter()), ErrNotImplemented)

	// no hints
	s = newTypedStatement(t, schemas.POSTGRES)
	assert.NoError(t, s.writeIndexHints(builder.NewWriter()))

	// hints appear in the FROM clause
	s = newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.IndexHint("ignore", "", "idx_c"))
	sql, _, err := s.GenQuerySQL()
	assert.NoError(t, err)
	assert.Contains(t, sql, "FROM `TestTable` IGNORE INDEX(idx_c)")
}

func TestIDParamTypes(t *testing.T) {
	type myInt int32
	type myStr string
	type myUint uint16

	valid := []struct {
		id       any
		expected schemas.PK
	}{
		{1, schemas.PK{1}},
		{"a", schemas.PK{"a"}},
		{uint8(3), schemas.PK{uint8(3)}},
		{myInt(4), schemas.PK{int64(4)}},
		{myStr("s"), schemas.PK{"s"}},
		{myUint(5), schemas.PK{uint64(5)}},
		{schemas.PK{1, 2}, schemas.PK{1, 2}},
		{&schemas.PK{3, 4}, schemas.PK{3, 4}},
		{[]any{5, 6}, schemas.PK{5, 6}},
	}
	for _, tt := range valid {
		s := newTypedStatement(t, schemas.SQLITE)
		s.ID(tt.id)
		assert.NoError(t, s.LastError, "%#v", tt.id)
		assert.Equal(t, tt.expected, s.idParam, "%#v", tt.id)
	}

	// unsupported id type
	s := newTypedStatement(t, schemas.SQLITE)
	s.ID(1.5)
	assert.Error(t, s.LastError)
}

func TestProcessIDParamErrors(t *testing.T) {
	// no id param is a no-op
	s := newTypedStatement(t, schemas.SQLITE)
	assert.NoError(t, s.ProcessIDParam())

	// no reference table
	s = newTypedStatement(t, schemas.SQLITE)
	s.RefTable = nil
	s.ID(1)
	err := s.ProcessIDParam()
	assert.Error(t, err)
	assert.True(t, IsIDConditionWithNoTableErr(err))
	assert.Contains(t, err.Error(), "need reference table")
	assert.False(t, IsIDConditionWithNoTableErr(assert.AnError))

	// pk count mismatch
	s = newTypedStatement(t, schemas.SQLITE)
	s.ID(schemas.PK{1, 2})
	err = s.ProcessIDParam()
	assert.Error(t, err)
	assert.False(t, IsIDConditionWithNoTableErr(err))
}

func TestGenIndexSQLs(t *testing.T) {
	type indexed struct {
		ID   int64  `xorm:"pk"`
		Name string `xorm:"index"`
		Code string `xorm:"unique"`
	}
	s := newTypedStatement(t, schemas.SQLITE)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(indexed{})))

	idx := s.GenIndexSQL()
	assert.Len(t, idx, 1)
	assert.Contains(t, idx[0], "CREATE INDEX")
	assert.Contains(t, idx[0], "`name`")

	uniq := s.GenUniqueSQL()
	assert.Len(t, uniq, 1)
	assert.Contains(t, uniq[0], "CREATE UNIQUE INDEX")
	assert.Contains(t, uniq[0], "`code`")

	del := s.GenDelIndexSQL()
	assert.Len(t, del, 2)
	for _, sql := range del {
		assert.Contains(t, sql, "DROP INDEX")
	}

	// schema prefixed table names are trimmed for dropping
	s = newTypedStatement(t, schemas.SQLITE)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(indexed{})))
	s.RefTable.Name = "sch.indexed"
	s.tableName = "sch.indexed"
	assert.Len(t, s.GenDelIndexSQL(), 2)
}

func TestCondDeleted(t *testing.T) {
	type softNumeric struct {
		ID      int64 `xorm:"pk"`
		Deleted int64 `xorm:"deleted"`
	}
	type softTime struct {
		ID      int64     `xorm:"pk"`
		Deleted time.Time `xorm:"deleted"`
	}
	type softNullable struct {
		ID      int64     `xorm:"pk"`
		Deleted time.Time `xorm:"deleted null"`
	}
	type softNotNull struct {
		ID      int64     `xorm:"pk"`
		Deleted time.Time `xorm:"deleted notnull"`
	}
	type softStamp struct {
		ID      int64     `xorm:"pk"`
		Deleted time.Time `xorm:"TIMESTAMP deleted"`
	}

	s := newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(softNumeric{})))
	sql, args, err := builder.ToSQL(s.CondDeleted(s.RefTable.DeletedColumn()))
	assert.NoError(t, err)
	assert.Equal(t, "`deleted`=? OR `deleted` IS NULL", sql)
	assert.Equal(t, []any{0}, args)

	s = newTypedStatement(t, schemas.ORACLE)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(softNotNull{})))
	sql, args, err = builder.ToSQL(s.CondDeleted(s.RefTable.DeletedColumn()))
	assert.NoError(t, err)
	assert.Contains(t, sql, `"deleted" = TO_TIMESTAMP(?, 'YYYY-MM-DD HH24:MI:SS')`)
	assert.Equal(t, []any{"0001-01-01 00:00:00"}, args)

	s = newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(softTime{})))
	sql, _, err = builder.ToSQL(s.CondDeleted(s.RefTable.DeletedColumn()))
	assert.NoError(t, err)
	assert.Equal(t, "`deleted`=? OR `deleted` IS NULL", sql)

	s = newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(softNotNull{})))
	sql, _, err = builder.ToSQL(s.CondDeleted(s.RefTable.DeletedColumn()))
	assert.NoError(t, err)
	assert.Equal(t, "`deleted`=?", sql)

	s = newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(softNullable{})))
	sql, _, err = builder.ToSQL(s.CondDeleted(s.RefTable.DeletedColumn()))
	assert.NoError(t, err)
	assert.Contains(t, sql, "`deleted`=?")
	assert.Contains(t, sql, "`deleted` IS NULL")

	s = newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(softStamp{})))
	s.defaultTimeZone = time.UTC
	_, args, err = builder.ToSQL(s.CondDeleted(s.RefTable.DeletedColumn()))
	assert.NoError(t, err)
	assert.Equal(t, []any{"1970-01-01 00:00:00"}, args)

	// with joins the column is prefixed by the table name or alias
	s = newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(softNumeric{})))
	s.Join("LEFT", "o", "o.id=soft_numeric.id")
	sql, _, err = builder.ToSQL(s.CondDeleted(s.RefTable.DeletedColumn()))
	assert.NoError(t, err)
	assert.Equal(t, "`soft_numeric`.`deleted`=? OR `soft_numeric`.`deleted` IS NULL", sql)

	s.Alias("a")
	sql, _, err = builder.ToSQL(s.CondDeleted(s.RefTable.DeletedColumn()))
	assert.NoError(t, err)
	assert.Equal(t, "`a`.`deleted`=? OR `a`.`deleted` IS NULL", sql)
}

func TestSoftDeleteAddedToQueries(t *testing.T) {
	type softDel struct {
		ID      int64     `xorm:"pk"`
		Deleted time.Time `xorm:"deleted"`
	}
	s := newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(softDel{})))
	sql, args, err := s.GenGetSQL(nil)
	assert.NoError(t, err)
	assert.Contains(t, sql, "WHERE (`deleted`=? OR `deleted` IS NULL)")
	assert.Len(t, args, 1)

	s = newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(softDel{})))
	s.SetUnscoped()
	sql, args, err = s.GenGetSQL(nil)
	assert.NoError(t, err)
	assert.NotContains(t, sql, "WHERE")
	assert.Empty(t, args)
}

func TestWriteInsertMultiple(t *testing.T) {
	cols := []string{"a", "b"}
	places := []string{"?,?", "?,?"}

	s := newTypedStatement(t, schemas.MYSQL)
	w := builder.NewWriter()
	assert.NoError(t, s.WriteInsertMultiple(w, "tbl", cols, places))
	assert.Equal(t, "INSERT INTO `tbl` (`a`,`b`) VALUES (?,?),(?,?)", w.String())

	s = newTypedStatement(t, schemas.ORACLE)
	w = builder.NewWriter()
	assert.NoError(t, s.WriteInsertMultiple(w, "tbl", cols, []string{"?,?", "?,?"}))
	assert.Equal(t, `INSERT ALL INTO "tbl" ("a","b") VALUES (?,?) INTO "tbl" ("a","b") VALUES (?,?) SELECT 1 FROM DUAL`, w.String())

	w = builder.NewWriter()
	assert.NoError(t, s.WriteInsertMultiple(w, "tbl", cols, []string{"SEQ_TBL.nextval, ?", "SEQ_TBL.nextval, ?"}))
	assert.Equal(t, `INSERT ALL WHEN rn = 1 THEN INTO "tbl" ("a","b") VALUES (SEQ_TBL.nextval, ?) WHEN rn = 2 THEN INTO "tbl" ("a","b") VALUES (SEQ_TBL.nextval, ?) SELECT LEVEL rn FROM DUAL CONNECT BY LEVEL <= 2`, w.String())

	sql, args, err := s.GenInsertMultipleMapSQL(cols, [][]any{{"1", "a"}, {"2", "b"}})
	assert.NoError(t, err)
	assert.Equal(t, `INSERT INTO "TestTable" ("a","b") SELECT ?,? FROM DUAL UNION ALL SELECT ?,? FROM DUAL`, sql)
	assert.Equal(t, []any{"1", "a", "2", "b"}, args)
}

func TestGenInsertMapSQLExpr(t *testing.T) {
	s := newTypedStatement(t, schemas.POSTGRES)
	s.SetExpr("Code1", "now()")
	sql, args, err := s.GenInsertMapSQL([]string{"Caption"}, []any{"a"})
	assert.NoError(t, err)
	assert.Contains(t, sql, "now()")
	assert.Equal(t, []any{"a"}, args)

	s = newTypedStatement(t, schemas.MYSQL)
	s.SetExpr("Code1", "now()")
	sql, args, err = s.GenInsertMultipleMapSQL([]string{"Caption"}, [][]any{{"a"}, {"b"}})
	assert.NoError(t, err)
	assert.Contains(t, sql, "now()")
	assert.Equal(t, []any{"a", "b"}, args)
}

func TestBuildCondsUnscoped(t *testing.T) {
	type softDel struct {
		ID      int64     `xorm:"pk"`
		Name    string    `xorm:"name"`
		Deleted time.Time `xorm:"deleted"`
	}
	s := newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(softDel{})))
	cond, err := s.BuildCondsUnscoped(s.RefTable, softDel{Name: "n"}, true, true, false, true, false)
	assert.NoError(t, err)
	sql, args, err := builder.ToSQL(cond)
	assert.NoError(t, err)
	assert.Equal(t, "`name`=?", sql)
	assert.Equal(t, []any{"n"}, args)
}

func TestUpdateWithVersion(t *testing.T) {
	type versioned struct {
		ID      int64  `xorm:"pk"`
		Name    string `xorm:"name"`
		Version int    `xorm:"version"`
	}
	s := newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(versioned{})))
	s.CheckVersion = true
	w := builder.NewWriter()
	assert.NoError(t, s.writeVersionIncrSet(w, reflect.ValueOf(versioned{Version: 2}), true))
	assert.Equal(t, ", `version` = `version` + 1", w.String())

	w = builder.NewWriter()
	assert.NoError(t, s.writeVersionIncrSet(w, reflect.ValueOf(versioned{Version: 2}), false))
	assert.Equal(t, "`version` = `version` + 1", w.String())

	// not a struct: nothing is written
	w = builder.NewWriter()
	assert.NoError(t, s.writeVersionIncrSet(w, reflect.ValueOf(map[string]any{}), false))
	assert.Equal(t, "", w.String())

	// version check disabled
	s.CheckVersion = false
	w = builder.NewWriter()
	assert.NoError(t, s.writeVersionIncrSet(w, reflect.ValueOf(versioned{}), false))
	assert.Equal(t, "", w.String())
}

func TestCondNotDeleted(t *testing.T) {
	type soft struct {
		ID      int64 `xorm:"pk"`
		Deleted int64 `xorm:"deleted"`
	}
	type plain struct {
		ID int64 `xorm:"pk"`
	}

	s := newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(soft{})))
	cond := s.CondNotDeleted(s.RefTable)
	assert.NotNil(t, cond)
	sql, _, err := builder.ToSQL(cond)
	assert.NoError(t, err)
	assert.Equal(t, "`deleted`=? OR `deleted` IS NULL", sql)

	// nil table or no "deleted" column: nothing to add
	assert.Nil(t, s.CondNotDeleted(nil))
	p := newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, p.SetRefValue(reflect.ValueOf(plain{})))
	assert.Nil(t, p.CondNotDeleted(p.RefTable))

	// unscoped disables it
	s.SetUnscoped()
	assert.Nil(t, s.CondNotDeleted(s.RefTable))
}
