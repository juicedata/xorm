// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package statements

import (
	"database/sql"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"xorm.io/builder"
	"xorm.io/xorm/schemas"
)

func legacyStatement(t *testing.T, db schemas.DBType) *Statement {
	t.Helper()
	s := newTypedStatement(t, db)
	s.dialect.SetParams(map[string]string{"USE_LEGACY_LIMIT_OFFSET": "true"})
	return s
}

func TestMssqlLegacyPagination(t *testing.T) {
	s := legacyStatement(t, schemas.MSSQL)
	s.Where("Code1=?", "x").OrderBy("ID").Limit(5, 10)
	sql, args, err := s.GenQuerySQL()
	assert.NoError(t, err)
	assert.Contains(t, sql, "SELECT TOP 5")
	assert.Contains(t, sql, "WHERE (Code1=?) AND (ID NOT IN (SELECT TOP 10 ID FROM [TestTable] WHERE (Code1=?) ORDER BY ID))")
	assert.Equal(t, []any{"x", "x"}, args)

	// no where clause: WHERE is used instead of AND
	s = legacyStatement(t, schemas.MSSQL)
	s.Limit(5, 10)
	sql, _, err = s.GenQuerySQL()
	assert.NoError(t, err)
	assert.Contains(t, sql, "WHERE (ID NOT IN (SELECT TOP 10 ID FROM [TestTable]))")

	// start == 0 adds no sub query
	s = legacyStatement(t, schemas.MSSQL)
	s.Limit(5)
	sql, _, err = s.GenQuerySQL()
	assert.NoError(t, err)
	assert.NotContains(t, sql, "NOT IN")

	// join qualifies the column with the table name or alias
	s = legacyStatement(t, schemas.MSSQL)
	s.Join("LEFT", "o", "o.id=TestTable.ID").Limit(5, 10)
	sql, _, err = s.GenQuerySQL()
	assert.NoError(t, err)
	assert.Contains(t, sql, "TestTable.ID NOT IN (SELECT TOP 10 TestTable.ID")

	s = legacyStatement(t, schemas.MSSQL)
	s.Join("LEFT", "o", "o.id=a.ID").Alias("a").Limit(5, 10)
	sql, _, err = s.GenQuerySQL()
	assert.NoError(t, err)
	assert.Contains(t, sql, "a.ID NOT IN (SELECT TOP 10 a.ID")

	// no reference table
	s = legacyStatement(t, schemas.MSSQL)
	s.RefTable = nil
	s.Start = 3
	assert.Error(t, s.writeMssqlPaginationCond(builder.NewWriter()))

	// table without primary key falls back to a single column index, then first column
	type noPK struct {
		A string `xorm:"a index"`
		B string `xorm:"b"`
	}
	s = legacyStatement(t, schemas.MSSQL)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(noPK{})))
	s.Start = 3
	w := builder.NewWriter()
	assert.NoError(t, s.writeMssqlPaginationCond(w))
	assert.Contains(t, w.String(), "NOT IN (SELECT TOP 3 ")

	type noPKNoIdx struct {
		A string `xorm:"a"`
		B string `xorm:"b"`
	}
	s = legacyStatement(t, schemas.MSSQL)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(noPKNoIdx{})))
	s.Start = 3
	w = builder.NewWriter()
	assert.NoError(t, s.writeMssqlPaginationCond(w))
	assert.Contains(t, w.String(), "a NOT IN (SELECT TOP 3 a FROM")
}

func TestOracleLegacySelect(t *testing.T) {
	s := legacyStatement(t, schemas.ORACLE)
	s.Where("Code1=?", "x").Limit(5, 10)
	sql, args, err := s.GenQuerySQL()
	assert.NoError(t, err)
	assert.Contains(t, sql, "ROWNUM <= 15")
	assert.Contains(t, sql, "RN > 10")
	assert.Contains(t, sql, "(Code1=?)")
	assert.Equal(t, []any{"x"}, args)

	// no limit: plain select
	s = legacyStatement(t, schemas.ORACLE)
	sql, _, err = s.GenQuerySQL()
	assert.NoError(t, err)
	assert.NotContains(t, sql, "ROWNUM")

	// star select is aliased
	s = legacyStatement(t, schemas.ORACLE)
	s.Limit(2)
	w := builder.NewWriter()
	assert.NoError(t, s.writeOracleLegacySelect(w, "*"))
	assert.Contains(t, w.String(), "at.*,ROWNUM RN")
}

