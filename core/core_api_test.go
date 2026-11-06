// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"xorm.io/xorm/contexts"
)

type apiUser struct {
	ID   int64  `db:"id"`
	Name string `db:"name"`
	Age  int    `db:"age"`
}

type countHook struct {
	before, after int
	beforeErr     error
}

func (h *countHook) BeforeProcess(c *contexts.ContextHook) (context.Context, error) {
	h.before++
	return c.Ctx, h.beforeErr
}

func (h *countHook) AfterProcess(c *contexts.ContextHook) error {
	h.after++
	return nil
}

func newAPIDB(t *testing.T) *DB {
	t.Helper()
	db, err := Open("sqlite3", filepath.Join(t.TempDir(), "api.db"))
	assert.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec("CREATE TABLE apiuser (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, age INTEGER)")
	assert.NoError(t, err)
	for i, n := range []string{"alice", "bob", "carol"} {
		_, err = db.Exec("INSERT INTO apiuser (name, age) VALUES (?, ?)", n, 20+i)
		assert.NoError(t, err)
	}
	return db
}

func TestDBQueryVariants(t *testing.T) {
	db := newAPIDB(t)
	ctx := context.Background()

	rows, err := db.Query("SELECT id, name, age FROM apiuser ORDER BY id")
	assert.NoError(t, err)
	var users []apiUser
	for rows.Next() {
		var u apiUser
		assert.NoError(t, rows.ScanStructByIndex(&u))
		users = append(users, u)
	}
	assert.NoError(t, rows.Close())
	assert.Len(t, users, 3)
	assert.Equal(t, "bob", users[1].Name)

	rows, err = db.QueryContext(ctx, "SELECT id, name FROM apiuser WHERE id=?", 2)
	assert.NoError(t, err)
	all, err := rows.ToMapString()
	assert.NoError(t, err)
	assert.NoError(t, rows.Close())
	assert.Equal(t, []map[string]string{{"id": "2", "name": "bob"}}, all)

	// named parameters
	rows, err = db.QueryMap("SELECT name FROM apiuser WHERE id=?id", &map[string]any{"id": 3})
	assert.NoError(t, err)
	assert.True(t, rows.Next())
	var name string
	assert.NoError(t, rows.Scan(&name))
	assert.Equal(t, "carol", name)
	assert.NoError(t, rows.Close())

	rows, err = db.QueryStructContext(ctx, "SELECT name FROM apiuser WHERE id=?ID", &struct{ ID int }{1})
	assert.NoError(t, err)
	assert.True(t, rows.Next())
	assert.NoError(t, rows.Scan(&name))
	assert.Equal(t, "alice", name)
	assert.NoError(t, rows.Close())

	rows, err = db.QueryStruct("SELECT name FROM apiuser WHERE id=?ID", &struct{ ID int }{2})
	assert.NoError(t, err)
	assert.NoError(t, rows.Close())

	// errors
	_, err = db.Query("SELECT * FROM missing_table")
	assert.Error(t, err)
	_, err = db.QueryMap("SELECT ?id", map[string]any{"id": 1})
	assert.ErrorIs(t, err, ErrNoMapPointer)
	_, err = db.QueryStruct("SELECT ?id", 1)
	assert.Error(t, err)
}

