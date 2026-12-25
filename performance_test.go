// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"fmt"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

func benchmarkEngine(b *testing.B) *Engine {
	b.Helper()
	e, err := NewEngine("sqlite3", ":memory:")
	if err != nil {
		b.Fatal(err)
	}
	e.SetMaxOpenConns(1)
	b.Cleanup(func() { e.Close() })
	return e
}

func BenchmarkSQLiteFind(b *testing.B) {
	type record struct {
		ID    int64 `xorm:"pk 'id'"`
		Name  string
		Score float64
	}
	const query = "SELECT id, name, score FROM records ORDER BY id"
	for _, size := range []int{1, 100, 1000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			e := benchmarkEngine(b)
			db := e.DB().DB
			if _, err := db.Exec(`CREATE TABLE records (id INTEGER PRIMARY KEY, name TEXT, score REAL)`); err != nil {
				b.Fatal(err)
			}
			if _, err := db.Exec(`WITH RECURSIVE ids(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM ids WHERE i < ?)
				INSERT INTO records SELECT i, 'example', 1.5 FROM ids`, size); err != nil {
				b.Fatal(err)
			}
			run := func(b *testing.B, read func(*[]record) error) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					out := make([]record, 0, size)
					if err := read(&out); err != nil {
						b.Fatal(err)
					}
					if len(out) != size || out[size-1] != (record{int64(size), "example", 1.5}) {
						b.Fatal("unexpected query result")
					}
				}
			}
			b.Run("Xorm", func(b *testing.B) {
				run(b, func(out *[]record) error { return e.SQL(query).Find(out) })
			})
			b.Run("DatabaseSQL", func(b *testing.B) {
				run(b, func(out *[]record) error {
					rows, err := db.Query(query)
					if err != nil {
						return err
					}
					defer rows.Close()
					for rows.Next() {
						var r record
						if err := rows.Scan(&r.ID, &r.Name, &r.Score); err != nil {
							return err
						}
						*out = append(*out, r)
					}
					return rows.Err()
				})
			})
		})
	}
}

func BenchmarkSQLiteInsertBatch(b *testing.B) {
	type batchRecord struct {
		Name    string
		Created time.Time `xorm:"created"`
		Updated time.Time `xorm:"updated"`
		Version int       `xorm:"version"`
	}
	for _, size := range []int{1, 100, 1000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			e := benchmarkEngine(b)
			if err := e.Sync(new(batchRecord)); err != nil {
				b.Fatal(err)
			}
			batch := make([]batchRecord, size)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				n, err := e.Insert(&batch)
				if err != nil || n != int64(size) {
					b.Fatalf("inserted %d rows: %v", n, err)
				}
				b.StopTimer()
				if _, err := e.Exec("DELETE FROM batch_record"); err != nil {
					b.Fatal(err)
				}
				b.StartTimer()
			}
		})
	}
}

func BenchmarkSQLiteInsertBatchPlain(b *testing.B) {
	type plainRecord struct {
		ID    int64 `xorm:"pk autoincr 'id'"`
		Name  string
		Email string
		Score float64
		Age   int
	}
	for _, size := range []int{1, 100, 1000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			e := benchmarkEngine(b)
			if err := e.Sync(new(plainRecord)); err != nil {
				b.Fatal(err)
			}
			batch := make([]plainRecord, size)
			for i := range batch {
				batch[i] = plainRecord{Name: "example", Email: "user@example.com", Score: 1.5, Age: i}
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				n, err := e.Insert(&batch)
				if err != nil || n != int64(size) {
					b.Fatalf("inserted %d rows: %v", n, err)
				}
				b.StopTimer()
				if _, err := e.Exec("DELETE FROM plain_record"); err != nil {
					b.Fatal(err)
				}
				b.StartTimer()
			}
		})
	}
}
