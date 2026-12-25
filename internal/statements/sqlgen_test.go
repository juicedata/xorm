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
	"xorm.io/xorm/dialects"
	"xorm.io/xorm/schemas"
)

// newTypedStatement creates a statement bound to TestType for the given dialect.
func newTypedStatement(t *testing.T, db schemas.DBType) *Statement {
	t.Helper()
	d := dialects.QueryDialect(db)
	assert.NotNil(t, d)
	assert.NoError(t, d.Init(&dialects.URI{DBType: db, DBName: "test"}))
	s := NewStatement(d, tagParser, time.Local)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(TestType{})))
	return s
}

func fakeNow(*schemas.Column) (any, time.Time, error) {
	return "NOW", time.Time{}, nil
}

func TestGenQuerySQLAcrossDialects(t *testing.T) {
	const cols = "`ID`, `IsDeleted`, `Caption`, `Code1`, `Code2`, `Code3`, `ParentID`, `Latitude`, `Longitude`"
	tests := []struct {
		db  schemas.DBType
		sql string
	}{
		{schemas.SQLITE, "SELECT " + cols + " FROM `TestTable` WHERE (ID > ?) ORDER BY ID LIMIT 10 OFFSET 5"},
		{schemas.MYSQL, "SELECT " + cols + " FROM `TestTable` WHERE (ID > ?) ORDER BY ID LIMIT 10 OFFSET 5"},
		{schemas.POSTGRES, `SELECT "ID", "IsDeleted", "Caption", "Code1", "Code2", "Code3", "ParentID", "Latitude", "Longitude" FROM "TestTable" WHERE (ID > ?) ORDER BY ID LIMIT 10 OFFSET 5`},
		{schemas.MSSQL, "SELECT [ID], [IsDeleted], [Caption], [Code1], [Code2], [Code3], [ParentID], [Latitude], [Longitude] FROM [TestTable] WHERE (ID > ?) ORDER BY ID OFFSET 5 ROWS FETCH NEXT 10 ROWS ONLY"},
		{schemas.ORACLE, `SELECT "ID", "IsDeleted", "Caption", "Code1", "Code2", "Code3", "ParentID", "Latitude", "Longitude" FROM "TestTable" WHERE (ID > ?) ORDER BY ID OFFSET 5 ROWS FETCH NEXT 10 ROWS ONLY`},
	}
	for _, tt := range tests {
		t.Run(string(tt.db), func(t *testing.T) {
			s := newTypedStatement(t, tt.db)
			s.Where("ID > ?", 1).OrderBy("ID").Limit(10, 5)
			sql, args, err := s.GenQuerySQL()
			assert.NoError(t, err)
			assert.Equal(t, tt.sql, sql)
			assert.Equal(t, []any{1}, args)
		})
	}
}

func TestGenQuerySQLRawAndErrors(t *testing.T) {
	s := newTypedStatement(t, schemas.SQLITE)
	sql, args, err := s.GenQuerySQL("select 1 where a=?", 3)
	assert.NoError(t, err)
	assert.Equal(t, "select 1 where a=?", sql)
	assert.Equal(t, []any{3}, args)

	s = newTypedStatement(t, schemas.SQLITE)
	s.SQL("select * from x where id=?", 7)
	sql, args, err = s.GenQuerySQL()
	assert.NoError(t, err)
	assert.Equal(t, "select * from x where id=?", sql)
	assert.Equal(t, []any{7}, args)

	s = newTypedStatement(t, schemas.SQLITE)
	s.tableName = ""
	s.RefTable = nil
	_, _, err = s.GenQuerySQL()
	assert.ErrorIs(t, err, ErrTableNotFound)
	_, _, err = s.GenFindSQL(nil)
	assert.ErrorIs(t, err, ErrTableNotFound)
}

func TestGenSumSQL(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	sql, args, err := s.Where("ID>?", 1).GenSumSQL(&TestType{}, "Latitude", "sum(Longitude) as x")
	assert.NoError(t, err)
	assert.Equal(t, "SELECT COALESCE(sum(`Latitude`),0), COALESCE(sum(sum(Longitude) as x),0) FROM `TestTable` WHERE (ID>?)", sql)
	assert.Equal(t, []any{1}, args)

	s = newTypedStatement(t, schemas.MYSQL)
	s.SQL("raw sum")
	sql, _, err = s.GenSumSQL(&TestType{}, "Latitude")
	assert.NoError(t, err)
	assert.Equal(t, "raw sum", sql)
}

