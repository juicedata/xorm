// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tests

import (
	"testing"

	"github.com/stretchr/testify/require"
	"xorm.io/xorm/schemas"
)

func TestOracleHiddenIndexMetadata(t *testing.T) {
	require.NoError(t, PrepareEngine())
	if testEngine.Dialect().URI().DBType != schemas.ORACLE {
		t.Skip("requires Oracle function-based indexes")
	}

	_, err := testEngine.Exec("CREATE TABLE ISSUE642 (ID NUMBER(10) PRIMARY KEY, LABEL VARCHAR2(40))")
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = testEngine.Exec("DROP TABLE ISSUE642") })
	_, err = testEngine.Exec("CREATE INDEX ISSUE642_VISIBLE ON ISSUE642 (LABEL)")
	require.NoError(t, err)
	_, err = testEngine.Exec("CREATE INDEX ISSUE642_MIXED ON ISSUE642 (LOWER(LABEL), ID)")
	require.NoError(t, err)

	tables, err := testEngine.DBMetas()
	require.NoError(t, err)
	for _, table := range tables {
		if table.Name == "ISSUE642" {
			require.Len(t, table.Indexes, 1)
			require.Contains(t, table.Indexes, "ISSUE642_VISIBLE")
			require.Equal(t, []string{"LABEL"}, table.Indexes["ISSUE642_VISIBLE"].Cols)
			return
		}
	}
	t.Fatal("ISSUE642 not returned by DBMetas")
}
