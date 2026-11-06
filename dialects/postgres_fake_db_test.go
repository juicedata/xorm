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

func TestPostgresGetTablesAndIndexes(t *testing.T) {
	d := openTestDialect(t, schemas.POSTGRES)

	q, state := newFakeQueryer(t, fakeResult{
		match: "pg_tables", cols: []string{"tablename"},
		rows: [][]driver.Value{{"user"}, {"log"}},
	})
	tables, err := d.GetTables(q, context.Background())
	assert.NoError(t, err)
	if assert.Len(t, tables, 2) {
		assert.Equal(t, "user", tables[0].Name)
		assert.Equal(t, "log", tables[1].Name)
	}
	// the default schema is used as a filter
	assert.Contains(t, state.queries[0], "WHERE schemaname = $1")

	idxQ, _ := newFakeQueryer(t, fakeResult{
		match: "pg_indexes", cols: []string{"indexname", "indexdef"},
		rows: [][]driver.Value{
			{"user_pkey", `CREATE UNIQUE INDEX user_pkey ON public."user" USING btree (id)`},
			{"IDX_user_name", `CREATE INDEX "IDX_user_name" ON public."user" USING btree (name, age DESC)`},
			{"UQE_user_email", `CREATE UNIQUE INDEX "UQE_user_email" ON public."user" USING btree (email)`},
			{"custom", `CREATE INDEX custom ON public."user" USING btree ("nick")`},
			{"user_oid_index", `CREATE INDEX user_oid_index ON public."user" USING btree (oid)`},
		},
	})
	indexes, err := d.GetIndexes(idxQ, context.Background(), "user")
	assert.NoError(t, err)
	assert.Len(t, indexes, 3)
	assert.Equal(t, []string{"name", "age"}, indexes["name"].Cols)
	assert.True(t, indexes["name"].IsRegular)
	assert.Equal(t, schemas.UniqueType, indexes["email"].Type)
	assert.Equal(t, []string{"nick"}, indexes["custom"].Cols)
	assert.False(t, indexes["custom"].IsRegular)
}

func TestPostgresIndexColNames(t *testing.T) {
	assert.Equal(t, []string{"a", "b"}, getIndexColName("CREATE INDEX i ON t USING btree (a, b DESC)"))
	assert.Equal(t, []string{"a"}, getIndexColName("CREATE INDEX i ON t (a)"))
}

func TestPostgresSchemaHandling(t *testing.T) {
	d := QueryDialect(schemas.POSTGRES)
	assert.NoError(t, d.Init(&URI{DBType: schemas.POSTGRES, DBName: "test", Schema: "myschema"}))

	q, state := newFakeQueryer(t, fakeResult{match: "pg_tables", cols: []string{"tablename"}, rows: [][]driver.Value{{"t"}}})
	ok, err := d.IsTableExist(q, context.Background(), "t")
	assert.NoError(t, err)
	assert.True(t, ok)
	assert.Contains(t, state.queries[0], "schemaname = $1 AND tablename = $2")

	tb, _, idx := sqlTestTable()
	create, _, err := d.CreateTableSQL(context.Background(), nil, tb, "user")
	assert.NoError(t, err)
	assert.Contains(t, create, `"myschema"."user"`)
	assert.Equal(t, `DROP INDEX "myschema"."IDX_user_n"`, d.DropIndexSQL("user", idx))
}