func TestGenCountSQL(t *testing.T) {
	s := newTypedStatement(t, schemas.POSTGRES)
	sql, args, err := s.Where("ID>?", 1).GenCountSQL()
	assert.NoError(t, err)
	assert.Equal(t, `SELECT count(*) FROM "TestTable" WHERE (ID>?)`, sql)
	assert.Equal(t, []any{1}, args)

	// with a bean, conditions are merged from the bean
	s = newTypedStatement(t, schemas.POSTGRES)
	sql, args, err = s.GenCountSQL(&TestType{Caption: "c"})
	assert.NoError(t, err)
	assert.Contains(t, sql, `SELECT count(*) FROM "TestTable" WHERE`)
	assert.Equal(t, []any{"c"}, args)

	// group by wraps in a sub query
	s = newTypedStatement(t, schemas.MYSQL)
	sql, _, err = s.GroupBy("Code1").GenCountSQL()
	assert.NoError(t, err)
	assert.Equal(t, "SELECT count(*) FROM (SELECT 1 AS `xorm_group` FROM `TestTable` GROUP BY Code1) sub", sql)

	s = newTypedStatement(t, schemas.MYSQL)
	sql, _, err = s.GroupBy("a.id, b.id").Having("count(*) > 1").GenCountSQL()
	assert.NoError(t, err)
	assert.Equal(t, "SELECT count(*) FROM (SELECT 1 AS `xorm_group` FROM `TestTable` GROUP BY a.id, b.id HAVING count(*) > 1) sub", sql)

	// Named counts need the original column, and DISTINCT must not collapse all groups.
	s = newTypedStatement(t, schemas.MYSQL)
	sql, _, err = s.Cols("Code1").GroupBy("Code1").GenCountSQL()
	assert.NoError(t, err)
	assert.Contains(t, sql, "count(`Code1`) FROM (SELECT Code1 FROM")

	s = newTypedStatement(t, schemas.MYSQL)
	s.Distinct("*")
	sql, _, err = s.GroupBy("Code1").GenCountSQL()
	assert.NoError(t, err)
	assert.Contains(t, sql, "count(*) FROM (SELECT DISTINCT Code1 FROM")

	// distinct on a column
	s = newTypedStatement(t, schemas.MYSQL)
	s.Distinct("Code1")
	sql, _, err = s.GenCountSQL()
	assert.NoError(t, err)
	assert.Contains(t, sql, "count(DISTINCT `Code1`) FROM `TestTable`")

	// explicit select string
	s = newTypedStatement(t, schemas.MYSQL)
	s.Select("count(ID)")
	sql, _, err = s.GenCountSQL()
	assert.NoError(t, err)
	assert.Contains(t, sql, "count(ID)")

	s = newTypedStatement(t, schemas.MYSQL)
	s.SQL("raw count")
	sql, _, err = s.GenCountSQL()
	assert.NoError(t, err)
	assert.Equal(t, "raw count", sql)
}

func TestGenExistSQLAcrossDialects(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	sql, args, err := s.Where("ID>?", 1).GenExistSQL()
	assert.NoError(t, err)
	assert.Contains(t, sql, "FROM `TestTable` WHERE (ID>?) LIMIT 1")
	assert.Equal(t, []any{1}, args)

	s = newTypedStatement(t, schemas.MSSQL)
	sql, _, err = s.Where("ID>?", 1).GenExistSQL()
	assert.NoError(t, err)
	assert.Contains(t, sql, "OFFSET 0 ROWS FETCH NEXT 1 ROWS ONLY")

	s = newTypedStatement(t, schemas.SQLITE)
	sql, args, err = s.GenExistSQL(&TestType{Caption: "x"})
	assert.NoError(t, err)
	assert.Contains(t, sql, "LIMIT 1")
	assert.Equal(t, []any{"x"}, args)

	s = newTypedStatement(t, schemas.SQLITE)
	s.SQL("raw exist")
	sql, _, err = s.GenExistSQL()
	assert.NoError(t, err)
	assert.Equal(t, "raw exist", sql)
}

func TestGenFindSQL(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	s.Where("ID>?", 1).ForUpdate().Join("LEFT", "other", "other.id=TestTable.ID").
		GroupBy("Code1").Having("count(*)>1")
	sql, args, err := s.GenFindSQL(builder.Eq{"Code2": "x"})
	assert.NoError(t, err)
	assert.Equal(t, "SELECT `Code1` FROM `TestTable` LEFT JOIN `other` ON other.id=TestTable.ID WHERE (ID>?) AND Code2=? GROUP BY Code1 HAVING count(*)>1 FOR UPDATE", sql)
	assert.Equal(t, []any{1, "x"}, args)

	for _, db := range []schemas.DBType{schemas.POSTGRES, schemas.DAMENG, schemas.ORACLE} {
		s = newTypedStatement(t, db)
		sql, _, err = s.Select("*").ForUpdate().GenFindSQL(nil)
		assert.NoError(t, err, db)
		assert.Equal(t, `SELECT * FROM "TestTable" FOR UPDATE`, sql, db)
	}

	for _, db := range []schemas.DBType{schemas.SQLITE, schemas.MSSQL, schemas.GBASE8S} {
		s = newTypedStatement(t, db)
		s.ForUpdate()
		_, _, err = s.GenFindSQL(nil)
		assert.Error(t, err, db)
	}

	s = newTypedStatement(t, schemas.SQLITE)
	s.SQL("raw find")
	sql, _, err = s.GenFindSQL(nil)
	assert.NoError(t, err)
	assert.Equal(t, "raw find", sql)
}

