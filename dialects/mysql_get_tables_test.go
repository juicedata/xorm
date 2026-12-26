// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dialects

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
	"xorm.io/xorm/core"
	"xorm.io/xorm/schemas"
)

// TestMySQLGetTablesEngineFilter runs the real GetTables query against an
// in-memory SQLite stand-in for INFORMATION_SCHEMA.TABLES, so the WHERE clause
// itself is evaluated rather than answered with canned rows.
func TestMySQLGetTablesEngineFilter(t *testing.T) {
	d := openTestDialect(t, schemas.MYSQL)
	dbName := d.URI().DBName
	require.NotEmpty(t, dbName)

	db, err := core.Open("sqlite", ":memory:")
	require.NoError(t, err)
	defer db.Close()
	// attached in-memory databases belong to a single connection
	db.SetMaxOpenConns(1)

	_, err = db.Exec("ATTACH DATABASE ':memory:' AS `INFORMATION_SCHEMA`")
	require.NoError(t, err)
	_, err = db.Exec("CREATE TABLE `INFORMATION_SCHEMA`.`TABLES` (`TABLE_SCHEMA` TEXT, `TABLE_NAME` TEXT, " +
		"`ENGINE` TEXT, `AUTO_INCREMENT` TEXT, `TABLE_COMMENT` TEXT, `TABLE_COLLATION` TEXT)")
	require.NoError(t, err)

	for _, row := range []struct {
		schema, name string
		engine       any
	}{
		{dbName, "t_myisam", "MyISAM"},
		{dbName, "t_innodb", "InnoDB"},
		{dbName, "t_tokudb", "TokuDB"},
		{dbName, "t_memory", "MEMORY"},
		{dbName, "t_csv", "CSV"},
		{dbName, "t_view", nil}, // views have no engine
		// the engine conditions must stay scoped to the current database
		{dbName + "_other", "o_innodb", "InnoDB"},
		{dbName + "_other", "o_memory", "MEMORY"},
	} {
		_, err = db.Exec("INSERT INTO `INFORMATION_SCHEMA`.`TABLES` VALUES (?, ?, ?, NULL, '', 'utf8mb4_general_ci')",
			row.schema, row.name, row.engine)
		require.NoError(t, err)
	}

	tables, err := d.GetTables(db, context.Background())
	require.NoError(t, err)

	got := make(map[string]string, len(tables))
	for _, table := range tables {
		got[table.Name] = table.StoreEngine
	}
	require.Equal(t, map[string]string{
		"t_myisam": "MyISAM",
		"t_innodb": "InnoDB",
		"t_tokudb": "TokuDB",
		"t_memory": "MEMORY",
	}, got)
}
