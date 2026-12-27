// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tags

import (
	"reflect"
	"sync"
	"testing"
	"time"

	"xorm.io/xorm/caches"
	"xorm.io/xorm/dialects"
	"xorm.io/xorm/names"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newGobTestParser() *Parser {
	mgr := caches.NewManager()
	mgr.SetDefaultCacher(caches.NewLRUCacher2(caches.NewMemoryStore(), time.Hour, 100))
	return NewParser("xorm", dialects.QueryDialect("sqlite3"), names.SnakeMapper{}, names.SnakeMapper{}, mgr)
}

// The gob registry is global to the process, so every case below needs a model
// type of its own.
type (
	gobAddrFirst    struct{ ID int64 }
	gobValueFirst   struct{ ID int64 }
	gobPtrFirst     struct{ ID int64 }
	gobAddrPtrFirst struct{ ID int64 }
	gobConcurrent   struct{ ID int64 }
)

// TestParseWithCacheGobRegister checks that a model is registered with gob as
// *T no matter which form of the model a parser sees, or sees first.
func TestParseWithCacheGobRegister(t *testing.T) {
	addr := func(bean any) reflect.Value { return reflect.ValueOf(bean).Elem() }
	value := func(bean any) reflect.Value { return reflect.ValueOf(reflect.ValueOf(bean).Elem().Interface()) }
	ptr := reflect.ValueOf
	addrPtr := func(bean any) reflect.Value {
		p := reflect.New(reflect.TypeOf(bean))
		p.Elem().Set(reflect.ValueOf(bean))
		return p.Elem()
	}

	for _, tt := range []struct {
		name  string
		bean  any
		forms []func(any) reflect.Value
	}{
		{"addressable first", &gobAddrFirst{ID: 1}, []func(any) reflect.Value{addr, value, ptr, addrPtr}},
		{"value first", &gobValueFirst{ID: 2}, []func(any) reflect.Value{value, addr, ptr, addrPtr}},
		{"pointer first", &gobPtrFirst{ID: 3}, []func(any) reflect.Value{ptr, value, addr, addrPtr}},
		{"addressable pointer first", &gobAddrPtrFirst{ID: 4}, []func(any) reflect.Value{addrPtr, value, addr, ptr}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, form := range tt.forms {
				// a new parser, as every engine has its own
				parser := newGobTestParser()
				require.NotPanics(t, func() {
					_, err := parser.ParseWithCache(form(tt.bean))
					require.NoError(t, err)
				})

				data, err := caches.Encode(tt.bean)
				require.NoError(t, err)
				var got any
				require.NoError(t, caches.Decode(data, &got))
				// also checks that got is a *T
				assert.Equal(t, tt.bean, got)
			}
		})
	}
}

// TestParseWithCacheGobRegisterConcurrent checks that a model can be encoded
// and decoded as soon as any ParseWithCache call for it has returned.
func TestParseWithCacheGobRegisterConcurrent(t *testing.T) {
	const workers = 32
	shared := newGobTestParser()
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			parser := shared
			if i%4 == 0 {
				parser = newGobTestParser()
			}
			bean := &gobConcurrent{ID: int64(i)}
			v := reflect.ValueOf(bean).Elem()
			if i%2 == 0 {
				v = reflect.ValueOf(*bean)
			}
			<-start

			// assert.* only: require must not be used outside the test goroutine
			assert.NotPanics(t, func() {
				_, err := parser.ParseWithCache(v)
				assert.NoError(t, err)
				data, err := caches.Encode(bean)
				assert.NoError(t, err)
				var got any
				assert.NoError(t, caches.Decode(data, &got))
				assert.Equal(t, bean, got)
			})
		}(i)
	}
	close(start)
	wg.Wait()
}
