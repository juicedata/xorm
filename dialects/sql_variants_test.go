// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dialects

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"xorm.io/xorm/schemas"
)

var variantDBs = []schemas.DBType{
	schemas.SQLITE, schemas.MYSQL, schemas.POSTGRES, schemas.MSSQL, schemas.ORACLE,
}

// TestSQLVariantsColumnTypeMapping pins how one logical column type is
// rendered as a different native type by each dialect.
func TestSQLVariantsColumnTypeMapping(t *testing.T) {
	tests := []struct {
		name       string
		len1, len2 int64
		want       map[schemas.DBType]string
	}{
		{schemas.Bool, 0, 0, map[schemas.DBType]string{
			schemas.SQLITE: "INTEGER", schemas.MYSQL: "TINYINT(1)", schemas.POSTGRES: "BOOL",
			schemas.MSSQL: "BIT", schemas.ORACLE: "NUMBER(1,0)",
		}},
		{schemas.Text, 0, 0, map[schemas.DBType]string{
			schemas.SQLITE: "TEXT", schemas.MYSQL: "TEXT", schemas.POSTGRES: "TEXT",
			schemas.MSSQL: "VARCHAR(MAX)", schemas.ORACLE: "CLOB",
		}},
		{schemas.Json, 0, 0, map[schemas.DBType]string{
			schemas.SQLITE: "TEXT", schemas.MYSQL: "TEXT", schemas.POSTGRES: "JSON",
			schemas.MSSQL: "VARCHAR(MAX)", schemas.ORACLE: "CLOB",
		}},
		{schemas.Uuid, 0, 0, map[schemas.DBType]string{
			schemas.SQLITE: "UUID", schemas.MYSQL: "VARCHAR(40)", schemas.POSTGRES: "UUID",
			schemas.MSSQL: "VARCHAR(40)", schemas.ORACLE: "VARCHAR2(36)",
		}},
		{schemas.DateTime, 0, 0, map[schemas.DBType]string{
			schemas.SQLITE: "DATETIME", schemas.MYSQL: "DATETIME", schemas.POSTGRES: "TIMESTAMP",
			schemas.MSSQL: "DATETIME2", schemas.ORACLE: "TIMESTAMP",
		}},
		{schemas.TimeStampz, 0, 0, map[schemas.DBType]string{
			schemas.SQLITE: "TEXT", schemas.MYSQL: "CHAR(64)", schemas.POSTGRES: "timestamp with time zone",
			schemas.MSSQL: "DATETIMEOFFSET(7)", schemas.ORACLE: "TIMESTAMP WITH TIME ZONE",
		}},
		{schemas.Blob, 0, 0, map[schemas.DBType]string{
			schemas.SQLITE: "BLOB", schemas.MYSQL: "BLOB", schemas.POSTGRES: "BYTEA",
			schemas.MSSQL: "VARBINARY(MAX)", schemas.ORACLE: "BLOB",
		}},
		{schemas.Decimal, 10, 2, map[schemas.DBType]string{
			schemas.SQLITE: "NUMERIC", schemas.MYSQL: "DECIMAL(10,2)", schemas.POSTGRES: "DECIMAL(10,2)",
			schemas.MSSQL: "DECIMAL(10,2)", schemas.ORACLE: "NUMBER(10,2)",
		}},
		{schemas.UnsignedInt, 0, 0, map[schemas.DBType]string{
			schemas.SQLITE: "INTEGER", schemas.MYSQL: "INT UNSIGNED", schemas.POSTGRES: "BIGINT",
			schemas.MSSQL: "BIGINT", schemas.ORACLE: "NUMBER",
		}},
		{schemas.Double, 0, 0, map[schemas.DBType]string{
			schemas.SQLITE: "REAL", schemas.MYSQL: "DOUBLE", schemas.POSTGRES: "DOUBLE PRECISION",
			schemas.MSSQL: "REAL", schemas.ORACLE: "NUMBER",
		}},
	}
	for _, db := range variantDBs {
		d := openTestDialect(t, db)
		for _, tc := range tests {
			// SQLType may mutate the column, so every call gets a fresh one
			col := schemas.NewColumn("c", "C", schemas.SQLType{Name: tc.name}, tc.len1, tc.len2, true)
			assert.Equal(t, tc.want[db], d.SQLType(col), "%s %s", db, tc.name)
		}
	}
}

