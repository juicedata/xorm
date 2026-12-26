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

func TestOracleGetIndexesNames(t *testing.T) {
	tests := []struct {
		name       string
		indexName  string
		uniqueness string
		wantName   string
		wantType   int
		regular    bool
	}{
		{"regular index", "IDX_USER_NAME", "NONUNIQUE", "NAME", schemas.IndexType, true},
		{"regular unique", "UQE_USER_EMAIL", "UNIQUE", "EMAIL", schemas.UniqueType, true},
		{"regular one letter", "IDX_USER_N", "NONUNIQUE", "N", schemas.IndexType, true},
		{"quoted regular", `"IDX_USER_NAME" `, "NONUNIQUE", "NAME", schemas.IndexType, true},
		// these used to panic with slice bounds out of range
		{"index prefix and table only", "IDX_USER", "NONUNIQUE", "IDX_USER", schemas.IndexType, false},
		{"unique prefix and table only", "UQE_USER", "UNIQUE", "UQE_USER", schemas.UniqueType, false},
		// these used to lose their name or a part of it
		{"empty suffix", "IDX_USER_", "NONUNIQUE", "IDX_USER_", schemas.IndexType, false},
		{"one letter after table", "IDX_USER1", "NONUNIQUE", "IDX_USER1", schemas.IndexType, false},
		{"longer table name", "IDX_USERS_NAME", "NONUNIQUE", "IDX_USERS_NAME", schemas.IndexType, false},
		{"longer table name unique", "UQE_USERINFO_EMAIL", "UNIQUE", "UQE_USERINFO_EMAIL", schemas.UniqueType, false},
		// names which never matched the prefix
		{"manual", "MY_INDEX", "NONUNIQUE", "MY_INDEX", schemas.IndexType, false},
		{"manual short", "I", "NONUNIQUE", "I", schemas.IndexType, false},
		{"other table", "IDX_ORDER_NAME", "NONUNIQUE", "IDX_ORDER_NAME", schemas.IndexType, false},
		{"other case", "idx_USER_NAME", "NONUNIQUE", "idx_USER_NAME", schemas.IndexType, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := openTestDialect(t, schemas.ORACLE)
			q, _ := newFakeQueryer(t, fakeResult{
				match: "user_ind_columns",
				cols:  []string{"column_name", "uniqueness", "index_name"},
				rows: [][]driver.Value{
					{"A", tt.uniqueness, tt.indexName},
					{"B", tt.uniqueness, tt.indexName},
				},
			})

			indexes, err := d.GetIndexes(q, context.Background(), "USER")
			assert.NoError(t, err)
			assert.Equal(t, map[string]*schemas.Index{
				tt.wantName: {
					IsRegular: tt.regular,
					Name:      tt.wantName,
					Type:      tt.wantType,
					Cols:      []string{"A", "B"},
				},
			}, indexes)
		})
	}
}

// Sync drops the indexes it got from GetIndexes, so the statement has to name
// the index as it is in the database.
func TestOracleGetIndexesDropRoundTrip(t *testing.T) {
	d := openTestDialect(t, schemas.ORACLE)
	names := []string{"IDX_USER", "IDX_USER1", "IDX_USERS_NAME", "IDX_USER_NAME", "MY_INDEX"}
	rows := make([][]driver.Value, 0, len(names))
	want := make([]string, 0, len(names))
	for _, name := range names {
		rows = append(rows, []driver.Value{"A", "NONUNIQUE", name})
		want = append(want, `DROP INDEX "`+name+`"`)
	}
	q, _ := newFakeQueryer(t, fakeResult{
		match: "user_ind_columns",
		cols:  []string{"column_name", "uniqueness", "index_name"},
		rows:  rows,
	})

	indexes, err := d.GetIndexes(q, context.Background(), "USER")
	assert.NoError(t, err)
	got := make([]string, 0, len(indexes))
	for _, index := range indexes {
		got = append(got, d.DropIndexSQL("USER", index))
	}
	assert.ElementsMatch(t, want, got)
}
