// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package statements

import (
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"xorm.io/builder"
	"xorm.io/xorm/schemas"
)

type autoBean struct {
	ID   int64  `xorm:"id pk autoincr"`
	Name string `xorm:"name"`
}

func newAutoStatement(t *testing.T, db schemas.DBType) *Statement {
	t.Helper()
	s := newTypedStatement(t, db)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(autoBean{})))
	return s
}

func TestGenInsertSQLDefaultValuesPerDialect(t *testing.T) {
	tests := []struct {
		db  schemas.DBType
		sql string
	}{
		{schemas.MYSQL, "INSERT INTO `auto_bean` VALUES ()"},
		{schemas.SQLITE, "INSERT INTO `auto_bean` DEFAULT VALUES"},
		{schemas.POSTGRES, `INSERT INTO "auto_bean" DEFAULT VALUES RETURNING "id"`},
		{schemas.MSSQL, "INSERT INTO [auto_bean] OUTPUT Inserted.[id] DEFAULT VALUES"},
	}
	for _, tt := range tests {
		t.Run(string(tt.db), func(t *testing.T) {
			sql, args, err := newAutoStatement(t, tt.db).GenInsertSQL(nil, nil)
			assert.NoError(t, err)
			assert.Equal(t, tt.sql, sql)
			assert.Empty(t, args)
		})
	}
}

func TestGenInsertSQLReturningAndOutput(t *testing.T) {
	sql, args, err := newAutoStatement(t, schemas.POSTGRES).GenInsertSQL([]string{"name"}, []any{"n"})
	assert.NoError(t, err)
	assert.Equal(t, `INSERT INTO "auto_bean" ("name") VALUES (?) RETURNING "id"`, sql)
	assert.Equal(t, []any{"n"}, args)

	sql, _, err = newAutoStatement(t, schemas.MSSQL).GenInsertSQL([]string{"name"}, []any{"n"})
	assert.NoError(t, err)
	assert.Equal(t, "INSERT INTO [auto_bean] ([name]) OUTPUT Inserted.[id] VALUES (?)", sql)
}

func TestGenInsertSQLOracleSeqVariants(t *testing.T) {
	// the auto increment column is filled from a sequence when it is not given
	sql, args, err := newAutoStatement(t, schemas.ORACLE).GenInsertSQL([]string{"name"}, []any{"n"})
	assert.NoError(t, err)
	assert.Equal(t, `INSERT INTO "auto_bean" ("name","id") VALUES (?,SEQ_AUTO_BEAN.nextval)`, sql)
	assert.Equal(t, []any{"n"}, args)

	// given explicitly: no sequence
	sql, _, err = newAutoStatement(t, schemas.ORACLE).GenInsertSQL([]string{"id", "name"}, []any{1, "n"})
	assert.NoError(t, err)
	assert.Equal(t, `INSERT INTO "auto_bean" ("id","name") VALUES (?,?)`, sql)

	// no columns at all
	sql, _, err = newAutoStatement(t, schemas.ORACLE).GenInsertSQL(nil, nil)
	assert.NoError(t, err)
	assert.Equal(t, `INSERT INTO "auto_bean" ("id") VALUES (SEQ_AUTO_BEAN.nextval)`, sql)

	// insert ... select with a sequence and expressions
	s := newAutoStatement(t, schemas.ORACLE)
	s.Where("name=?", "x").SetExpr("name", "'e'")
	sql, args, err = s.GenInsertSQL([]string{"name"}, []any{"n"})
	assert.NoError(t, err)
	assert.Contains(t, sql, "SELECT ?,'e' FROM")
	assert.Equal(t, []any{"n", "x"}, args)
}

func TestGenInsertSQLSelectWithExpr(t *testing.T) {
	s := newAutoStatement(t, schemas.MYSQL)
	s.Where("name=?", "x").SetExpr("name", "UPPER(name)")
	sql, args, err := s.GenInsertSQL([]string{"id"}, []any{3})
	assert.NoError(t, err)
	assert.Equal(t, "INSERT INTO `auto_bean` (`id`,`name`) SELECT ?,UPPER(name) FROM `auto_bean` WHERE (name=?)", sql)
	assert.Equal(t, []any{3, "x"}, args)
}

