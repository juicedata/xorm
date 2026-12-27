// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dialects

import (
	"context"
	"database/sql/driver"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"xorm.io/xorm/schemas"
)

func TestMySQLGetColumns(t *testing.T) {
	d := openTestDialect(t, schemas.MYSQL)
	cols := []string{"COLUMN_NAME", "IS_NULLABLE", "COLUMN_DEFAULT", "COLUMN_TYPE", "COLUMN_KEY", "EXTRA",
		"COLUMN_COMMENT", "CHARACTER_MAXIMUM_LENGTH", "NEEDS_QUOTE", "COLLATION_NAME"}
	q, _ := newFakeQueryer(t, fakeResult{match: "INFORMATION_SCHEMA", cols: cols, rows: [][]driver.Value{
		{"id", "NO", nil, "bigint(20) unsigned", "PRI", "auto_increment", "the id", nil, int64(0), nil},
		{"name", "YES", "bob", "varchar(32)", "", "", "", "32", int64(0), "utf8mb4_bin"},
		{"note", "YES", nil, "text", "", "", "", "65535", int64(0), nil},
		{"price", "NO", "1.50", "decimal(10,2)", "", "", "", nil, int64(0), nil},
		{"created", "NO", "2024-01-01 00:00:00", "datetime", "", "", "", nil, int64(0), nil},
		{"stamp", "NO", "CURRENT_TIMESTAMP", "timestamp", "", "", "", nil, int64(0), nil},
		{"kind", "NO", nil, "enum('a','b')", "", "", "", nil, int64(0), nil},
		{"flags", "NO", nil, "set('x','y')", "", "", "", nil, int64(0), nil},
	}})

	seq, got, err := d.GetColumns(q, context.Background(), "t")
	assert.NoError(t, err)
	assert.Equal(t, []string{"id", "name", "note", "price", "created", "stamp", "kind", "flags"}, seq)

	id := got["id"]
	assert.True(t, id.IsPrimaryKey)
	assert.True(t, id.IsAutoIncrement)
	assert.False(t, id.Nullable)
	assert.True(t, id.DefaultIsEmpty)
	assert.Equal(t, "UNSIGNED BIGINT", id.SQLType.Name)
	assert.Equal(t, int64(20), id.Length)
	assert.Equal(t, "the id", id.Comment)

	name := got["name"]
	assert.True(t, name.Nullable)
	assert.Equal(t, "'bob'", name.Default)
	assert.Equal(t, schemas.Varchar, name.SQLType.Name)
	assert.Equal(t, int64(32), name.Length)
	assert.Equal(t, "utf8mb4_bin", name.Collation)

	assert.Equal(t, int64(65535), got["note"].Length)
	assert.Equal(t, int64(10), got["price"].Length)
	assert.Equal(t, int64(2), got["price"].Length2)
	assert.Equal(t, "'2024-01-01 00:00:00'", got["created"].Default)
	assert.Equal(t, "CURRENT_TIMESTAMP", got["stamp"].Default)
	assert.Equal(t, map[string]int{"a": 0, "b": 1}, got["kind"].EnumOptions)
	assert.Equal(t, map[string]int{"x": 0, "y": 1}, got["flags"].SetOptions)

	// unknown column types are an error
	bad, _ := newFakeQueryer(t, fakeResult{match: "INFORMATION_SCHEMA", cols: cols, rows: [][]driver.Value{
		{"c", "NO", nil, "weirdtype", "", "", "", nil, int64(0), nil},
	}})
	_, _, err = d.GetColumns(bad, context.Background(), "t")
	assert.Error(t, err)

	// bad length
	badLen, _ := newFakeQueryer(t, fakeResult{match: "INFORMATION_SCHEMA", cols: cols, rows: [][]driver.Value{
		{"c", "NO", nil, "varchar(x)", "", "", "", nil, int64(0), nil},
	}})
	_, _, err = d.GetColumns(badLen, context.Background(), "t")
	assert.Error(t, err)
}

func getMySQLTestColumn(t *testing.T, colType string, maxLength driver.Value) (*schemas.Column, error) {
	t.Helper()
	q, _ := newFakeQueryer(t, fakeResult{
		match: "INFORMATION_SCHEMA",
		cols: []string{"COLUMN_NAME", "IS_NULLABLE", "COLUMN_DEFAULT", "COLUMN_TYPE", "COLUMN_KEY", "EXTRA",
			"COLUMN_COMMENT", "CHARACTER_MAXIMUM_LENGTH", "NEEDS_QUOTE", "COLLATION_NAME"},
		rows: [][]driver.Value{{"c", "NO", nil, colType, "", "", "", maxLength, int64(0), nil}},
	})
	_, cols, err := openTestDialect(t, schemas.MYSQL).GetColumns(q, context.Background(), "t")
	return cols["c"], err
}

