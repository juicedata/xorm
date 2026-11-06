// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dialects

import (
	"context"
	"database/sql/driver"
	"testing"

	"github.com/stretchr/testify/assert"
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
