// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"bufio"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
)

const importTestTable = "CREATE TABLE import_item (id INTEGER, name TEXT);"

func newImportTestEngine(t *testing.T) *Engine {
	t.Helper()
	e, err := NewEngine("sqlite3", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, e.Close()) })
	return e
}

func importedNames(t *testing.T, e *Engine) []string {
	t.Helper()
	var names []string
	require.NoError(t, e.SQL("SELECT name FROM import_item ORDER BY id").Find(&names))
	return names
}

func TestImportLongStatement(t *testing.T) {
	long := strings.Repeat("a;", bufio.MaxScanTokenSize)
	script := importTestTable +
		"INSERT INTO import_item VALUES (1, '" + long + "');\n" +
		"INSERT INTO import_item VALUES (2, 'after')"

	for name, r := range map[string]io.Reader{
		"full reads":  strings.NewReader(script),
		"short reads": iotest.OneByteReader(strings.NewReader(script)),
	} {
		t.Run(name, func(t *testing.T) {
			e := newImportTestEngine(t)
			results, err := e.Import(r)
			require.NoError(t, err)
			require.Len(t, results, 3)
			names := importedNames(t, e)
			require.Len(t, names, 2)
			require.True(t, names[0] == long, "long value was not imported intact")
			require.Equal(t, "after", names[1])
		})
	}
}

// A read ending inside a comment must not change how the statement is split.
func TestImportCommentAcrossReads(t *testing.T) {
	e := newImportTestEngine(t)
	results, err := e.Import(io.MultiReader(
		strings.NewReader(importTestTable+"INSERT INTO import_item VALUES (1, 'a\n;b' -- it"),
		strings.NewReader("'s; a comment\n);\nINSERT INTO import_item VALUES (2, 'after');"),
	))
	require.NoError(t, err)
	require.Len(t, results, 3)
	require.Equal(t, []string{"a\n;b", "after"}, importedNames(t, e))
}

func TestImportStatementTooLong(t *testing.T) {
	e := newImportTestEngine(t)
	s := e.NewSession()
	defer s.Close()
	results, err := s.importSQL(io.MultiReader(
		strings.NewReader(importTestTable+"INSERT INTO import_item VALUES (1, 'before');"),
		strings.NewReader(strings.Repeat(" ", 1025)),
		strings.NewReader(";INSERT INTO import_item VALUES (2, 'after');"),
	), 1024)
	require.ErrorIs(t, err, bufio.ErrTooLong)
	require.Len(t, results, 2)
	require.Equal(t, []string{"before"}, importedNames(t, e))
}

func TestImportReadError(t *testing.T) {
	readErr := errors.New("read failed")
	e := newImportTestEngine(t)
	results, err := e.Import(io.MultiReader(
		strings.NewReader(importTestTable+
			"INSERT INTO import_item VALUES (1, 'one');"+
			"INSERT INTO import_item VALUES (2, 'two');"+
			// Valid SQL on its own, but cut off before its WHERE clause.
			"DELETE FROM import_item"),
		iotest.ErrReader(readErr),
	))
	require.ErrorIs(t, err, readErr)
	require.Len(t, results, 3)
	require.Equal(t, []string{"one", "two"}, importedNames(t, e), "truncated statement must not run")
}