func TestGenGetSQLDamengForUpdate(t *testing.T) {
	s := newTypedStatement(t, schemas.DAMENG)
	s.Select("*").Where("ID = ?", 5).ForUpdate()
	// Session.Get applies Limit(1) before generating the query.
	sql, args, err := s.Limit(1).GenGetSQL(&TestType{})
	assert.NoError(t, err)
	assert.Equal(t, `SELECT * FROM "TestTable" WHERE (ID = ?) LIMIT 1 FOR UPDATE`, sql)
	assert.Equal(t, []any{5}, args)
}

type customLockDialect struct{ dialects.Dialect }

func (customLockDialect) ForUpdateSQL() string { return "FOR UPDATE NOWAIT" }

func TestCustomForUpdateDialect(t *testing.T) {
	s := newTypedStatement(t, schemas.SQLITE)
	s.dialect = customLockDialect{s.dialect}
	sql, _, err := s.Select("*").ForUpdate().GenFindSQL(nil)
	assert.NoError(t, err)
	assert.Equal(t, "SELECT * FROM `TestTable` FOR UPDATE NOWAIT", sql)
}

func TestOracleForUpdate(t *testing.T) {
	for _, newStmt := range []func(*testing.T, schemas.DBType) *Statement{newTypedStatement, legacyStatement} {
		s := newStmt(t, schemas.ORACLE)
		s.Select("*").Where("ID = ?", 5).ForUpdate().Limit(1)
		sql, args, err := s.GenGetSQL(&TestType{})
		assert.NoError(t, err)
		assert.Equal(t, `SELECT * FROM "TestTable" WHERE ((ID = ?)) AND ROWNUM <= 1 FOR UPDATE`, sql)
		assert.Equal(t, []any{5}, args)

		s = newStmt(t, schemas.ORACLE)
		sql, _, err = s.Select("*").Limit(3).ForUpdate().GenFindSQL(nil)
		assert.NoError(t, err)
		assert.Equal(t, `SELECT * FROM "TestTable" WHERE ROWNUM <= 3 FOR UPDATE`, sql)

		s = newStmt(t, schemas.ORACLE)
		s.Select("*").Where("ID > ?", 1).OrderBy("ABS(ID - ?)", 7).Limit(2, 3).ForUpdate()
		sql, args, err = s.GenFindSQL(nil)
		assert.NoError(t, err)
		assert.Equal(t, `SELECT * FROM "TestTable" WHERE ROWID IN (SELECT rid FROM (SELECT rid, ROWNUM rn FROM `+
			`(SELECT ROWID rid FROM "TestTable" WHERE (ID > ?) ORDER BY ABS(ID - ?)) WHERE ROWNUM <= 5) `+
			`WHERE rn > 3) ORDER BY ABS(ID - ?) FOR UPDATE`, sql)
		assert.Equal(t, []any{1, 7, 7}, args)
	}

	s := newTypedStatement(t, schemas.ORACLE)
	s.Start = 2
	sql, _, err := s.Select("*").ForUpdate().GenFindSQL(nil)
	assert.NoError(t, err)
	assert.Contains(t, sql, "WHERE rn > 2) FOR UPDATE")
	assert.NotContains(t, sql, "ROWNUM <=")

	s = newTypedStatement(t, schemas.ORACLE)
	s.Join("INNER", "other", "other.id=TestTable.ID").OrderBy("ID").Limit(1).ForUpdate()
	_, _, err = s.GenFindSQL(nil)
	assert.ErrorContains(t, err, "single table")
}

func TestGenGetSQL(t *testing.T) {
	s := newTypedStatement(t, schemas.SQLITE)
	sql, args, err := s.ID(5).GenGetSQL(&TestType{})
	assert.NoError(t, err)
	assert.Equal(t, "SELECT `ID`, `IsDeleted`, `Caption`, `Code1`, `Code2`, `Code3`, `ParentID`, `Latitude`, `Longitude` FROM `TestTable` WHERE `ID`=?", sql)
	assert.Equal(t, []any{5}, args)

	s = newTypedStatement(t, schemas.SQLITE)
	s.Select("Caption")
	sql, args, err = s.GenGetSQL(&TestType{Code1: "c"})
	assert.NoError(t, err)
	assert.Equal(t, "SELECT Caption FROM `TestTable` WHERE `Code1`=?", sql)
	assert.Equal(t, []any{"c"}, args)

	// non struct bean: no ref bean is set, columns come from the ref table
	s = newTypedStatement(t, schemas.SQLITE)
	var name string
	sql, _, err = s.Cols("Caption").GenGetSQL(&name)
	assert.NoError(t, err)
	assert.Equal(t, "SELECT `Caption` FROM `TestTable`", sql)

	s = newTypedStatement(t, schemas.SQLITE)
	sql, _, err = s.Join("INNER", "o", "o.id=TestTable.ID").GenGetSQL(nil)
	assert.NoError(t, err)
	assert.Equal(t, "SELECT * FROM `TestTable` INNER JOIN `o` ON o.id=TestTable.ID", sql)
}

