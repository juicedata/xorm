// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"xorm.io/xorm/contexts"
)

type queryErrorHook struct {
	countHook
	err error
}

func (h *queryErrorHook) AfterProcess(c *contexts.ContextHook) error {
	h.after++
	return h.err
}

func TestQueryHookFailureReleasesRows(t *testing.T) {
	db := newAPIDB(t)
	hook := &queryErrorHook{err: errors.New("reject query result")}
	db.AddHook(hook)

	rows, err := db.Query("SELECT name FROM apiuser")
	require.ErrorIs(t, err, hook.err)
	require.Nil(t, rows)
	require.Zero(t, db.Stats().InUse)

	var name string
	err = db.QueryRow("SELECT name FROM apiuser").Scan(&name)
	require.ErrorIs(t, err, hook.err)
	require.Zero(t, db.Stats().InUse)

	// A hook failure must not mask an earlier database error.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = db.QueryRowContext(ctx, "SELECT name FROM apiuser").Scan(&name)
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, 3, hook.after)
}

func TestTransactionHookRejectionLeavesTransactionOpen(t *testing.T) {
	db := newAPIDB(t)
	denied := errors.New("denied")
	hook := &countHook{beforeErr: denied}
	db.AddHook(hook)
	tx, err := db.Begin()
	require.ErrorIs(t, err, denied)
	require.Nil(t, tx)
	require.Zero(t, db.Stats().InUse)

	hook.beforeErr = nil
	tx, err = db.Begin()
	require.NoError(t, err)
	defer tx.Tx.Rollback()
	_, err = tx.Exec("UPDATE apiuser SET age = 99 WHERE name = ?", "alice")
	require.NoError(t, err)
	after := hook.after
	hook.beforeErr = denied
	require.ErrorIs(t, tx.Commit(), denied)
	require.ErrorIs(t, tx.Rollback(), denied)
	_, err = tx.Prepare("SELECT age FROM apiuser")
	require.ErrorIs(t, err, denied)
	var age int
	require.ErrorIs(t, tx.QueryRow("SELECT age FROM apiuser").Scan(&age), denied)
	require.Equal(t, after, hook.after)

	hook.beforeErr = nil
	const query = "SELECT age FROM apiuser WHERE name = ?"
	require.NoError(t, tx.QueryRow(query, "alice").Scan(&age))
	require.Equal(t, 99, age)
	require.NoError(t, tx.Rollback())
	require.ErrorIs(t, tx.QueryRow(query, "alice").Scan(&age), sql.ErrTxDone)
	require.NoError(t, db.QueryRow(query, "alice").Scan(&age))
	require.Equal(t, 20, age)
}

func TestPreparedStatementHookRejectionAndReuse(t *testing.T) {
	db := newAPIDB(t)
	denied := errors.New("denied")
	hook := &countHook{beforeErr: denied}
	db.AddHook(hook)
	const update = "UPDATE apiuser SET age = ? WHERE name = ?"
	_, err := db.Prepare(update)
	require.ErrorIs(t, err, denied)
	hook.beforeErr = nil
	write, err := db.Prepare(update)
	require.NoError(t, err)
	defer write.Close()
	read, err := db.Prepare("SELECT age FROM apiuser WHERE name = ?")
	require.NoError(t, err)
	defer read.Close()

	ctx := context.Background()
	hook.beforeErr = denied
	_, err = write.ExecContext(ctx, 42, "alice")
	require.ErrorIs(t, err, denied)
	var age int
	require.ErrorIs(t, read.QueryRow("alice").Scan(&age), denied)
	hook.beforeErr = nil
	require.NoError(t, read.QueryRow("alice").Scan(&age))
	require.Equal(t, 20, age)
	_, err = write.ExecContext(ctx, 42, "alice")
	require.NoError(t, err)
	require.NoError(t, read.QueryRow("alice").Scan(&age))
	require.Equal(t, 42, age)
}