func TestDBQueryRowVariants(t *testing.T) {
	db := newAPIDB(t)
	ctx := context.Background()

	var name string
	assert.NoError(t, db.QueryRow("SELECT name FROM apiuser WHERE id=?", 1).Scan(&name))
	assert.Equal(t, "alice", name)
	assert.NoError(t, db.QueryRowContext(ctx, "SELECT name FROM apiuser WHERE id=?", 2).Scan(&name))
	assert.Equal(t, "bob", name)

	assert.NoError(t, db.QueryRowMap("SELECT name FROM apiuser WHERE id=?id", &map[string]any{"id": 3}).Scan(&name))
	assert.Equal(t, "carol", name)
	assert.NoError(t, db.QueryRowMapContext(ctx, "SELECT name FROM apiuser WHERE id=?id", &map[string]any{"id": 1}).Scan(&name))
	assert.Equal(t, "alice", name)

	assert.NoError(t, db.QueryRowStruct("SELECT name FROM apiuser WHERE id=?ID", &struct{ ID int }{2}).Scan(&name))
	assert.Equal(t, "bob", name)
	assert.NoError(t, db.QueryRowStructContext(ctx, "SELECT name FROM apiuser WHERE id=?ID", &struct{ ID int }{3}).Scan(&name))
	assert.Equal(t, "carol", name)

	// no rows
	assert.ErrorIs(t, db.QueryRow("SELECT name FROM apiuser WHERE id=99").Scan(&name), sql.ErrNoRows)
	// deferred error
	err := db.QueryRowMap("SELECT 1", map[string]any{}).Scan(&name)
	assert.ErrorIs(t, err, ErrNoMapPointer)
	_, err = ErrorRow(errors.New("boom")).Columns()
	assert.EqualError(t, err, "boom")
	assert.EqualError(t, ErrorRow(errors.New("boom")).ScanSlice(&[]any{}), "boom")
	assert.EqualError(t, ErrorRow(errors.New("boom")).ScanMap(&map[string]string{}), "boom")
	assert.EqualError(t, ErrorRow(errors.New("boom")).ScanStructByName(&apiUser{}), "boom")
	assert.EqualError(t, ErrorRow(errors.New("boom")).ScanStructByIndex(&apiUser{}), "boom")
	_, err = ErrorRow(errors.New("boom")).ToMapString()
	assert.EqualError(t, err, "boom")
}

func TestRowScanKinds(t *testing.T) {
	db := newAPIDB(t)
	q := "SELECT id, name, age FROM apiuser WHERE id=2"

	cols, err := db.QueryRow(q).Columns()
	assert.NoError(t, err)
	assert.Equal(t, []string{"id", "name", "age"}, cols)

	var u apiUser
	assert.NoError(t, db.QueryRow(q).ScanStructByIndex(&u))
	assert.Equal(t, apiUser{2, "bob", 21}, u)

	var u2 struct {
		Id   int64
		Name string
		Age  int
	}
	assert.NoError(t, db.QueryRow(q).ScanStructByName(&u2))
	assert.Equal(t, "bob", u2.Name)
	assert.Equal(t, int64(2), u2.Id)

	// columns without a matching field are skipped instead of panicking
	var partial struct{ Name string }
	assert.NoError(t, db.QueryRow(q).ScanStructByName(&partial))
	assert.Equal(t, "bob", partial.Name)

	// slice shorter than the columns grows
	s := make([]any, 0)
	assert.NoError(t, db.QueryRow(q).ScanSlice(&s))
	var s2 = make([]int64, 3)
	assert.NoError(t, db.QueryRow("SELECT 1, 2, 3").ScanSlice(&s2))
	assert.Equal(t, []int64{1, 2, 3}, s2)

	m := map[string]string{}
	assert.NoError(t, db.QueryRow(q).ScanMap(&m))
	assert.Equal(t, map[string]string{"id": "2", "name": "bob", "age": "21"}, m)

	ms, err := db.QueryRow(q).ToMapString()
	assert.NoError(t, err)
	assert.Equal(t, m, ms)

	// RawBytes are not allowed
	var rb sql.RawBytes
	assert.Error(t, db.QueryRow(q).Scan(&rb))

	// no row
	none := "SELECT id FROM apiuser WHERE id=99"
	assert.ErrorIs(t, db.QueryRow(none).ScanStructByIndex(&u), sql.ErrNoRows)
	assert.ErrorIs(t, db.QueryRow(none).ScanStructByName(&u), sql.ErrNoRows)
	assert.ErrorIs(t, db.QueryRow(none).ScanSlice(&s), sql.ErrNoRows)
	assert.ErrorIs(t, db.QueryRow(none).ScanMap(&m), sql.ErrNoRows)
}

