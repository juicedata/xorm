// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tests

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"xorm.io/xorm/schemas"
)

type issue1412V1 struct {
	Id   int64
	Name string `xorm:"varchar(50) index"`
}

func (issue1412V1) TableName() string { return "issue1412_memory" }

type issue1412V2 struct {
	Id   int64
	Name string `xorm:"varchar(50) index"`
	Age  int
}

func (issue1412V2) TableName() string { return "issue1412_memory" }

// Sync must recognize an existing MEMORY table instead of treating it as a new
// one, which failed on creating its indexes again and never added new columns.
func TestIssue1412SyncMemoryEngine(t *testing.T) {
	require.NoError(t, PrepareEngine())
	if testEngine.Dialect().URI().DBType != schemas.MYSQL {
		t.Skip("mysql/mariadb only")
	}
	ver, err := testEngine.DBVersion()
	require.NoError(t, err)
	if ver.Edition == "TiDB" {
		t.Skip("TiDB has no MEMORY storage engine")
	}

	const tableName = "issue1412_memory"
	dropTestTable(tableName)
	defer dropTestTable(tableName)

	require.NoError(t, testEngine.StoreEngine("MEMORY").Sync(new(issue1412V1)))
	_, err = testEngine.Insert(&issue1412V1{Name: "a"})
	require.NoError(t, err)

	// syncing the same struct again is a no-op
	require.NoError(t, testEngine.StoreEngine("MEMORY").Sync(new(issue1412V1)))
	// syncing a changed struct alters the existing table
	require.NoError(t, testEngine.StoreEngine("MEMORY").Sync(new(issue1412V2)))

	tables, err := testEngine.DBMetas()
	require.NoError(t, err)
	var table *schemas.Table
	for _, tb := range tables {
		if tb.Name == tableName {
			table = tb
			break
		}
	}
	require.NotNil(t, table, "synced table must be returned by DBMetas")
	var version string
	_, err = testEngine.SQL("SELECT VERSION()").Get(&version)
	require.NoError(t, err)
	// OceanBase accepts ENGINE=MEMORY but reports InnoDB in INFORMATION_SCHEMA.
	if strings.Contains(version, "OceanBase") {
		require.Equal(t, "InnoDB", table.StoreEngine)
	} else {
		require.Equal(t, "MEMORY", table.StoreEngine)
	}
	require.NotNil(t, table.GetColumn("age"))
	require.Len(t, table.Indexes, 1)

	var rows []issue1412V2
	require.NoError(t, testEngine.Find(&rows))
	require.Len(t, rows, 1)
	require.Equal(t, "a", rows[0].Name)
}
