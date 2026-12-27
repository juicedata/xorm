// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dialects

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
	"xorm.io/xorm/core"
	"xorm.io/xorm/schemas"
)

// oracleCatalogQueryer runs Oracle catalog queries on SQLite. Only the bind
// marker is rewritten, :1 is a named parameter in SQLite.
type oracleCatalogQueryer struct {
	*core.DB
}

func (q oracleCatalogQueryer) QueryContext(ctx context.Context, query string, args ...any) (*core.Rows, error) {
	return q.DB.QueryContext(ctx, strings.ReplaceAll(query, ":1", "?1"), args...)
}

// TestOracleGetIndexesHiddenColumns runs the real GetIndexes query against an
// in-memory SQLite stand-in for the Oracle catalog. Function-based and DESC
// index keys are stored there as hidden SYS_NC columns. Such an index can't be
// described by its columns, so it must be left out as a whole.
func TestOracleGetIndexesHiddenColumns(t *testing.T) {
	db, err := core.Open("sqlite", ":memory:")
	require.NoError(t, err)
	defer db.Close()
	// every connection has its own in-memory database
	db.SetMaxOpenConns(1)

	for _, s := range []string{
		"CREATE TABLE user_indexes (index_name TEXT, table_name TEXT, uniqueness TEXT)",
		"CREATE TABLE user_ind_columns (index_name TEXT, table_name TEXT, column_name TEXT, column_position INTEGER)",
		"CREATE TABLE user_tab_cols (table_name TEXT, column_name TEXT, hidden_column TEXT)",
		"CREATE TABLE user_constraints (index_name TEXT, constraint_type TEXT)",
		`INSERT INTO user_tab_cols VALUES
			('USER', 'ID', 'NO'), ('USER', 'A', 'NO'), ('USER', 'B', 'NO'), ('USER', 'CODE', 'NO'),
			('USER', 'SYS_NC00005$', 'YES'), ('USER', 'SYS_NC00006$', 'YES'),
			('OTHER', 'A', 'YES'), ('OTHER', 'SYS_NC00005$', 'NO')`,
		`INSERT INTO user_indexes VALUES
			('IDX_USER_AB', 'USER', 'NONUNIQUE'), ('UQE_USER_CODE', 'USER', 'UNIQUE'),
			('IDX_USER_FUNC', 'USER', 'NONUNIQUE'), ('UQE_USER_FUNC', 'USER', 'UNIQUE'),
			('IDX_USER_MIXHEAD', 'USER', 'NONUNIQUE'), ('IDX_USER_MIXTAIL', 'USER', 'NONUNIQUE'),
			('SYS_C001', 'USER', 'UNIQUE'), ('SYS_C002', 'USER', 'UNIQUE'),
			('IDX_OTHER_A', 'OTHER', 'NONUNIQUE'), ('IDX_OTHER_NC', 'OTHER', 'NONUNIQUE')`,
		// the columns of IDX_USER_AB are stored in reverse to check the ordering
		`INSERT INTO user_ind_columns VALUES
			('IDX_USER_AB', 'USER', 'A', 2), ('IDX_USER_AB', 'USER', 'B', 1),
			('UQE_USER_CODE', 'USER', 'CODE', 1),
			('IDX_USER_FUNC', 'USER', 'SYS_NC00005$', 1),
			('UQE_USER_FUNC', 'USER', 'SYS_NC00006$', 1),
			('IDX_USER_MIXHEAD', 'USER', 'SYS_NC00005$', 1), ('IDX_USER_MIXHEAD', 'USER', 'A', 2),
			('IDX_USER_MIXTAIL', 'USER', 'A', 1), ('IDX_USER_MIXTAIL', 'USER', 'SYS_NC00005$', 2),
			('SYS_C001', 'USER', 'ID', 1), ('SYS_C002', 'USER', 'B', 1),
			('IDX_OTHER_A', 'OTHER', 'A', 1), ('IDX_OTHER_NC', 'OTHER', 'SYS_NC00005$', 1)`,
		"INSERT INTO user_constraints VALUES ('SYS_C001', 'P'), ('SYS_C002', 'U'), (NULL, 'C')",
	} {
		_, err = db.Exec(s)
		require.NoError(t, err)
	}

	d := openTestDialect(t, schemas.ORACLE)
	for _, tt := range []struct {
		table string
		want  map[string]*schemas.Index
	}{
		{"USER", map[string]*schemas.Index{
			"AB":   {IsRegular: true, Name: "AB", Type: schemas.IndexType, Cols: []string{"B", "A"}},
			"CODE": {IsRegular: true, Name: "CODE", Type: schemas.UniqueType, Cols: []string{"CODE"}},
		}},
		// the same column names have the opposite visibility in this table
		{"OTHER", map[string]*schemas.Index{
			"NC": {IsRegular: true, Name: "NC", Type: schemas.IndexType, Cols: []string{"SYS_NC00005$"}},
		}},
	} {
		t.Run(tt.table, func(t *testing.T) {
			indexes, err := d.GetIndexes(oracleCatalogQueryer{db}, context.Background(), tt.table)
			require.NoError(t, err)
			require.Equal(t, tt.want, indexes)
		})
	}
}