func TestMySQLGetColumnsTypes(t *testing.T) {
	for _, tt := range []struct {
		colType, name string
		len1, len2    int64
	}{
		{"int", schemas.Int, 0, 0},
		{"int unsigned", schemas.UnsignedInt, 0, 0},
		{"int (10) unsigned", schemas.UnsignedInt, 10, 0},
		{"decimal(10, 2)", schemas.Decimal, 10, 2},
		{"decimal( 10 , 2 ) unsigned", schemas.UnsignedDecimal, 10, 2},
		{"int(10) unsigned zerofill", schemas.Int, 10, 0}, // unchanged: only a lone "unsigned" is recognized
		{"double unsigned zerofill", schemas.Double, 0, 0},
		{"datetime /* mariadb-5.3 */", schemas.DateTime, 0, 0},
		{"datetime(6)/* mariadb-5.3 */", schemas.DateTime, 6, 0},
		{"varchar(100) /*M!100301 COMPRESSED*/", schemas.Varchar, 100, 0},
	} {
		t.Run(tt.colType, func(t *testing.T) {
			col, err := getMySQLTestColumn(t, tt.colType, nil)
			require.NoError(t, err)
			assert.Equal(t, schemas.SQLType{Name: tt.name, DefaultLength: tt.len1, DefaultLength2: tt.len2}, col.SQLType)
			assert.Equal(t, tt.len1, col.Length)
			assert.Equal(t, tt.len2, col.Length2)
		})
	}
}