func TestRowsScanErrors(t *testing.T) {
	db := newAPIDB(t)
	rows, err := db.Query("SELECT id, name, age FROM apiuser")
	assert.NoError(t, err)
	defer rows.Close()
	assert.True(t, rows.Next())

	assert.Error(t, rows.ScanStructByIndex())
	assert.Error(t, rows.ScanStructByIndex(apiUser{}))
	assert.Error(t, rows.ScanStructByIndex(new(int)))
	assert.Error(t, rows.ScanSlice(apiUser{}))
	assert.Error(t, rows.ScanSlice(new(int)))
	assert.Error(t, rows.ScanMap(new(int)))
	assert.Error(t, rows.ScanMap(map[string]string{}))
	assert.Error(t, rows.ScanStructByName(apiUser{}))
	assert.Error(t, rows.ScanStructByName(new(int)))
}

func TestStmtVariants(t *testing.T) {
	db := newAPIDB(t)
	ctx := context.Background()

	ins, err := db.Prepare("INSERT INTO apiuser (name, age) VALUES (?, ?)")
	assert.NoError(t, err)
	_, err = ins.Exec("dave", 40)
	assert.NoError(t, err)
	_, err = ins.ExecContext(ctx, "erin", 41)
	assert.NoError(t, err)
	assert.NoError(t, ins.Close())

	insMap, err := db.PrepareContext(ctx, "INSERT INTO apiuser (name, age) VALUES (?name, ?age)")
	assert.NoError(t, err)
	_, err = insMap.ExecMap(&map[string]any{"name": "frank", "age": 42})
	assert.NoError(t, err)
	_, err = insMap.ExecMapContext(ctx, &map[string]any{"name": "gina", "age": 43})
	assert.NoError(t, err)
	_, err = insMap.ExecMap(map[string]any{})
	assert.Error(t, err)
	assert.NoError(t, insMap.Close())

	insStruct, err := db.Prepare("INSERT INTO apiuser (name, age) VALUES (?Name, ?Age)")
	assert.NoError(t, err)
	type nameAge struct {
		Name string
		Age  int
	}
	_, err = insStruct.ExecStruct(&nameAge{"hank", 44})
	assert.NoError(t, err)
	_, err = insStruct.ExecStructContext(ctx, &nameAge{"ivy", 45})
	assert.NoError(t, err)
	_, err = insStruct.ExecStruct(nameAge{})
	assert.Error(t, err)
	assert.NoError(t, insStruct.Close())

	var count int
	assert.NoError(t, db.QueryRow("SELECT count(*) FROM apiuser").Scan(&count))
	assert.Equal(t, 9, count)

	sel, err := db.Prepare("SELECT name FROM apiuser WHERE id=?")
	assert.NoError(t, err)
	var name string
	assert.NoError(t, sel.QueryRow(1).Scan(&name))
	assert.Equal(t, "alice", name)
	assert.NoError(t, sel.QueryRowContext(ctx, 2).Scan(&name))
	assert.Equal(t, "bob", name)
	rows, err := sel.Query(3)
	assert.NoError(t, err)
	assert.True(t, rows.Next())
	assert.NoError(t, rows.Close())
	rows, err = sel.QueryContext(ctx, 3)
	assert.NoError(t, err)
	assert.NoError(t, rows.Close())
	assert.NoError(t, sel.Close())

	selMap, err := db.Prepare("SELECT name FROM apiuser WHERE id=?id")
	assert.NoError(t, err)
	rows, err = selMap.QueryMap(&map[string]any{"id": 1})
	assert.NoError(t, err)
	assert.NoError(t, rows.Close())
	rows, err = selMap.QueryMapContext(ctx, &map[string]any{"id": 1})
	assert.NoError(t, err)
	assert.NoError(t, rows.Close())
	assert.NoError(t, selMap.QueryRowMap(&map[string]any{"id": 2}).Scan(&name))
	assert.Equal(t, "bob", name)
	assert.NoError(t, selMap.QueryRowMapContext(ctx, &map[string]any{"id": 3}).Scan(&name))
	assert.Equal(t, "carol", name)
	_, err = selMap.QueryMap(map[string]any{})
	assert.Error(t, err)
	assert.Error(t, selMap.QueryRowMap(map[string]any{}).Scan(&name))
	assert.NoError(t, selMap.Close())

	selStruct, err := db.Prepare("SELECT name FROM apiuser WHERE id=?ID")
	assert.NoError(t, err)
	rows, err = selStruct.QueryStruct(&struct{ ID int }{1})
	assert.NoError(t, err)
	assert.NoError(t, rows.Close())
	rows, err = selStruct.QueryStructContext(ctx, &struct{ ID int }{1})
	assert.NoError(t, err)
	assert.NoError(t, rows.Close())
	assert.NoError(t, selStruct.QueryRowStruct(&struct{ ID int }{2}).Scan(&name))
	assert.Equal(t, "bob", name)
	assert.NoError(t, selStruct.QueryRowStructContext(ctx, &struct{ ID int }{3}).Scan(&name))
	assert.Equal(t, "carol", name)
	_, err = selStruct.QueryStruct(1)
	assert.Error(t, err)
	assert.Error(t, selStruct.QueryRowStruct(1).Scan(&name))
	assert.NoError(t, selStruct.Close())

	_, err = db.Prepare("SELECT * FROM missing")
	assert.Error(t, err)
}