func TestWriteDelete(t *testing.T) {
	tests := []struct {
		db  schemas.DBType
		sql string
		err bool
	}{
		{schemas.SQLITE, "DELETE FROM `TestTable` WHERE (ID>?) AND rowid IN (SELECT rowid FROM `TestTable` ORDER BY ID LIMIT 2)", false},
		{schemas.MYSQL, "DELETE FROM `TestTable` WHERE (ID>?) ORDER BY ID LIMIT 2", false},
		{schemas.POSTGRES, `DELETE FROM "TestTable" WHERE (ID>?) AND ctid IN (SELECT ctid FROM "TestTable" ORDER BY ID LIMIT 2)`, false},
		{schemas.MSSQL, "", true},
	}
	for _, tt := range tests {
		t.Run(string(tt.db), func(t *testing.T) {
			s := newTypedStatement(t, tt.db)
			s.Where("ID>?", 1).OrderBy("ID").Limit(2)
			real, del := builder.NewWriter(), builder.NewWriter()
			err := s.WriteDelete(real, del, fakeNow)
			if tt.err {
				assert.ErrorIs(t, err, ErrNotImplemented)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.sql, real.String())
			assert.Equal(t, []any{1}, real.Args())
		})
	}

	// no where: sqlite uses WHERE for the order condition
	s := newTypedStatement(t, schemas.SQLITE)
	s.OrderBy("ID").Limit(1)
	real, del := builder.NewWriter(), builder.NewWriter()
	assert.NoError(t, s.WriteDelete(real, del, fakeNow))
	assert.Equal(t, "DELETE FROM `TestTable` WHERE rowid IN (SELECT rowid FROM `TestTable` ORDER BY ID LIMIT 1)", real.String())

	s = newTypedStatement(t, schemas.POSTGRES)
	s.OrderBy("ID").Limit(1)
	real, del = builder.NewWriter(), builder.NewWriter()
	assert.NoError(t, s.WriteDelete(real, del, fakeNow))
	assert.Equal(t, `DELETE FROM "TestTable" WHERE ctid IN (SELECT ctid FROM "TestTable" ORDER BY ID LIMIT 1)`, real.String())

	s = newTypedStatement(t, schemas.DAMENG)
	s.Where("ID>?", 1).OrderBy("ID").Limit(2)
	real, del = builder.NewWriter(), builder.NewWriter()
	assert.NoError(t, s.WriteDelete(real, del, fakeNow))
	assert.Equal(t, `DELETE FROM "TestTable" WHERE (ID>?) AND rowid IN (SELECT rowid FROM "TestTable" WHERE (ID>?) ORDER BY ID LIMIT 2)`, real.String())
	assert.Equal(t, []any{1, 1}, real.Args())

	// limit with start is unsupported
	s = newTypedStatement(t, schemas.MYSQL)
	s.Limit(2, 3)
	real, del = builder.NewWriter(), builder.NewWriter()
	assert.Error(t, s.WriteDelete(real, del, fakeNow))
}

func TestWriteDeleteSoft(t *testing.T) {
	type softDel struct {
		ID      int64     `xorm:"pk"`
		Name    string    `xorm:"name"`
		Deleted time.Time `xorm:"deleted"`
	}
	s := newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(softDel{})))
	s.Where("name=?", "a")
	real, del := builder.NewWriter(), builder.NewWriter()
	assert.NoError(t, s.WriteDelete(real, del, fakeNow))
	assert.Equal(t, "UPDATE `soft_del` SET `deleted` = ? WHERE (name=?)", real.String())
	assert.Equal(t, []any{"NOW", "a"}, real.Args())

	// unscoped really deletes
	s = newTypedStatement(t, schemas.MYSQL)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(softDel{})))
	s.SetUnscoped()
	assert.True(t, s.GetUnscoped())
	real, del = builder.NewWriter(), builder.NewWriter()
	assert.NoError(t, s.WriteDelete(real, del, fakeNow))
	assert.Equal(t, "DELETE FROM `soft_del`", real.String())

	s = newTypedStatement(t, schemas.DAMENG)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(softDel{})))
	s.Where("name=?", "a").OrderBy("ID").Limit(1)
	real, del = builder.NewWriter(), builder.NewWriter()
	assert.NoError(t, s.WriteDelete(real, del, fakeNow))
	assert.Equal(t, `UPDATE "soft_del" SET "deleted" = ? WHERE (name=?) AND rowid IN (SELECT rowid FROM "soft_del" WHERE (name=?) ORDER BY ID LIMIT 1)`, real.String())
	assert.Equal(t, []any{"NOW", "a", "a"}, real.Args())
	assert.Equal(t, []any{"a"}, del.Args())
}

