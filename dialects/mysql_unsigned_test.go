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

// TestMySQLUnsignedColumnsRoundTrip reads COLUMN_TYPE values as reported by
// MySQL, with and without the display width that MySQL 8 no longer reports for
// integer types, and checks that the DDL generated from them keeps the type (#1604).
func TestMySQLUnsignedColumnsRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		columnType string
		name       string
		len1, len2 int64
		ddl        string
	}{
		{"tinyint unsigned", "UNSIGNED TINYINT", 0, 0, "TINYINT UNSIGNED"},
		{"smallint unsigned", "UNSIGNED SMALLINT", 0, 0, "SMALLINT UNSIGNED"},
		{"mediumint unsigned", "UNSIGNED MEDIUMINT", 0, 0, "MEDIUMINT UNSIGNED"},
		{"int unsigned", "UNSIGNED INT", 0, 0, "INT UNSIGNED"},
		// SQLType always gives BIGINT a display width
		{"bigint unsigned", "UNSIGNED BIGINT", 0, 0, "BIGINT(20) UNSIGNED"},
		{"tinyint(4) unsigned", "UNSIGNED TINYINT", 4, 0, "TINYINT(4) UNSIGNED"},
		{"float unsigned", "UNSIGNED FLOAT", 0, 0, "FLOAT UNSIGNED"},
		{"float(7,3) unsigned", "UNSIGNED FLOAT", 7, 3, "FLOAT(7,3) UNSIGNED"},
		{"double unsigned", "UNSIGNED DOUBLE", 0, 0, "DOUBLE UNSIGNED"},
		{"double(10,2) unsigned", "UNSIGNED DOUBLE", 10, 2, "DOUBLE(10,2) UNSIGNED"},
		{"decimal(10,0) unsigned", "UNSIGNED DECIMAL", 10, 0, "DECIMAL(10) UNSIGNED"},
		{"decimal(10,2) unsigned", "UNSIGNED DECIMAL", 10, 2, "DECIMAL(10,2) UNSIGNED"},
		{"int", "INT", 0, 0, "INT"},
		{"double", "DOUBLE", 0, 0, "DOUBLE"},
		{"decimal(10,2)", "DECIMAL", 10, 2, "DECIMAL(10,2)"},
	} {
		t.Run(tc.columnType, func(t *testing.T) {
			d := openTestDialect(t, schemas.MYSQL)
			q, _ := newFakeQueryer(t, fakeResult{
				match: "INFORMATION_SCHEMA",
				cols: []string{"COLUMN_NAME", "IS_NULLABLE", "COLUMN_DEFAULT", "COLUMN_TYPE", "COLUMN_KEY", "EXTRA",
					"COLUMN_COMMENT", "CHARACTER_MAXIMUM_LENGTH", "NEEDS_QUOTE", "COLLATION_NAME"},
				rows: [][]driver.Value{{"c", "NO", nil, tc.columnType, "", "", "", nil, int64(0), nil}},
			})
			_, cols, err := d.GetColumns(q, context.Background(), "t")
			if !assert.NoError(t, err) {
				return
			}
			col := cols["c"]
			assert.Equal(t, tc.name, col.SQLType.Name)
			assert.True(t, col.SQLType.IsNumeric())
			assert.Equal(t, tc.len1, col.Length)
			assert.Equal(t, tc.len2, col.Length2)
			assert.Equal(t, tc.ddl, d.SQLType(col))
		})
	}
}

// TestUnsignedDoubleSQLType checks that an unsigned double read from MySQL is
// rendered like a plain double by the dialects without unsigned types.
func TestUnsignedDoubleSQLType(t *testing.T) {
	for _, db := range []schemas.DBType{
		schemas.POSTGRES, schemas.SQLITE, schemas.MSSQL, schemas.ORACLE, schemas.DAMENG, schemas.GBASE8S,
	} {
		d := openTestDialect(t, db)
		want := d.SQLType(&schemas.Column{SQLType: schemas.SQLType{Name: schemas.Double}})
		got := d.SQLType(&schemas.Column{SQLType: schemas.SQLType{Name: "UNSIGNED DOUBLE"}})
		assert.Equal(t, want, got, db)
	}
}
