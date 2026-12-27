// Copyright 2019 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dialects

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	_ "modernc.org/sqlite"

	"xorm.io/xorm/core"
)

func TestSplitColStr(t *testing.T) {
	kases := []struct {
		colStr string
		fields []string
	}{
		{
			colStr: "`id` INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL",
			fields: []string{
				"`id`", "INTEGER", "PRIMARY", "KEY", "AUTOINCREMENT", "NOT", "NULL",
			},
		},
		{
			colStr: "`created` DATETIME DEFAULT '2006-01-02 15:04:05' NULL",
			fields: []string{
				"`created`", "DATETIME", "DEFAULT", "'2006-01-02 15:04:05'", "NULL",
			},
		},
		{
			colStr: `    id               INTEGER           not null
primary key autoincrement`,
			fields: []string{
				"id", "INTEGER", "not", "null", "primary", "key", "autoincrement",
			},
		},
	}

	for _, kase := range kases {
		assert.EqualValues(t, kase.fields, splitColStr(kase.colStr))
	}
}

func TestSQLiteGetColumnsTablePrimaryKey(t *testing.T) {
	const multiLine = `CREATE TABLE "example" (
  "id" TEXT NOT NULL,
  "created_at" DATETIME,
  "updated_at" DATETIME,
  "name" TEXT NOT NULL,
  "age" INTEGER,
  PRIMARY KEY ("id")
);`
	allCols := []string{"id", "created_at", "updated_at", "name", "age"}

	kases := []struct {
		name string
		ddl  string
		cols []string
		pks  []string
	}{
		{"multi-line", multiLine, allCols, []string{"id"}},
		{"mixed case", strings.ReplaceAll(multiLine, "PRIMARY KEY", "Primary key"), allCols, []string{"id"}},
		{"multi-line CRLF", strings.ReplaceAll(multiLine, "\n", "\r\n"), allCols, []string{"id"}},
		{
			"single line",
			`CREATE TABLE "example" ("id" TEXT NOT NULL,  "created_at" DATETIME,  "updated_at" DATETIME,  "name" TEXT NOT NULL, "age" INTEGER,PRIMARY KEY ("id"));`,
			allCols,
			[]string{"id"},
		},
		{
			"single line backquoted composite",
			"CREATE TABLE `example` (`a` INTEGER NOT NULL, `b` TEXT NOT NULL, `c` TEXT NULL, PRIMARY KEY ( `a`,`b` ))",
			[]string{"a", "b", "c"},
			[]string{"a", "b"},
		},
		{
			"composite in key order with spaces and tabs",
			"CREATE TABLE example (\n\t\"a\" INTEGER NOT NULL,\n\t\"b\" TEXT NOT NULL,\n\t\"c\" TEXT,\n\tPRIMARY KEY\t( \"c\" ,\n\t\t\"a\"\n\t)\n\t \n)",
			[]string{"a", "b", "c"},
			[]string{"a", "c"},
		},
		{
			"whitespace between keywords",
			"CREATE TABLE example (\n  [a] INTEGER,\n  b TEXT,\n  PRIMARY\n  KEY([a], b)\n)",
			[]string{"a", "b"},
			[]string{"a", "b"},
		},
		{
			"column name starting with PRIMARY",
			"CREATE TABLE example (\n  PRIMARY_KEY INTEGER,\n  b TEXT,\n  PRIMARY KEY (PRIMARY_KEY)\n)",
			[]string{"PRIMARY_KEY", "b"},
			[]string{"PRIMARY_KEY"},
		},
		{
			"no table primary key",
			"CREATE TABLE example (\n  a INTEGER PRIMARY KEY,\n  b DECIMAL(10, 2)\n)",
			[]string{"a", "b"},
			[]string{"a"},
		},
	}

	for _, kase := range kases {
		t.Run(kase.name, func(t *testing.T) {
			db, err := core.Open("sqlite", ":memory:")
			if !assert.NoError(t, err) {
				return
			}
			defer db.Close()
			// every connection to :memory: is a separate database
			db.SetMaxOpenConns(1)

			ctx := context.Background()
			_, err = db.ExecContext(ctx, kase.ddl)
			if !assert.NoError(t, err) {
				return
			}

			colSeq, cols, err := (&sqlite3{}).GetColumns(db, ctx, "example")
			assert.NoError(t, err)
			assert.Equal(t, kase.cols, colSeq)
			assert.Len(t, cols, len(kase.cols))

			var pks []string
			for _, name := range colSeq {
				if cols[name].IsPrimaryKey {
					pks = append(pks, name)
				}
			}
			assert.Equal(t, kase.pks, pks)
		})
	}
}
