// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tests

import (
	"fmt"
	"testing"

	"xorm.io/xorm/dialects"
	"xorm.io/xorm/schemas"

	"github.com/stretchr/testify/assert"
)

func skipUnlessMSSQL(t *testing.T) {
	t.Helper()
	assert.NoError(t, PrepareEngine())
	if testEngine.Dialect().URI().DBType != schemas.MSSQL {
		t.Skip("mssql only")
	}
}

// TestMSSQLColumnCommentLifecycle covers every path that writes a comment on
// mssql: CREATE TABLE, ADD COLUMN, update, and clearing (extended property
// dropped), without touching the type.
func TestMSSQLColumnCommentLifecycle(t *testing.T) {
	skipUnlessMSSQL(t)

	const tableName = "mssql_column_comment_lifecycle"
	dropTestTable(tableName)
	defer dropTestTable(tableName)

	type V1 struct {
		Id   int64  `xorm:"pk"`
		Name string `xorm:"VARCHAR(64) NOT NULL comment('the name')"`
		Note string `xorm:"VARCHAR(64)"`
	}
	// create table with a comment
	assert.NoError(t, testEngine.Table(tableName).Sync(new(V1)))
	assert.Equal(t, "the name", columnFromDBMetas(t, tableName, "name").Comment)
	assert.Equal(t, "", columnFromDBMetas(t, tableName, "note").Comment)

	type V2 struct {
		Id    int64  `xorm:"pk"`
		Name  string `xorm:"VARCHAR(64) NOT NULL comment('the new name')"`
		Note  string `xorm:"VARCHAR(64) comment('added later')"`
		Extra string `xorm:"VARCHAR(32) comment('new column')"`
	}
	// update a comment, add a comment to an existing column, add a commented column
	assert.NoError(t, testEngine.Table(tableName).Sync(new(V2)))
	assert.Equal(t, "the new name", columnFromDBMetas(t, tableName, "name").Comment)
	assert.Equal(t, "added later", columnFromDBMetas(t, tableName, "note").Comment)
	assert.Equal(t, "new column", columnFromDBMetas(t, tableName, "extra").Comment)

	// the comment-only sync must not alter the column definition
	assert.EqualValues(t, 64, columnFromDBMetas(t, tableName, "name").Length)
	assert.False(t, columnFromDBMetas(t, tableName, "name").Nullable)

	type V3 struct {
		Id    int64  `xorm:"pk"`
		Name  string `xorm:"VARCHAR(64) NOT NULL"`
		Note  string `xorm:"VARCHAR(64) comment('added later')"`
		Extra string `xorm:"VARCHAR(32) comment('new column')"`
	}
	// clearing a comment drops the property
	assert.NoError(t, testEngine.Table(tableName).Sync(new(V3)))
	assert.Equal(t, "", columnFromDBMetas(t, tableName, "name").Comment)
	assert.Equal(t, "added later", columnFromDBMetas(t, tableName, "note").Comment)

	// a second Sync is a no-op and reports no comment work
	recorder := captureWarnings(t)
	assert.NoError(t, testEngine.Table(tableName).Sync(new(V3)))
	assert.False(t, recorder.hasMessageContaining("comment"), "got: %v", recorder.messages())
}

// TestMSSQLColumnCommentReadsExternalProperty checks that a comment written
// outside xorm (SSMS / sp_addextendedproperty) is read back and, when it
// matches the struct, produces no change.
func TestMSSQLColumnCommentReadsExternalProperty(t *testing.T) {
	skipUnlessMSSQL(t)

	const tableName = "mssql_column_comment_external"
	dropTestTable(tableName)
	defer dropTestTable(tableName)

	_, err := testEngine.Exec(fmt.Sprintf("CREATE TABLE %s (id BIGINT NOT NULL PRIMARY KEY, title VARCHAR(64) NULL)", qualifiedTableName(tableName)))
	assert.NoError(t, err)
	_, err = testEngine.Exec(fmt.Sprintf(`DECLARE @s sysname = SCHEMA_NAME(); `+
		`EXEC sp_addextendedproperty @name = N'MS_Description', @value = N'external', `+
		`@level0type = N'SCHEMA', @level0name = @s, @level1type = N'TABLE', @level1name = N'%s', `+
		`@level2type = N'COLUMN', @level2name = N'title'`, tableName))
	assert.NoError(t, err)
	assertTableVisible(t, tableName)

	assert.Equal(t, "external", columnFromDBMetas(t, tableName, "title").Comment)

	type External struct {
		Id    int64  `xorm:"pk"`
		Title string `xorm:"VARCHAR(64) comment('external')"`
	}
	recorder := captureWarnings(t)
	assert.NoError(t, testEngine.Table(tableName).Sync(new(External)))
	assert.False(t, recorder.hasMessageContaining("db type is"), "got: %v", recorder.messages())
	assert.Equal(t, "external", columnFromDBMetas(t, tableName, "title").Comment)
}

// TestMSSQLColumnCommentQuoteRoundTrip runs the generated comment SQL for a
// comment containing quotes and reads it back.
func TestMSSQLColumnCommentQuoteRoundTrip(t *testing.T) {
	skipUnlessMSSQL(t)

	const tableName = "mssql_column_comment_quote"
	dropTestTable(tableName)
	defer dropTestTable(tableName)

	_, err := testEngine.Exec(fmt.Sprintf("CREATE TABLE %s (id BIGINT NOT NULL PRIMARY KEY, title VARCHAR(64) NULL)", qualifiedTableName(tableName)))
	assert.NoError(t, err)
	assertTableVisible(t, tableName)

	modifier, ok := testEngine.Dialect().(dialects.ColumnCommentModifier)
	if !assert.True(t, ok) {
		return
	}
	const comment = "it's a 'quoted' comment"
	_, err = testEngine.Exec(modifier.ModifyColumnCommentSQL(tableName, &schemas.Column{Name: "title", Comment: comment}))
	assert.NoError(t, err)
	assert.Equal(t, comment, columnFromDBMetas(t, tableName, "title").Comment)

	// running it again updates in place instead of failing on a duplicate property
	_, err = testEngine.Exec(modifier.ModifyColumnCommentSQL(tableName, &schemas.Column{Name: "title", Comment: "second"}))
	assert.NoError(t, err)
	assert.Equal(t, "second", columnFromDBMetas(t, tableName, "title").Comment)
}