func TestWriteWhereOrAnd(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	w := builder.NewWriter()
	assert.NoError(t, s.writeWhereOrAnd(w, true))
	assert.Equal(t, " AND ", w.String())
	w = builder.NewWriter()
	assert.NoError(t, s.writeWhereOrAnd(w, false))
	assert.Equal(t, " WHERE ", w.String())
}

type condStr string

type condJSON struct{ A int }

type condBean struct {
	ID       int64          `xorm:"pk"`
	Flag     bool           `xorm:"flag"`
	Name     string         `xorm:"name"`
	MyName   condStr        `xorm:"my_name"`
	Int      int            `xorm:"i"`
	Uint     uint           `xorm:"u"`
	Float    float64        `xorm:"f"`
	When     time.Time      `xorm:"when"`
	PtrInt   *int           `xorm:"pi"`
	NullStr  sql.NullString `xorm:"ns"`
	NullInt  sql.NullInt64  `xorm:"ni"`
	Tags     []string       `xorm:"text tags"`
	Raw      []byte         `xorm:"blob raw"`
	Obj      condJSON       `xorm:"json obj"`
	ObjBlob  condJSON       `xorm:"blob json obj_blob"`
	Arr      [2]int         `xorm:"arr"`
	Meta     map[string]int `xorm:"text meta"`
	MetaNone map[string]int `xorm:"meta_none"`
}

func condFor(t *testing.T, bean any, opts ...func(*Statement)) (string, []any) {
	t.Helper()
	s := newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(bean).Elem()))
	for _, o := range opts {
		o(s)
	}
	assert.NoError(t, s.MergeConds(bean))
	q, args, err := builder.ToSQL(s.cond)
	assert.NoError(t, err)
	return q, args
}

func TestAsDBCondKinds(t *testing.T) {
	zero := &condBean{}
	q, args := condFor(t, zero)
	assert.Equal(t, "", q)
	assert.Empty(t, args)

	q, args = condFor(t, &condBean{Name: "n", MyName: "m", Int: 1, Uint: 2, Float: 1.5})
	assert.Equal(t, "`name`=? AND `my_name`=? AND `i`=? AND `u`=? AND `f`=?", q)
	assert.Equal(t, []any{"n", "m", 1, uint(2), 1.5}, args)
	assert.IsType(t, "", args[1])

	// bool is only used when UseBool / allUseBool is requested
	q, _ = condFor(t, &condBean{Flag: true})
	assert.Equal(t, "", q)
	q, args = condFor(t, &condBean{Flag: true}, func(s *Statement) { s.UseBool("Flag") })
	assert.Contains(t, q, "`flag`=?")
	assert.Equal(t, true, args[0])

	// pointer: nil pointers are skipped unless required, non-nil are dereferenced
	v := 7
	q, args = condFor(t, &condBean{PtrInt: &v})
	assert.Equal(t, "`pi`=?", q)
	assert.Equal(t, []any{7}, args)

	// time
	ts := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	q, args = condFor(t, &condBean{When: ts})
	assert.Equal(t, "`when`=?", q)
	assert.Len(t, args, 1)

	// driver.Valuer
	q, args = condFor(t, &condBean{NullStr: sql.NullString{String: "s", Valid: true}})
	assert.Equal(t, "`ns`=?", q)
	assert.Equal(t, []any{"s"}, args)
	q, _ = condFor(t, &condBean{NullStr: sql.NullString{}})
	assert.Equal(t, "", q)
	q, args = condFor(t, &condBean{NullInt: sql.NullInt64{Int64: 3, Valid: true}})
	assert.Equal(t, "`ni`=?", q)
	assert.Equal(t, []any{int64(3)}, args)

	// slice / map columns are marshalled as JSON when the column is text or blob
	q, args = condFor(t, &condBean{Tags: []string{"a"}})
	assert.Equal(t, "`tags`=?", q)
	assert.Equal(t, []any{`["a"]`}, args)
	q, args = condFor(t, &condBean{Raw: []byte("xyz")})
	assert.Equal(t, "`raw`=?", q)
	assert.Equal(t, []any{[]byte("xyz")}, args)
	q, args = condFor(t, &condBean{Meta: map[string]int{"k": 1}})
	assert.Equal(t, "`meta`=?", q)
	assert.Equal(t, []any{`{"k":1}`}, args)
	// empty and non-text slices/maps are ignored
	q, _ = condFor(t, &condBean{Tags: []string{}})
	assert.Equal(t, "", q)

	// arrays are ignored
	q, _ = condFor(t, &condBean{Arr: [2]int{1, 2}})
	assert.Equal(t, "", q)
}