func TestOrderByValidation(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	s.OrderBy("")
	assert.Error(t, s.LastError)

	s = newTypedStatement(t, schemas.MYSQL)
	s.OrderBy(nil)
	assert.Error(t, s.LastError)

	s = newTypedStatement(t, schemas.MYSQL)
	s.OrderBy(123)
	assert.Error(t, s.LastError)

	s = newTypedStatement(t, schemas.MYSQL)
	s.OrderBy(builder.Expr(""))
	assert.Error(t, s.LastError)

	s = newTypedStatement(t, schemas.MYSQL)
	s.Asc()
	assert.ErrorIs(t, s.LastError, ErrNoColumnName)
	s = newTypedStatement(t, schemas.MYSQL)
	s.Desc()
	assert.ErrorIs(t, s.LastError, ErrNoColumnName)

	s = newTypedStatement(t, schemas.MYSQL)
	s.Asc("")
	assert.Error(t, s.LastError)
	s = newTypedStatement(t, schemas.MYSQL)
	s.Desc("")
	assert.Error(t, s.LastError)

	// unsupported order type is rejected when writing
	s = newTypedStatement(t, schemas.MYSQL)
	s.orderBy = append(s.orderBy, orderBy{orderStr: 5})
	assert.ErrorIs(t, s.writeOrderBys(builder.NewWriter()), ErrUnSupportedSQLType)

	s.ResetOrderBy()
	assert.False(t, s.HasOrderBy())
}

func TestWriteAliasAndTableName(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	s.Alias("t")
	w := builder.NewWriter()
	assert.NoError(t, s.writeAlias(w))
	assert.Equal(t, " AS `t`", w.String())

	s = newTypedStatement(t, schemas.ORACLE)
	s.Alias("t")
	w = builder.NewWriter()
	assert.NoError(t, s.writeAlias(w))
	assert.Equal(t, ` "t"`, w.String())

	s = newTypedStatement(t, schemas.MYSQL)
	w = builder.NewWriter()
	assert.NoError(t, s.writeAlias(w))
	assert.Equal(t, "", w.String())

	// mssql cross database names are written as is
	s = newTypedStatement(t, schemas.MSSQL)
	s.tableName = "db1..tbl"
	w = builder.NewWriter()
	assert.NoError(t, s.writeTableName(w))
	assert.Equal(t, "db1..tbl", w.String())

	// alternative table name wins
	s = newTypedStatement(t, schemas.MYSQL)
	s.AltTableName = "other"
	assert.Equal(t, "other", s.TableName())
}

func TestSetTable(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.SetTable("my_table"))
	assert.Equal(t, "my_table", s.TableName())

	s = newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.SetTable(&autoBean{}))
	assert.Equal(t, "auto_bean", s.TableName())
	assert.Equal(t, "auto_bean", s.RefTable.Name)
}

type toDBArg struct{ v string }

func (a toDBArg) ToDB() ([]byte, error) { return []byte(a.v), nil }
func (a toDBArg) FromDB([]byte) error   { return nil }

type nilToDBArg struct{}

func (nilToDBArg) ToDB() ([]byte, error) { return nil, nil }
func (nilToDBArg) FromDB([]byte) error   { return nil }

func TestOracleConversionArgs(t *testing.T) {
	s := newTypedStatement(t, schemas.ORACLE)
	_, args, err := s.ConvertSQLOrArgs("select ?,? from dual", toDBArg{"data"}, nilToDBArg{})
	assert.NoError(t, err)
	assert.Equal(t, []any{"data", nil}, args)
}

func TestDamengConversionArgs(t *testing.T) {
	s := newTypedStatement(t, schemas.DAMENG)
	_, args, err := s.ConvertSQLOrArgs("select ?,?,?,?,?,?", toDBArg{"data"}, toDBArg{"64617461"},
		toDBArg{"a\x00b"}, toDBArg{"\xff"}, []byte("data"), nilToDBArg{})
	assert.NoError(t, err)
	assert.Equal(t, []any{"data", "64617461", []byte("a\x00b"), []byte{255}, []byte("data"), nil}, args)
}

func TestConvertSQLOrArgsArgKinds(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	s.defaultTimeZone = time.UTC
	ts := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	type myTime time.Time
	var nilTime *time.Time
	mt := myTime(ts)

	_, args, err := s.ConvertSQLOrArgs("select ?", &ts, nilTime, mt, &mt, toDBArg{"x"}, nilToDBArg{}, nil, 5)
	assert.NoError(t, err)
	assert.Equal(t, []any{
		"2024-01-02 03:04:05", nil, "2024-01-02 03:04:05", "2024-01-02 03:04:05",
		[]byte("x"), nil, nil, 5,
	}, args)

	// mssql converts bytes into strings
	s = newTypedStatement(t, schemas.MSSQL)
	_, args, err = s.ConvertSQLOrArgs("select ?", toDBArg{"x"})
	assert.NoError(t, err)
	assert.Equal(t, []any{"x"}, args)

	// a builder value
	sql, args, err := s.ConvertSQLOrArgs(*builder.Select("id").From("t").Where(builder.Eq{"a": 1}))
	assert.NoError(t, err)
	assert.Equal(t, "SELECT id FROM t WHERE a=?", sql)
	assert.Equal(t, []any{1}, args)

	// quotes in the sql are replaced for the dialect
	sql, _, err = s.ConvertSQLOrArgs("select `a` from `b`")
	assert.NoError(t, err)
	assert.Equal(t, "select [a] from [b]", sql)
}