func TestGenInsertSQL(t *testing.T) {
	tests := []struct {
		db     schemas.DBType
		single string
		multi  string
	}{
		{schemas.SQLITE, "INSERT INTO `TestTable` (`Caption`,`Code1`) VALUES (?,?)", "INSERT INTO `TestTable` (`Caption`,`Code1`) VALUES (?,?),(?,?)"},
		{schemas.MYSQL, "INSERT INTO `TestTable` (`Caption`,`Code1`) VALUES (?,?)", "INSERT INTO `TestTable` (`Caption`,`Code1`) VALUES (?,?),(?,?)"},
		{schemas.POSTGRES, `INSERT INTO "TestTable" ("Caption","Code1") VALUES (?,?)`, `INSERT INTO "TestTable" ("Caption","Code1") VALUES (?,?),(?,?)`},
		{schemas.MSSQL, "INSERT INTO [TestTable] ([Caption],[Code1]) VALUES (?,?)", "INSERT INTO [TestTable] ([Caption],[Code1]) VALUES (?,?),(?,?)"},
	}
	for _, tt := range tests {
		t.Run(string(tt.db), func(t *testing.T) {
			cols := []string{"Caption", "Code1"}
			s := newTypedStatement(t, tt.db)
			sql, args, err := s.GenInsertSQL(cols, []any{"a", "b"})
			assert.NoError(t, err)
			assert.Equal(t, tt.single, sql)
			assert.Equal(t, []any{"a", "b"}, args)

			s = newTypedStatement(t, tt.db)
			sql, args, err = s.GenInsertMapSQL(cols, []any{"a", "b"})
			assert.NoError(t, err)
			assert.Equal(t, tt.single, sql)
			assert.Equal(t, []any{"a", "b"}, args)

			s = newTypedStatement(t, tt.db)
			sql, args, err = s.GenInsertMultipleMapSQL(cols, [][]any{{"a", "b"}, {"c", "d"}})
			assert.NoError(t, err)
			assert.Equal(t, tt.multi, sql)
			assert.Equal(t, []any{"a", "b", "c", "d"}, args)
		})
	}
}

func TestGenInsertSQLWithExpr(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	s.SetExpr("Code1", "UPPER('x')")
	sql, args, err := s.GenInsertSQL([]string{"Caption"}, []any{"a"})
	assert.NoError(t, err)
	assert.Contains(t, sql, "UPPER('x')")
	assert.Equal(t, []any{"a"}, args)
}

func TestGenInsertSQLNoColumns(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	sql, args, err := s.GenInsertSQL(nil, nil)
	assert.NoError(t, err)
	assert.Contains(t, sql, "INSERT INTO `TestTable`")
	assert.Empty(t, args)
}

func TestWriteUpdate(t *testing.T) {
	tests := []struct {
		db   schemas.DBType
		sql  string
		args []any
		err  bool
	}{
		{schemas.SQLITE, "UPDATE `TestTable` SET `Caption` = ?, `Latitude` = `Latitude` + ?, `Longitude` = `Longitude` - ?, `Code1` = Code2 WHERE (ID=?) AND rowid IN (SELECT rowid FROM `TestTable` WHERE (ID=?) ORDER BY ID LIMIT 1)", []any{"z", 1, 2, 1, 1}, false},
		{schemas.MYSQL, "UPDATE `TestTable` SET `Caption` = ?, `Latitude` = `Latitude` + ?, `Longitude` = `Longitude` - ?, `Code1` = Code2 WHERE (ID=?) ORDER BY ID LIMIT 1", []any{"z", 1, 2, 1}, false},
		{schemas.POSTGRES, `UPDATE "TestTable" SET "Caption" = ?, "Latitude" = "Latitude" + ?, "Longitude" = "Longitude" - ?, "Code1" = Code2 WHERE (ID=?) AND CTID IN (SELECT CTID FROM "TestTable" WHERE (ID=?) ORDER BY ID LIMIT 1)`, []any{"z", 1, 2, 1, 1}, false},
		{schemas.MSSQL, "UPDATE [TestTable] SET [Caption] = ?, [Latitude] = [Latitude] + ?, [Longitude] = [Longitude] - ?, [Code1] = Code2 FROM [TestTable] WHERE ID IN (SELECT TOP (1) ID FROM [TestTable] WHERE (ID=?) ORDER BY ID)", []any{"z", 1, 2, 1}, false},
		{schemas.ORACLE, `UPDATE "TestTable" SET "Caption" = ?, "Latitude" = "Latitude" + ?, "Longitude" = "Longitude" - ?, "Code1" = Code2 WHERE (ID=?) AND rowid IN (SELECT rowid FROM "TestTable" WHERE (ID=?) ORDER BY ID FETCH FIRST 1 ROWS ONLY)`, []any{"z", 1, 2, 1, 1}, false},
	}
	for _, tt := range tests {
		t.Run(string(tt.db), func(t *testing.T) {
			s := newTypedStatement(t, tt.db)
			s.Incr("Latitude").Decr("Longitude", 2).SetExpr("Code1", "Code2").
				Where("ID=?", 1).Limit(1).OrderBy("ID")
			w := builder.NewWriter()
			q := s.dialect.Quoter()
			err := s.WriteUpdate(w, s.cond, reflect.ValueOf(TestType{}),
				[]string{q.Quote("Caption") + " = ?"}, []any{"z"})
			if tt.err {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.sql, w.String())
			assert.Equal(t, tt.args, w.Args())
		})
	}
}