func TestAsDBCondRequiredAndTable(t *testing.T) {
	// MustCols forces zero values into the condition
	q, args := condFor(t, &condBean{}, func(s *Statement) { s.MustCols("name", "i", "f", "u") })
	assert.Contains(t, q, "`name`=?")
	assert.Contains(t, q, "`i`=?")
	assert.Equal(t, 4, len(args))

	// struct value referring to another table uses its primary key
	type owner struct {
		ID int64 `xorm:"pk"`
	}
	type child struct {
		ID    int64 `xorm:"pk"`
		Owner owner `xorm:"owner"`
	}
	q, args = condFor(t, &child{Owner: owner{ID: 9}})
	assert.Equal(t, "`owner`=?", q)
	assert.Equal(t, []any{int64(9)}, args)
	q, _ = condFor(t, &child{})
	assert.Equal(t, "", q)

	// composite pk struct is unsupported
	type compOwner struct {
		A int64 `xorm:"pk"`
		B int64 `xorm:"pk"`
	}
	type compChild struct {
		ID    int64     `xorm:"pk"`
		Owner compOwner `xorm:"owner"`
	}
	s := newTypedStatement(t, schemas.MYSQL)
	bean := &compChild{Owner: compOwner{A: 1, B: 2}}
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(bean).Elem()))
	assert.Error(t, s.MergeConds(bean))
}

func TestBuildCondsVariants(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	cond, err := s.BuildConds(s.RefTable, TestType{Caption: "c", Code1: "d"}, true, true, false, true, false)
	assert.NoError(t, err)
	q, args, err := builder.ToSQL(cond)
	assert.NoError(t, err)
	assert.Equal(t, "`Caption`=? AND `Code1`=?", q)
	assert.Equal(t, []any{"c", "d"}, args)
}

func TestValue2InterfaceKinds(t *testing.T) {
	s := newTypedStatement(t, schemas.SQLITE)
	type vt struct {
		ID    int64          `xorm:"pk"`
		Name  *string        `xorm:"name"`
		When  time.Time      `xorm:"datetime when"`
		Date  time.Time      `xorm:"date d"`
		Stamp time.Time      `xorm:"timestamp ts"`
		Tags  []string       `xorm:"text tags"`
		Raw   []byte         `xorm:"blob raw"`
		Obj   condJSON       `xorm:"json obj"`
		Null  sql.NullString `xorm:"ns"`
	}
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(vt{})))
	tbl := s.RefTable
	s.defaultTimeZone = time.UTC

	name := "n"
	v, err := s.Value2Interface(tbl.GetColumn("name"), reflect.ValueOf(&name))
	assert.NoError(t, err)
	assert.Equal(t, "n", v)

	var nilName *string
	v, err = s.Value2Interface(tbl.GetColumn("name"), reflect.ValueOf(nilName))
	assert.NoError(t, err)
	assert.Nil(t, v)

	ts := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	v, err = s.Value2Interface(tbl.GetColumn("when"), reflect.ValueOf(ts))
	assert.NoError(t, err)
	assert.Contains(t, []any{"2024-01-02 03:04:05"}, timeStr(v))
	v, err = s.Value2Interface(tbl.GetColumn("d"), reflect.ValueOf(ts))
	assert.NoError(t, err)
	assert.Contains(t, []any{"2024-01-02"}, timeStr(v))

	v, err = s.Value2Interface(tbl.GetColumn("tags"), reflect.ValueOf([]string{"a"}))
	assert.NoError(t, err)
	assert.Equal(t, `["a"]`, v)

	v, err = s.Value2Interface(tbl.GetColumn("raw"), reflect.ValueOf([]byte("zz")))
	assert.NoError(t, err)
	assert.Equal(t, []byte("zz"), v)

	v, err = s.Value2Interface(tbl.GetColumn("obj"), reflect.ValueOf(condJSON{A: 3}))
	assert.NoError(t, err)
	assert.Equal(t, `{"A":3}`, v)

	v, err = s.Value2Interface(tbl.GetColumn("ns"), reflect.ValueOf(sql.NullString{String: "q", Valid: true}))
	assert.NoError(t, err)
	assert.Equal(t, "q", v)
}

// timeStr returns the string form of a formatted time value.
func timeStr(v any) any {
	if d, ok := v.(*DateTimeString); ok {
		return d.Str
	}
	return v
}
