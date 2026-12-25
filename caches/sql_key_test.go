// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package caches

import (
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"xorm.io/xorm/schemas"
)

func TestGenSqlKey(t *testing.T) {
	const query = "SELECT id FROM records WHERE a = ? AND b = ?"
	now := time.Unix(123, 456).UTC()
	seen := make(map[string][]any)
	for _, args := range [][]any{
		{}, {""}, {nil}, {"<nil>"}, {"acme corp", "admin"}, {"acme", "corp admin"},
		{"a\x00", "b"}, {"a", "\x00b"}, {"\xff"}, {"\xfe"},
		{123}, {int64(123)}, {uint64(123)}, {"123"}, {float32(123)}, {float64(123)},
		{true}, {"true"}, {[]byte(nil)}, {[]byte{}}, {[]byte("AB")}, {"AB"}, {"[65 66]"},
		{now}, {now.Add(time.Nanosecond)}, {now.In(time.FixedZone("east", 3600))},
		{sql.Named("x", 123)}, {sql.Named("y", 123)}, {sql.Named("x", "123")},
	} {
		key := GenSqlKey(query, args)
		require.NotEmpty(t, key)
		require.Equal(t, key, GenSqlKey(query, args))
		require.NotEqual(t, key, GenSqlKey(query+" LIMIT 1", args))
		if prev, ok := seen[key]; ok {
			t.Fatalf("same key for %#v and %#v", prev, args)
		}
		seen[key] = args
	}
}

func TestSQLKeyCacheRoundTrip(t *testing.T) {
	cacher := NewLRUCacher(NewMemoryStore(), 10)
	ids := []schemas.PK{{int64(42)}}
	args := []any{"acme corp", "admin"}
	require.NoError(t, PutCacheSql(cacher, ids, "records", "query", args))
	got, err := GetCacheSql(cacher, "records", "query", args)
	require.NoError(t, err)
	require.Equal(t, ids, got)
	_, err = GetCacheSql(cacher, "records", "query", []any{"acme", "corp admin"})
	require.Error(t, err)

	// Unsupported values must never read or write a shared empty key.
	args = []any{sql.NullString{String: "admin", Valid: true}}
	require.Empty(t, GenSqlKey("query", args))
	require.ErrorIs(t, PutCacheSql(nil, ids, "records", "query", args), ErrNotStored)
	_, err = GetCacheSql(nil, "records", "query", args)
	require.ErrorIs(t, err, ErrNotStored)
}
