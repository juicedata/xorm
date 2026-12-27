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
		"`TABLE_TYPE` TEXT, `ENGINE` TEXT, `AUTO_INCREMENT` TEXT, `TABLE_COMMENT` TEXT, `TABLE_COLLATION` TEXT)")
	require.NoError(t, err)

	const collation = "utf8mb4_general_ci"
	for _, row := range []struct {
		schema, name, tableType string
		engine, collation       any
	}{
		{dbName, "t_myisam", "BASE TABLE", "MyISAM", collation},
		{dbName, "t_innodb", "BASE TABLE", "InnoDB", collation},
		{dbName, "t_tokudb", "BASE TABLE", "TokuDB", collation},
		{dbName, "t_memory", "BASE TABLE", "MEMORY", collation},
		{dbName, "t_csv", "BASE TABLE", "CSV", collation},
		// MariaDB reports system-versioned tables with their own table type
		{dbName, "t_versioned", "SYSTEM VERSIONED", "InnoDB", collation},
		// OceanBase reports base tables without an engine
		{dbName, "t_empty_engine", "BASE TABLE", "", collation},
		{dbName, "t_null_engine", "BASE TABLE", nil, collation},
		{dbName, "t_null_collation", "BASE TABLE", nil, nil},
		{dbName, "v_null_engine", "VIEW", nil, nil},
		{dbName, "v_empty_engine", "VIEW", "", nil},
		// the engine conditions must stay scoped to the current database
		{dbName + "_other", "o_innodb", "BASE TABLE", "InnoDB", collation},
		{dbName + "_other", "o_memory", "BASE TABLE", "MEMORY", collation},
		{dbName + "_other", "o_empty_engine", "BASE TABLE", "", collation},
		{dbName + "_other", "o_null_engine", "BASE TABLE", nil, collation},
	} {
		_, err = db.Exec("INSERT INTO `INFORMATION_SCHEMA`.`TABLES` VALUES (?, ?, ?, ?, NULL, '', ?)",
			row.schema, row.name, row.tableType, row.engine, row.collation)
		require.NoError(t, err)
	}

	tables, err := d.GetTables(db, context.Background())
	require.NoError(t, err)

	type tableInfo struct{ engine, collation string }
	got := make(map[string]tableInfo, len(tables))
	for _, table := range tables {
		got[table.Name] = tableInfo{table.StoreEngine, table.Collation}
	}
	require.Equal(t, map[string]tableInfo{
		"t_myisam":         {"MyISAM", collation},
		"t_innodb":         {"InnoDB", collation},
		"t_tokudb":         {"TokuDB", collation},
		"t_memory":         {"MEMORY", collation},
		"t_versioned":      {"InnoDB", collation},
		"t_empty_engine":   {"", collation},
		"t_null_engine":    {"", collation},
		"t_null_collation": {"", ""},
	}, got)
}