func TestTxVariants(t *testing.T) {
	db := newAPIDB(t)
	ctx := context.Background()

	tx, err := db.Begin()
	assert.NoError(t, err)
	_, err = tx.Exec("INSERT INTO apiuser (name, age) VALUES (?, ?)", "t1", 1)
	assert.NoError(t, err)
	_, err = tx.ExecContext(ctx, "INSERT INTO apiuser (name, age) VALUES (?, ?)", "t2", 2)
	assert.NoError(t, err)
	_, err = tx.ExecMap("INSERT INTO apiuser (name, age) VALUES (?name, ?age)", &map[string]any{"name": "t3", "age": 3})
	assert.NoError(t, err)
	_, err = tx.ExecMapContext(ctx, "INSERT INTO apiuser (name, age) VALUES (?name, ?age)", &map[string]any{"name": "t4", "age": 4})
	assert.NoError(t, err)
	type nameAge struct {
		Name string
		Age  int
	}
	_, err = tx.ExecStruct("INSERT INTO apiuser (name, age) VALUES (?Name, ?Age)", &nameAge{"t5", 5})
	assert.NoError(t, err)
	_, err = tx.ExecStructContext(ctx, "INSERT INTO apiuser (name, age) VALUES (?Name, ?Age)", &nameAge{"t6", 6})
	assert.NoError(t, err)
	_, err = tx.ExecMap("x", map[string]any{})
	assert.Error(t, err)
	_, err = tx.ExecStruct("x", 1)
	assert.Error(t, err)

	var name string
	assert.NoError(t, tx.QueryRow("SELECT name FROM apiuser WHERE name=?", "t1").Scan(&name))
	assert.NoError(t, tx.QueryRowContext(ctx, "SELECT name FROM apiuser WHERE name=?", "t2").Scan(&name))
	assert.NoError(t, tx.QueryRowMap("SELECT name FROM apiuser WHERE name=?name", &map[string]any{"name": "t3"}).Scan(&name))
	assert.NoError(t, tx.QueryRowMapContext(ctx, "SELECT name FROM apiuser WHERE name=?name", &map[string]any{"name": "t4"}).Scan(&name))
	assert.NoError(t, tx.QueryRowStruct("SELECT name FROM apiuser WHERE name=?Name", &nameAge{Name: "t5"}).Scan(&name))
	assert.NoError(t, tx.QueryRowStructContext(ctx, "SELECT name FROM apiuser WHERE name=?Name", &nameAge{Name: "t6"}).Scan(&name))

	rows, err := tx.Query("SELECT 1")
	assert.NoError(t, err)
	assert.NoError(t, rows.Close())
	rows, err = tx.QueryContext(ctx, "SELECT 1")
	assert.NoError(t, err)
	assert.NoError(t, rows.Close())
	rows, err = tx.QueryMap("SELECT ?a", &map[string]any{"a": 1})
	assert.NoError(t, err)
	assert.NoError(t, rows.Close())
	rows, err = tx.QueryMapContext(ctx, "SELECT ?a", &map[string]any{"a": 1})
	assert.NoError(t, err)
	assert.NoError(t, rows.Close())
	rows, err = tx.QueryStruct("SELECT ?Age", &nameAge{Age: 1})
	assert.NoError(t, err)
	assert.NoError(t, rows.Close())
	rows, err = tx.QueryStructContext(ctx, "SELECT ?Age", &nameAge{Age: 1})
	assert.NoError(t, err)
	assert.NoError(t, rows.Close())
	_, err = tx.QueryMap("SELECT 1", map[string]any{})
	assert.Error(t, err)
	_, err = tx.QueryStruct("SELECT ?x", 1)
	assert.Error(t, err)

	stmt, err := tx.Prepare("SELECT count(*) FROM apiuser")
	assert.NoError(t, err)
	var n int
	assert.NoError(t, stmt.QueryRow().Scan(&n))
	assert.Equal(t, 9, n)
	stmt2 := tx.Stmt(stmt)
	assert.NoError(t, stmt2.QueryRow().Scan(&n))
	stmt3 := tx.StmtContext(ctx, stmt)
	assert.NoError(t, stmt3.QueryRow().Scan(&n))
	stmt4, err := tx.PrepareContext(ctx, "SELECT 1")
	assert.NoError(t, err)
	assert.NoError(t, stmt4.Close())
	_, err = tx.Prepare("SELECT * FROM missing")
	assert.Error(t, err)

	assert.NoError(t, tx.Rollback())
	assert.NoError(t, db.QueryRow("SELECT count(*) FROM apiuser").Scan(&n))
	assert.Equal(t, 3, n)

	tx, err = db.BeginTx(ctx, nil)
	assert.NoError(t, err)
	_, err = tx.Exec("INSERT INTO apiuser (name, age) VALUES (?, ?)", "kept", 9)
	assert.NoError(t, err)
	assert.NoError(t, tx.Commit())
	assert.NoError(t, db.QueryRow("SELECT count(*) FROM apiuser").Scan(&n))
	assert.Equal(t, 4, n)
}

