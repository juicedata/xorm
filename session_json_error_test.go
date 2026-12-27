// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"encoding/json"
	"errors"
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"

	internaljson "xorm.io/xorm/internal/json"
)

var errJSONTestCustom = errors.New("custom decode failed")

type jsonTestConversion struct{}

func (*jsonTestConversion) FromDB([]byte) error   { return errJSONTestCustom }
func (*jsonTestConversion) ToDB() ([]byte, error) { return nil, nil }

type jsonTestScanner []string

func (*jsonTestScanner) Scan(any) error { return errJSONTestCustom }

type jsonTestObject struct {
	Age int `json:"age"`
}

type jsonErrorRow struct {
	ID      int64 `xorm:"pk 'id'"`
	Names   []string
	Ptr     *[]string
	Attrs   map[string]int
	Tagged  *jsonTestObject `xorm:"json 'tagged_col'"`
	Bytes   []byte          `xorm:"text"`
	Array   [2]byte         `xorm:"text"`
	Count   int
	Custom  jsonTestConversion
	Scanned jsonTestScanner
}

func (jsonErrorRow) TableName() string { return "json_rows" }

func newJSONErrorEngine(t *testing.T) *Engine {
	t.Helper()
	// The assertions below rely on encoding/json error types.
	oldHandler := internaljson.DefaultJSONHandler
	SetDefaultJSONHandler(internaljson.StdJSON{})
	t.Cleanup(func() { SetDefaultJSONHandler(oldHandler) })

	e, err := NewEngine("sqlite3", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { e.Close() })
	e.SetMaxOpenConns(1)
	_, err = e.Exec(`CREATE TABLE json_rows (id INTEGER PRIMARY KEY, names TEXT, ptr TEXT, attrs TEXT,
		tagged_col TEXT, bytes TEXT, array TEXT, count TEXT, custom TEXT, scanned TEXT)`)
	require.NoError(t, err)
	return e
}

// readJSONRow reads the stored row through both Get and Find.
func readJSONRow(t *testing.T, e *Engine, check func(t *testing.T, row *jsonErrorRow, err error)) {
	t.Helper()
	t.Run("Get", func(t *testing.T) {
		var row jsonErrorRow
		_, err := e.ID(1).Get(&row)
		check(t, &row, err)
	})
	t.Run("Find", func(t *testing.T) {
		var rows []jsonErrorRow
		err := e.Find(&rows)
		if err != nil {
			check(t, nil, err)
			return
		}
		require.Len(t, rows, 1)
		check(t, &rows[0], nil)
	})
}

func TestJSONDecodeErrorContext(t *testing.T) {
	for _, column := range []string{"names", "ptr", "attrs", "tagged_col", "bytes", "array"} {
		t.Run(column, func(t *testing.T) {
			e := newJSONErrorEngine(t)
			_, err := e.Exec("INSERT INTO json_rows (id, "+column+") VALUES (1, ?)", `[hidden-value"]`)
			require.NoError(t, err)
			readJSONRow(t, e, func(t *testing.T, _ *jsonErrorRow, err error) {
				var syntaxErr *json.SyntaxError
				require.ErrorAs(t, err, &syntaxErr)
				require.EqualError(t, err, "decode JSON of column json_rows."+column+": "+syntaxErr.Error())
				require.NotContains(t, err.Error(), "hidden-value")
			})
		})
	}
}

func TestJSONDecodeTypeErrorContext(t *testing.T) {
	for column, value := range map[string]string{"attrs": `{"a":"hidden-value"}`, "tagged_col": `{"age":"hidden-value"}`} {
		t.Run(column, func(t *testing.T) {
			e := newJSONErrorEngine(t)
			_, err := e.Exec("INSERT INTO json_rows (id, "+column+") VALUES (1, ?)", value)
			require.NoError(t, err)
			readJSONRow(t, e, func(t *testing.T, _ *jsonErrorRow, err error) {
				var typeErr *json.UnmarshalTypeError
				require.ErrorAs(t, err, &typeErr)
				require.ErrorContains(t, err, "json_rows."+column)
				require.NotContains(t, err.Error(), "hidden-value")
			})
		})
	}
}

func TestJSONDecodeValidData(t *testing.T) {
	e := newJSONErrorEngine(t)
	_, err := e.Exec(`INSERT INTO json_rows (id, names, ptr, attrs, tagged_col, bytes, array)
		VALUES (1, '["a","b"]', '["c"]', '{"k":1}', '{"age":3}', '"aGk="', '[4,5]')`)
	require.NoError(t, err)
	readJSONRow(t, e, func(t *testing.T, row *jsonErrorRow, err error) {
		require.NoError(t, err)
		require.Equal(t, &jsonErrorRow{
			ID: 1, Names: []string{"a", "b"}, Ptr: &[]string{"c"}, Attrs: map[string]int{"k": 1},
			Tagged: &jsonTestObject{Age: 3}, Bytes: []byte("hi"), Array: [2]byte{4, 5},
		}, row)
	})
}

func TestNonJSONDecodeErrorsUnchanged(t *testing.T) {
	for column, want := range map[string]string{
		"count":   "converting driver.Value type string to a int: invalid syntax",
		"custom":  errJSONTestCustom.Error(),
		"scanned": errJSONTestCustom.Error(),
	} {
		t.Run(column, func(t *testing.T) {
			e := newJSONErrorEngine(t)
			_, err := e.Exec("INSERT INTO json_rows (id, " + column + ") VALUES (1, 'oops')")
			require.NoError(t, err)
			readJSONRow(t, e, func(t *testing.T, _ *jsonErrorRow, err error) {
				require.EqualError(t, err, want)
			})
		})
	}
}
