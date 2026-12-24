// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"errors"
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
)

type transactionItem struct {
	ID     int64 `xorm:"pk 'id'"`
	Name   string
	events []string
}

func (i *transactionItem) AfterInsert() { i.events = append(i.events, "insert") }
func (i *transactionItem) AfterUpdate() { i.events = append(i.events, "update") }
func (i *transactionItem) AfterDelete() { i.events = append(i.events, "delete") }

func TestTransactionDefersWriteProcessors(t *testing.T) {
	abort := errors.New("abort transaction")
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"commit", nil},
		{"rollback", abort},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, err := NewEngine("sqlite3", ":memory:")
			require.NoError(t, err)
			defer e.Close()
			require.NoError(t, e.Sync(new(transactionItem)))
			_, err = e.Insert(&transactionItem{ID: 1, Name: "original"})
			require.NoError(t, err)

			added := &transactionItem{ID: 2, Name: "new"}
			removed := &transactionItem{ID: 1}
			result, err := e.Transaction(func(s *Session) (any, error) {
				require.True(t, s.IsInTx())
				n, err := s.Insert(added)
				require.NoError(t, err)
				require.EqualValues(t, 1, n)
				added.Name = "updated"
				n, err = s.ID(added.ID).Update(added)
				require.NoError(t, err)
				require.EqualValues(t, 1, n)
				n, err = s.ID(removed.ID).Delete(removed)
				require.NoError(t, err)
				require.EqualValues(t, 1, n)
				require.Empty(t, added.events)
				require.Empty(t, removed.events)
				return added.ID, tc.err
			})
			require.ErrorIs(t, err, tc.err)
			require.Equal(t, added.ID, result)

			var stored []transactionItem
			require.NoError(t, e.Find(&stored))
			if tc.err != nil {
				require.Empty(t, added.events)
				require.Empty(t, removed.events)
				require.Equal(t, []transactionItem{{ID: 1, Name: "original"}}, stored)
				return
			}
			require.Equal(t, []string{"insert", "update"}, added.events)
			require.Equal(t, []string{"delete"}, removed.events)
			require.Equal(t, []transactionItem{{ID: 2, Name: "updated"}}, stored)
		})
	}
}

func TestTransactionPanicRollsBackAndReleasesSession(t *testing.T) {
	e, err := NewEngine("sqlite3", ":memory:")
	require.NoError(t, err)
	defer e.Close()
	require.NoError(t, e.Sync(new(transactionItem)))
	item := &transactionItem{ID: 1, Name: "pending"}
	require.PanicsWithValue(t, "abort", func() {
		_, _ = e.Transaction(func(s *Session) (any, error) {
			_, err := s.Insert(item)
			require.NoError(t, err)
			panic("abort")
		})
	})
	require.Empty(t, item.events)
	require.Zero(t, e.DB().Stats().InUse)
	// The same primary key must be available again after the panic.
	_, err = e.Insert(item)
	require.NoError(t, err)
	require.Equal(t, []string{"insert"}, item.events)
}

func TestStaleVersionDoesNotOverwriteCommittedUpdate(t *testing.T) {
	type revision struct {
		ID      int64 `xorm:"pk 'id'"`
		Name    string
		Version int `xorm:"version"`
	}
	e, err := NewEngine("sqlite3", ":memory:")
	require.NoError(t, err)
	defer e.Close()
	require.NoError(t, e.Sync(new(revision)))
	current := revision{ID: 1, Name: "initial"}
	_, err = e.Insert(&current)
	require.NoError(t, err)
	require.Equal(t, 1, current.Version)
	stale := current
	current.Name = "committed"
	n, err := e.ID(current.ID).Update(&current)
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	require.Equal(t, 2, current.Version)

	stale.Name = "stale"
	n, err = e.ID(stale.ID).Update(&stale)
	require.NoError(t, err)
	require.Zero(t, n)
	var stored revision
	found, err := e.ID(current.ID).Get(&stored)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, current, stored)
}