func TestExecMapStructContext(t *testing.T) {
	db := newAPIDB(t)
	ctx := context.Background()
	_, err := db.ExecMapContext(ctx, "UPDATE apiuser SET age=?age WHERE id=?id", &map[string]any{"age": 99, "id": 1})
	assert.NoError(t, err)
	_, err = db.ExecStructContext(ctx, "UPDATE apiuser SET age=?Age WHERE id=?ID", &struct{ Age, ID int }{77, 2})
	assert.NoError(t, err)
	_, err = db.ExecStruct("UPDATE apiuser SET age=?Age WHERE id=?ID", &struct{ Age, ID int }{66, 3})
	assert.NoError(t, err)
	_, err = db.ExecMap("UPDATE apiuser SET age=?age", map[string]any{"age": 1})
	assert.ErrorIs(t, err, ErrNoMapPointer)

	var ages []int
	rows, err := db.Query("SELECT age FROM apiuser ORDER BY id")
	assert.NoError(t, err)
	for rows.Next() {
		var a int
		assert.NoError(t, rows.Scan(&a))
		ages = append(ages, a)
	}
	assert.NoError(t, rows.Close())
	assert.Equal(t, []int{99, 77, 66}, ages)
}

func TestHooks(t *testing.T) {
	db := newAPIDB(t)
	h := &countHook{}
	db.AddHook(h)

	_, err := db.ExecContext(context.Background(), "UPDATE apiuser SET age=1")
	assert.NoError(t, err)
	_, err = db.ExecContext(context.Background(), "UPDATE apiuser SET age=2")
	assert.NoError(t, err)
	assert.Equal(t, 2, h.before)
	assert.Equal(t, 2, h.after)

	// failures in BeforeProcess abort the statement
	h.beforeErr = errors.New("denied")
	_, err = db.ExecContext(context.Background(), "UPDATE apiuser SET age=3")
	assert.ErrorIs(t, err, h.beforeErr)

	// transactions run the hooks too
	h.beforeErr = nil
	tx, err := db.Begin()
	assert.NoError(t, err)
	before := h.before
	_, err = tx.ExecContext(context.Background(), "UPDATE apiuser SET age=3")
	assert.NoError(t, err)
	assert.Equal(t, before+1, h.before)
	h.beforeErr = errors.New("denied")
	_, err = tx.ExecContext(context.Background(), "UPDATE apiuser SET age=4")
	assert.ErrorIs(t, err, h.beforeErr)
	h.beforeErr = nil
	assert.NoError(t, tx.Rollback())
}

