// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package caches

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"hash"
	"math"
	"time"
)

// GenSqlKey generates a versioned query key. An empty key means that the
// arguments cannot be encoded safely and callers must bypass the cache.
func GenSqlKey(query string, args any) string {
	const prefix = "xorm:sql:v2:"
	h := sha256.New()
	fmt.Fprintf(h, "%s%d:%s", prefix, len(query), query)
	values, ok := args.([]any)
	if !ok && args != nil {
		values = []any{args}
	}
	fmt.Fprintf(h, "%d:", len(values))
	for _, arg := range values {
		if named, ok := arg.(sql.NamedArg); ok {
			fmt.Fprintf(h, "named:%d:%s", len(named.Name), named.Name)
			arg = named.Value
		}
		if !writeSQLArg(h, arg) {
			return ""
		}
	}
	return prefix + hex.EncodeToString(h.Sum(nil))
}

// Only format built-in scalars. Custom formatters and driver.Valuer methods
// need not represent the value that the driver will eventually bind.
func writeSQLArg(h hash.Hash, arg any) bool {
	switch v := arg.(type) {
	case nil:
		h.Write([]byte("nil;"))
	case bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		fmt.Fprintf(h, "%T:%v;", v, v)
	case float32:
		fmt.Fprintf(h, "float32:%x;", math.Float32bits(v))
	case float64:
		fmt.Fprintf(h, "float64:%x;", math.Float64bits(v))
	case string:
		fmt.Fprintf(h, "string:%d:%s", len(v), v)
	case []byte:
		if v == nil {
			h.Write([]byte("bytes:nil;"))
		} else {
			fmt.Fprintf(h, "bytes:%d:", len(v))
			h.Write(v)
		}
	case time.Time:
		zone, offset := v.Zone()
		fmt.Fprintf(h, "time:%d:%d:%d:%d:%s", v.Unix(), v.Nanosecond(), offset, len(zone), zone)
	default:
		return false
	}
	return true
}