func TestBuildUpdates(t *testing.T) {
	s := newTypedStatement(t, schemas.SQLITE)
	bean := TestType{ID: 1, Caption: "cap", Code1: "c1", Latitude: 1.5}
	cols, args, err := s.BuildUpdates(reflect.ValueOf(bean), false, false, false, false, true)
	assert.NoError(t, err)
	assert.Equal(t, len(cols), len(args))
	assert.Contains(t, cols, "`Caption` = ?")
	assert.Contains(t, cols, "`Code1` = ?")
	assert.Contains(t, cols, "`Latitude` = ?")
	assert.NotContains(t, cols, "`Code2` = ?")
	assert.Contains(t, args, "cap")

	// AllCols includes zero values
	s = newTypedStatement(t, schemas.SQLITE)
	s.AllCols()
	cols, args, err = s.BuildUpdates(reflect.ValueOf(bean), false, false, false, false, true)
	assert.NoError(t, err)
	assert.Equal(t, len(cols), len(args))
	assert.Contains(t, cols, "`Code2` = ?")

	// Cols restricts the set
	s = newTypedStatement(t, schemas.SQLITE)
	s.Cols("Caption")
	cols, _, err = s.BuildUpdates(reflect.ValueOf(bean), false, false, false, false, true)
	assert.NoError(t, err)
	assert.Equal(t, []string{"`Caption` = ?"}, cols)

	// Omit removes a column
	s = newTypedStatement(t, schemas.SQLITE)
	s.Omit("Caption")
	cols, _, err = s.BuildUpdates(reflect.ValueOf(bean), false, false, false, false, true)
	assert.NoError(t, err)
	assert.NotContains(t, cols, "`Caption` = ?")
}

func TestGenConditionsFromMap(t *testing.T) {
	s := newTypedStatement(t, schemas.SQLITE)
	conds, err := s.GenConditionsFromMap(map[string]any{"Caption": "a"})
	assert.NoError(t, err)
	assert.Len(t, conds, 1)
	sql, args, err := builder.ToSQL(conds[0])
	assert.NoError(t, err)
	assert.Equal(t, "Caption=?", sql)
	assert.Equal(t, []any{"a"}, args)

	conds, err = s.GenConditionsFromMap(map[string]string{"Code1": "b"})
	assert.NoError(t, err)
	assert.Len(t, conds, 1)

	_, err = s.GenConditionsFromMap(123)
	assert.Error(t, err)
}

func TestPaginationAcrossDialects(t *testing.T) {
	tests := []struct {
		db       schemas.DBType
		limit    int
		start    int
		expected string
	}{
		{schemas.SQLITE, 5, 0, " LIMIT 5"},
		{schemas.SQLITE, 5, 2, " LIMIT 5 OFFSET 2"},
		{schemas.POSTGRES, 5, 2, " LIMIT 5 OFFSET 2"},
		{schemas.MSSQL, 5, 2, " OFFSET 2 ROWS FETCH NEXT 5 ROWS ONLY"},
		{schemas.ORACLE, 5, 2, " OFFSET 2 ROWS FETCH NEXT 5 ROWS ONLY"},
	}
	for _, tt := range tests {
		s := newTypedStatement(t, tt.db)
		s.Limit(tt.limit, tt.start)
		w := builder.NewWriter()
		assert.NoError(t, s.writeLimitOffset(w), tt.db)
		out := w.String()
		if tt.db == schemas.MSSQL || tt.db == schemas.ORACLE {
			w = builder.NewWriter()
			assert.NoError(t, s.writeOffsetFetch(w))
			out = w.String()
		}
		assert.Contains(t, out, tt.expected[:6], tt.db)
	}

	// offset without limit
	s := newTypedStatement(t, schemas.MYSQL)
	s.Start = 3
	w := builder.NewWriter()
	assert.NoError(t, s.writeLimitOffset(w))
	assert.Contains(t, w.String(), "OFFSET 3")
}