func TestFromDBAndLogging(t *testing.T) {
	raw, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "x.db"))
	assert.NoError(t, err)
	defer raw.Close()
	db := FromDB(raw)
	assert.NotNil(t, db.Mapper)
	assert.NoError(t, db.Ping())

	_, err = Open("no_such_driver", "x")
	assert.Error(t, err)

	// with SQL logging on, queries still work
	db.Logger = &testLogger{showSQL: true}
	assert.True(t, db.NeedLogSQL(context.Background()))
	_, err = db.ExecContext(context.Background(), "CREATE TABLE l (a INTEGER)")
	assert.NoError(t, err)
	rows, err := db.QueryContext(context.Background(), "SELECT * FROM l")
	assert.NoError(t, err)
	assert.NoError(t, rows.Close())
	_, err = db.ExecContext(context.Background(), "BAD SQL")
	assert.Error(t, err)

	tx, err := db.Begin()
	assert.NoError(t, err)
	rows, err = tx.QueryContext(context.Background(), "SELECT * FROM l")
	assert.NoError(t, err)
	assert.NoError(t, rows.Close())
	_, err = tx.QueryContext(context.Background(), "BAD SQL")
	assert.Error(t, err)
	assert.NoError(t, tx.Rollback())

	r := NewRow(nil, errors.New("e"))
	assert.EqualError(t, r.Scan(), "e")
}

func TestNullTimeScan(t *testing.T) {
	var nt NullTime
	assert.NoError(t, nt.Scan(nil))
	v, err := nt.Value()
	assert.NoError(t, err)
	assert.Nil(t, v)

	assert.NoError(t, nt.Scan("2024-01-02 03:04:05"))
	v, err = nt.Value()
	assert.NoError(t, err)
	assert.Equal(t, "2024-01-02 03:04:05", v)

	assert.NoError(t, nt.Scan([]byte("2025-01-02 03:04:05")))
	v, _ = nt.Value()
	assert.Equal(t, "2025-01-02 03:04:05", v)

	assert.NoError(t, nt.Scan(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)))
	v, _ = nt.Value()
	assert.Equal(t, "2026-01-02 03:04:05", v)

	assert.Error(t, nt.Scan(int64(1700000000)))
	assert.Error(t, nt.Scan("not-a-time"))
	assert.Error(t, nt.Scan([]byte("not-a-time")))

	assert.NoError(t, EmptyScanner{}.Scan(1))
}
