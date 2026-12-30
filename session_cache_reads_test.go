// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"

	"xorm.io/xorm/caches"
)

type cacheReadsUser struct {
	ID     int64 `xorm:"pk 'id'"`
	Name   string
	Secret string
}

var cacheReadsRows = []cacheReadsUser{
	{ID: 1, Name: "alice", Secret: "s1"},
	{ID: 2, Name: "bob", Secret: "s2"},
}

// newCacheReadsEngine returns a standalone SQLite engine with a cold default
// cacher and a SELECT counter. maxOpenConns <= 0 means no limit.
func newCacheReadsEngine(t *testing.T, maxOpenConns int) (*Engine, *insertCapture) {
	t.Helper()
	engine, err := NewEngine("sqlite3", filepath.Join(t.TempDir(), "cache_reads.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = engine.Close() })
	engine.SetMaxOpenConns(maxOpenConns)

	require.NoError(t, engine.Sync(new(cacheReadsUser)))
	for i := range cacheReadsRows {
		row := cacheReadsRows[i]
		_, err := engine.Insert(&row)
		require.NoError(t, err)
	}

	engine.SetDefaultCacher(caches.NewLRUCacher2(caches.NewMemoryStore(), time.Hour, 1000))
	counter := new(insertCapture)
	engine.AddHook(counter)
	return engine, counter
}

func cacheReadsContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// TestCacheReadsColdGetSingleConnection checks that cold cached reads do not
// deadlock with MaxOpenConns=1.
func TestCacheReadsColdGetSingleConnection(t *testing.T) {
	engine, counter := newCacheReadsEngine(t, 1)
	ctx := cacheReadsContext(t)

	var got cacheReadsUser
	has, err := engine.Context(ctx).ID(1).Get(&got)
	require.NoError(t, err)
	require.True(t, has)
	require.Equal(t, cacheReadsRows[0], got)
	require.Equal(t, 2, len(counter.sqls), "cold Get should query IDs and then the bean")

	counter.sqls = nil
	var warm cacheReadsUser
	has, err = engine.Context(ctx).ID(1).Get(&warm)
	require.NoError(t, err)
	require.True(t, has)
	require.Equal(t, cacheReadsRows[0], warm)
	require.Zero(t, len(counter.sqls), "warm Get should be served from the cache")

	// Bean 1 is cached, bean 2 is not, so the cold Find needs a second query.
	counter.sqls = nil
	var users []cacheReadsUser
	require.NoError(t, engine.Context(ctx).Where("`id` > ?", 0).OrderBy("`id`").Find(&users))
	require.Equal(t, cacheReadsRows, users)
	require.Equal(t, 2, len(counter.sqls), "cold Find should query IDs and then the missing beans")

	counter.sqls = nil
	var warmUsers []cacheReadsUser
	require.NoError(t, engine.Context(ctx).Where("`id` > ?", 0).OrderBy("`id`").Find(&warmUsers))
	require.Equal(t, cacheReadsRows, warmUsers)
	require.Zero(t, len(counter.sqls), "warm Find should be served from the cache")
}

func TestCacheReadsProjections(t *testing.T) {
	projections := map[string]func(*Session) *Session{
		"Cols":     func(s *Session) *Session { return s.Cols("id", "name") },
		"Omit":     func(s *Session) *Session { return s.Omit("secret") },
		"Select":   func(s *Session) *Session { return s.Select("`id`, `name`") },
		"Distinct": func(s *Session) *Session { return s.Distinct("id", "name") },
	}
	for name, project := range projections {
		for _, op := range []string{"Get", "Find"} {
			t.Run(op+"/"+name, func(t *testing.T) {
				e, capture := newCacheReadsEngine(t, 0)
				ctx := cacheReadsContext(t)
				read := func(projected bool) []cacheReadsUser {
					t.Helper()
					s := e.Context(ctx)
					if projected {
						s = project(s)
					}
					if op == "Get" {
						var row cacheReadsUser
						has, err := s.ID(1).Get(&row)
						require.NoError(t, err)
						require.True(t, has)
						return []cacheReadsUser{row}
					}
					var rows []cacheReadsUser
					require.NoError(t, s.Asc("id").Find(&rows))
					return rows
				}
				whole := cacheReadsRows
				if op == "Get" {
					whole = whole[:1]
				}
				partial := append([]cacheReadsUser(nil), whole...)
				for i := range partial {
					partial[i].Secret = ""
				}
				// Neither direction may leak fields across the cache boundary.
				require.Equal(t, partial, read(true))
				require.Len(t, capture.sqls, 1)
				require.Equal(t, whole, read(false))
				capture.sqls = nil
				require.Equal(t, partial, read(true))
				require.Len(t, capture.sqls, 1)
				require.Equal(t, whole, read(false))
				require.Len(t, capture.sqls, 1, "whole beans should still be cached")
			})
		}
	}
}