func TestOrderByHelpers(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	assert.False(t, s.HasOrderBy())
	s.Asc("Caption", "Code1").Desc("ID")
	assert.True(t, s.HasOrderBy())
	w := builder.NewWriter()
	assert.NoError(t, s.writeOrderBys(w))
	assert.Equal(t, " ORDER BY `Caption` ASC, `Code1` ASC, `ID` DESC", w.String())

	s = newTypedStatement(t, schemas.MYSQL)
	s.OrderBy("ID = ?", 3)
	w = builder.NewWriter()
	assert.NoError(t, s.writeOrderBys(w))
	assert.Equal(t, " ORDER BY ID = ?", w.String())
	assert.Equal(t, []any{3}, w.Args())

	s = newTypedStatement(t, schemas.MYSQL)
	s.OrderBy(builder.Expr("FIELD(ID, ?, ?)", 1, 2))
	w = builder.NewWriter()
	assert.NoError(t, s.writeOrderBys(w))
	assert.Contains(t, w.String(), "FIELD(ID, ?, ?)")
	assert.Equal(t, []any{1, 2}, w.Args())
}

func TestStatementSimpleSetters(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	assert.False(t, s.GetUnscoped())
	s.SetUnscoped()
	assert.True(t, s.GetUnscoped())

	s.Top(3)
	assert.NotNil(t, s.LimitN)
	assert.Equal(t, 3, *s.LimitN)

	s.Nullable("Caption", "Code1")
	assert.True(t, s.NullableMap["caption"])
	assert.True(t, s.NullableMap["code1"])

	s.GroupBy("a, b")
	assert.Equal(t, "a, b", s.GroupByStr)
	s.Having("count(*)>1")
	assert.Equal(t, "count(*)>1", s.HavingStr)

	s.Incr("Latitude", 2)
	s.Decr("Longitude")
	s.SetExpr("Code1", "x")
	assert.True(t, s.IncrColumns.IsColExist("Latitude"))
	assert.Equal(t, 2, s.IncrColumns[0].Arg)
	assert.Equal(t, 1, s.DecrColumns[0].Arg)
	assert.True(t, s.ExprColumns.IsColExist("Code1"))
	assert.False(t, s.ExprColumns.IsColExist("nope"))
}

func TestMergeConds(t *testing.T) {
	s := newTypedStatement(t, schemas.SQLITE)
	assert.NoError(t, s.MergeConds(&TestType{Caption: "c", Latitude: 2}))
	sql, args, err := builder.ToSQL(s.cond)
	assert.NoError(t, err)
	assert.Equal(t, "`Caption`=? AND `Latitude`=?", sql)
	assert.Equal(t, []any{"c", 2.0}, args)

	s = newTypedStatement(t, schemas.SQLITE)
	s.NoAutoCondition = true
	assert.NoError(t, s.MergeConds(&TestType{Caption: "c"}))
	assert.False(t, s.cond.IsValid())
}

func TestConvertSQLOrArgsVariants(t *testing.T) {
	s := newTypedStatement(t, schemas.SQLITE)
	sql, args, err := s.ConvertSQLOrArgs("select ?", 1)
	assert.NoError(t, err)
	assert.Equal(t, "select ?", sql)
	assert.Equal(t, []any{1}, args)

	// time arguments are formatted with the default time zone
	ts := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	s.defaultTimeZone = time.UTC
	_, args, err = s.ConvertSQLOrArgs("select ?", ts)
	assert.NoError(t, err)
	assert.Equal(t, []any{"2024-01-02 03:04:05"}, args)

	sql, args, err = s.ConvertSQLOrArgs(builder.Select("id").From("t").Where(builder.Eq{"a": 1}))
	assert.NoError(t, err)
	assert.Equal(t, "SELECT id FROM t WHERE a=?", sql)
	assert.Equal(t, []any{1}, args)

	_, _, err = s.ConvertSQLOrArgs(123)
	assert.ErrorIs(t, err, ErrUnSupportedType)
}

func TestIDConditionErrors(t *testing.T) {
	s := newTypedStatement(t, schemas.SQLITE)
	s.ID(1)
	assert.NoError(t, s.ProcessIDParam())
	sql, args, err := builder.ToSQL(s.cond)
	assert.NoError(t, err)
	assert.Equal(t, "`ID`=?", sql)
	assert.Equal(t, []any{1}, args)

	// composite pk given a single id
	s = newTypedStatement(t, schemas.SQLITE)
	assert.NoError(t, s.SetRefValue(reflect.ValueOf(struct {
		A int64 `xorm:"pk"`
		B int64 `xorm:"pk"`
	}{})))
	s.ID(1)
	assert.Error(t, s.ProcessIDParam())
}