// TestSQLVariantsBoolDefaultRewrite checks which dialects rewrite boolean
// literal defaults into numeric ones, and how strictly they match them.
func TestSQLVariantsBoolDefaultRewrite(t *testing.T) {
	tests := []struct {
		db                    schemas.DBType
		lowerTrue, upperFalse string
	}{
		{schemas.SQLITE, "1", "FALSE"}, // exact, case-sensitive match
		{schemas.MSSQL, "1", "0"},      // case-insensitive match
		{schemas.ORACLE, "1", "FALSE"}, // exact, case-sensitive match
		{schemas.MYSQL, "true", "FALSE"},
		{schemas.POSTGRES, "true", "FALSE"},
	}
	for _, tc := range tests {
		d := openTestDialect(t, tc.db)
		col := schemas.NewColumn("b", "B", schemas.SQLType{Name: schemas.Bool}, 0, 0, true)
		col.Default = "true"
		d.SQLType(col)
		assert.Equal(t, tc.lowerTrue, col.Default, tc.db)

		col = schemas.NewColumn("b", "B", schemas.SQLType{Name: schemas.Bool}, 0, 0, true)
		col.Default = "FALSE"
		d.SQLType(col)
		assert.Equal(t, tc.upperFalse, col.Default, tc.db)
	}
}

// TestSQLVariantsSerialSideEffects checks that a SERIAL column is rendered
// differently and that only some dialects also force it to be the primary key.
func TestSQLVariantsSerialSideEffects(t *testing.T) {
	tests := []struct {
		db      schemas.DBType
		want    string
		forcePK bool
	}{
		{schemas.SQLITE, "INTEGER", true},
		{schemas.MYSQL, "INT", true},
		{schemas.MSSQL, "INT", true},
		{schemas.POSTGRES, "SERIAL", false},
	}
	for _, tc := range tests {
		d := openTestDialect(t, tc.db)
		col := schemas.NewColumn("id", "ID", schemas.SQLType{Name: schemas.Serial}, 0, 0, true)
		assert.Equal(t, tc.want, d.SQLType(col), tc.db)
		assert.True(t, col.IsAutoIncrement, tc.db)
		assert.False(t, col.Nullable, tc.db)
		assert.Equal(t, tc.forcePK, col.IsPrimaryKey, tc.db)
	}
}

// TestSQLVariantsColumnTypeKind checks that the same native type name is
// classified differently depending on the dialect.
func TestSQLVariantsColumnTypeKind(t *testing.T) {
	tests := map[string]map[schemas.DBType]int{
		"TIMESTAMP":      {schemas.POSTGRES: schemas.TIME_TYPE, schemas.ORACLE: schemas.TIME_TYPE},
		"BOOL":           {schemas.POSTGRES: schemas.BOOL_TYPE},
		"BLOB":           {schemas.SQLITE: schemas.BLOB_TYPE, schemas.MYSQL: schemas.BLOB_TYPE, schemas.ORACLE: schemas.BLOB_TYPE},
		"CLOB":           {schemas.ORACLE: schemas.TEXT_TYPE},
		"DATETIMEOFFSET": {schemas.MSSQL: schemas.NUMERIC_TYPE},
		"datetime2":      {schemas.MSSQL: schemas.TIME_TYPE},
		"DECIMAL":        {schemas.SQLITE: schemas.NUMERIC_TYPE, schemas.MYSQL: schemas.NUMERIC_TYPE},
	}
	for _, db := range variantDBs {
		d := openTestDialect(t, db)
		for name, kinds := range tests {
			want, ok := kinds[db]
			if !ok {
				want = schemas.UNKNOW_TYPE
			}
			assert.Equal(t, want, d.ColumnTypeKind(name), "%s %s", db, name)
		}
	}
}