func TestMySQLGetColumnsOptions(t *testing.T) {
	const padded = " c "
	// options keep the SQL escaping of the server, as SQLType writes them back verbatim
	for _, tt := range []struct {
		args string
		want map[string]int
	}{
		{`'a b','c'`, map[string]int{"a b": 0, "c": 1}},
		{`'a' , 'b'`, map[string]int{"a": 0, "b": 1}},
		{`'a(b)','c)','(d'`, map[string]int{"a(b)": 0, "c)": 1, "(d": 2}},
		{`'a,b',' c ',''`, map[string]int{"a,b": 0, padded: 1, "": 2}},
		{`'it''s','''q''',''''`, map[string]int{"it''s": 0, "''q''": 1, "''": 2}},
		{`'a\\','b'`, map[string]int{`a\\`: 0, "b": 1}},
		{`'a\','b'`, map[string]int{`a\`: 0, "b": 1}}, // NO_BACKSLASH_ESCAPES
		{"'x unsigned','中 文\n'", map[string]int{"x unsigned": 0, "中 文\n": 1}},
	} {
		t.Run(tt.args, func(t *testing.T) {
			col, err := getMySQLTestColumn(t, "enum("+tt.args+")", nil)
			require.NoError(t, err)
			assert.Equal(t, schemas.Enum, col.SQLType.Name)
			assert.Equal(t, tt.want, col.EnumOptions)
			assert.Nil(t, col.SetOptions)

			col, err = getMySQLTestColumn(t, "set("+tt.args+")", nil)
			require.NoError(t, err)
			assert.Equal(t, schemas.Set, col.SQLType.Name)
			assert.Equal(t, tt.want, col.SetOptions)
			assert.Nil(t, col.EnumOptions)
		})
	}

	for _, colType := range []string{"ENUM('it''s (a, b)')", "SET('''q''')"} {
		col, err := getMySQLTestColumn(t, colType, nil)
		require.NoError(t, err)
		assert.Equal(t, colType, openTestDialect(t, schemas.MYSQL).SQLType(col))
	}
}

func TestMySQLGetColumnsMalformedType(t *testing.T) {
	for _, colType := range []string{
		"", " ", "(10)", "int(", "int(10", "int)", "int(10))", "int)10(", "varchar()", "varchar('a')",
		"decimal(10,)", "decimal(10,x)", "decimal(1,2,3)",
		"enum", "enum(", "enum()", "enum(1)", "enum('a", "enum('a'", "enum('a)", "enum('a',)", "enum(,'a')",
		"enum('a' 'b')", "enum('a'b)", "enum('a'b')", "set", "set('", "set('a'x,'b')",
	} {
		t.Run(colType, func(t *testing.T) {
			assert.NotPanics(t, func() {
				_, err := getMySQLTestColumn(t, colType, nil)
				assert.Error(t, err)
			})
		})
	}

	// text types need CHARACTER_MAXIMUM_LENGTH
	assert.NotPanics(t, func() {
		_, err := getMySQLTestColumn(t, "text", nil)
		assert.Error(t, err)
	})
}

func TestMySQLGetTablesAndIndexes(t *testing.T) {
	d := openTestDialect(t, schemas.MYSQL)
	comment := "the table"
	q, _ := newFakeQueryer(t, fakeResult{
		match: "`TABLES`",
		cols:  []string{"TABLE_NAME", "ENGINE", "AUTO_INCREMENT", "TABLE_COMMENT", "TABLE_COLLATION"},
		rows: [][]driver.Value{
			{"user", "InnoDB", "5", comment, "utf8mb4_general_ci"},
			{"log", "MyISAM", nil, nil, "latin1_swedish_ci"},
		},
	})
	tables, err := d.GetTables(q, context.Background())
	assert.NoError(t, err)
	if assert.Len(t, tables, 2) {
		assert.Equal(t, "user", tables[0].Name)
		assert.Equal(t, "InnoDB", tables[0].StoreEngine)
		assert.Equal(t, comment, tables[0].Comment)
		assert.Equal(t, "utf8mb4_general_ci", tables[0].Collation)
		assert.Equal(t, "", tables[1].Comment)
	}

	idxQ, _ := newFakeQueryer(t, fakeResult{
		match: "`STATISTICS`",
		cols:  []string{"INDEX_NAME", "NON_UNIQUE", "COLUMN_NAME"},
		rows: [][]driver.Value{
			{"PRIMARY", "0", "id"},
			{"IDX_user_name", "1", "name"},
			{"IDX_user_name", "1", "age"},
			{"UQE_user_email", "0", "email"},
			{"custom_idx", "YES", "nick"},
		},
	})
	indexes, err := d.GetIndexes(idxQ, context.Background(), "user")
	assert.NoError(t, err)
	assert.Len(t, indexes, 3)
	assert.Equal(t, []string{"name", "age"}, indexes["name"].Cols)
	assert.True(t, indexes["name"].IsRegular)
	assert.Equal(t, schemas.IndexType, indexes["name"].Type)
	assert.Equal(t, schemas.UniqueType, indexes["email"].Type)
	assert.False(t, indexes["custom_idx"].IsRegular)
	assert.Equal(t, schemas.IndexType, indexes["custom_idx"].Type)
}

func TestMySQLCreateTableOptions(t *testing.T) {
	d := openTestDialect(t, schemas.MYSQL)
	tb, _, _ := sqlTestTable()
	tb.StoreEngine = "InnoDB"
	tb.Charset = "utf8mb4"
	tb.Comment = "users"
	tb.GetColumn("name").Comment = "the name"

	sqlText, ok, err := d.CreateTableSQL(context.Background(), nil, tb, "")
	assert.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "CREATE TABLE IF NOT EXISTS `user` (`id` BIGINT(20) PRIMARY KEY AUTO_INCREMENT NOT NULL, "+
		"`name` VARCHAR(20) NULL COMMENT 'the name') ENGINE=InnoDB DEFAULT CHARSET utf8mb4 COMMENT='users'", sqlText)

	d.SetParams(map[string]string{"rowFormat": "DYNAMIC"})
	sqlText, _, err = d.CreateTableSQL(context.Background(), nil, tb, "")
	assert.NoError(t, err)
	assert.Contains(t, sqlText, " ROW_FORMAT=DYNAMIC")
}

func TestMySQLCreateTableCollation(t *testing.T) {
	const prefix = "CREATE TABLE IF NOT EXISTS `t` (`name` VARCHAR(20)"
	for _, tt := range []struct {
		name, uriCharset, charset, collation, colCollation, want string
	}{
		{"unset", "", "", "", "", " NULL)"},
		{"unset keeps connection charset", "utf8mb4", "", "", "", " NULL) DEFAULT CHARSET utf8mb4"},
		{"collation only", "", "", "utf8_unicode_ci", "", " NULL) COLLATE utf8_unicode_ci"},
		{"explicit charset", "utf8mb4", "utf8", "utf8_unicode_ci", "", " NULL) DEFAULT CHARSET utf8 COLLATE utf8_unicode_ci"},
		{"collation wins over connection charset", "utf8mb4", "", "latin1_swedish_ci", "", " NULL) COLLATE latin1_swedish_ci"},
		{"column override", "", "", "utf8mb4_unicode_ci", "utf8mb4_bin", " COLLATE utf8mb4_bin NULL) COLLATE utf8mb4_unicode_ci"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := QueryDialect(schemas.MYSQL)
			assert.NoError(t, d.Init(&URI{DBType: schemas.MYSQL, DBName: "test", Charset: tt.uriCharset}))

			// start from a table read back by GetTables, as DBMetas and the dump functions do
			q, _ := newFakeQueryer(t, fakeResult{
				match: "`TABLES`",
				cols:  []string{"TABLE_NAME", "ENGINE", "AUTO_INCREMENT", "TABLE_COMMENT", "TABLE_COLLATION"},
				rows:  [][]driver.Value{{"t", "", nil, nil, tt.collation}},
			})
			tables, err := d.GetTables(q, context.Background())
			assert.NoError(t, err)
			if !assert.Len(t, tables, 1) {
				return
			}
			tb := tables[0]
			tb.Charset = tt.charset
			col := schemas.NewColumn("name", "", schemas.SQLType{Name: schemas.Varchar}, 20, 0, true)
			col.Collation = tt.colCollation
			tb.AddColumn(col)

			sqlText, _, err := d.CreateTableSQL(context.Background(), nil, tb, "")
			assert.NoError(t, err)
			assert.Equal(t, prefix+tt.want, sqlText)
		})
	}
}