func TestWriteIndexHintsAndJoins(t *testing.T) {
	s := newTypedStatement(t, schemas.MYSQL)
	s.Join("INNER", "other o", "o.id=TestTable.ID and o.x=?", 9)
	w := builder.NewWriter()
	assert.NoError(t, s.writeJoins(w))
	assert.Equal(t, " INNER JOIN `other` `o` ON o.id=TestTable.ID and o.x=?", w.String())
	assert.Equal(t, []any{9}, w.Args())

	s = newTypedStatement(t, schemas.MYSQL)
	sub := builder.Select("id").From("sub")
	s.Join("LEFT", sub, "sub.id=TestTable.ID")
	w = builder.NewWriter()
	assert.NoError(t, s.writeJoins(w))
	assert.Contains(t, w.String(), "LEFT JOIN (SELECT")
	assert.Contains(t, w.String(), ") `sub` ON sub.id=TestTable.ID")

	s = newTypedStatement(t, schemas.MYSQL)
	s.Join("LEFT", "other", builder.Eq{"o.a": 1})
	w = builder.NewWriter()
	assert.NoError(t, s.writeJoins(w))
	assert.Equal(t, " LEFT JOIN `other` ON o.a=?", w.String())
	assert.Equal(t, []any{1}, w.Args())

	// unsupported condition type
	s = newTypedStatement(t, schemas.MYSQL)
	s.Join("LEFT", "other", 123)
	assert.Error(t, s.writeJoins(builder.NewWriter()))
	_, err := s.convertJoinCondition(s.joins[0])
	assert.Error(t, err)
}

func TestCacheConvert(t *testing.T) {
	s := newTypedStatement(t, schemas.SQLITE)
	assert.Equal(t, "SELECT `ID` FROM `TestTable` WHERE (ID>?)",
		s.ConvertIDSQL("SELECT a, b FROM `TestTable` WHERE (ID>?)"))
	assert.Equal(t, "", s.ConvertIDSQL("no table here"))

	s = newTypedStatement(t, schemas.MSSQL)
	s.Limit(1)
	const suffix = " FROM [TestTable] ORDER BY [ID] ASC OFFSET 0 ROWS FETCH NEXT 1 ROWS ONLY"
	assert.Equal(t, "SELECT [ID]"+suffix, s.ConvertIDSQL("SELECT a"+suffix))

	s, err := createMssqlLegacyStatement()
	assert.NoError(t, err)
	s.Limit(3)
	assert.Equal(t, "SELECT TOP 3 [ID] FROM [TestTable]", s.ConvertIDSQL("SELECT TOP 3 a FROM [TestTable]"))

	s = newTypedStatement(t, schemas.SQLITE)
	updSQL, selSQL := s.ConvertUpdateSQL("UPDATE `TestTable` SET `Caption` = ? WHERE (ID>?)")
	assert.Equal(t, "UPDATE `TestTable` SET `Caption` = ? ", updSQL)
	assert.Equal(t, "SELECT `TestTable`.`ID` FROM `TestTable` WHERE  (ID>?)", selSQL)

	// no where clause
	updSQL, selSQL = s.ConvertUpdateSQL("UPDATE `TestTable` SET `Caption` = ?")
	assert.Equal(t, "UPDATE `TestTable` SET `Caption` = ?", updSQL)
	assert.Contains(t, selSQL, "SELECT")

	// no ref table
	s = newTypedStatement(t, schemas.SQLITE)
	s.RefTable = nil
	assert.Equal(t, "", s.ConvertIDSQL("SELECT a FROM t"))
	updSQL, selSQL = s.ConvertUpdateSQL("UPDATE t SET a=1")
	assert.Equal(t, "", updSQL)
	assert.Equal(t, "", selSQL)
}

func TestValue2Interface(t *testing.T) {
	s := newTypedStatement(t, schemas.SQLITE)
	col := s.RefTable.GetColumn("Caption")
	v, err := s.Value2Interface(col, reflect.ValueOf("x"))
	assert.NoError(t, err)
	assert.Equal(t, "x", v)

	col = s.RefTable.GetColumn("Latitude")
	v, err = s.Value2Interface(col, reflect.ValueOf(1.5))
	assert.NoError(t, err)
	assert.Equal(t, 1.5, v)

	col = s.RefTable.GetColumn("IsDeleted")
	v, err = s.Value2Interface(col, reflect.ValueOf(true))
	assert.NoError(t, err)
	assert.Equal(t, true, v)
}

func TestExprParams(t *testing.T) {
	var exprs exprParams
	exprs.Add("a", "")
	exprs.Add("b", "x+1")
	exprs.Add("c", 5)
	exprs.Add("d", builder.Select("id").From("t").Where(builder.Eq{"k": 1}))
	assert.Equal(t, []string{"a", "b", "c", "d"}, exprs.ColNames())
	assert.True(t, exprs.IsColExist("`A`"))
	assert.False(t, exprs.IsColExist("z"))

	w := builder.NewWriter()
	assert.NoError(t, exprs.WriteArgs(w))
	assert.Equal(t, "'',x+1,?,(SELECT id FROM t WHERE k=?)", w.String())
	assert.Equal(t, []any{5, 1}, w.Args())

	assert.Equal(t, "Unsupported expression type: foo", ErrUnsupportedExprType{tp: "foo"}.Error())
}
