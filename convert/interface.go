// Copyright 2021 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package convert

import (
	"database/sql"
	"fmt"
	"math"
	"time"
)

// Interface2Interface converts interface of pointer as interface of value
func Interface2Interface(userLocation *time.Location, v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	switch vv := v.(type) {
	case *any:
		return *vv, nil
	case *int64:
		return *vv, nil
	case *int8:
		return *vv, nil
	case *sql.NullString:
		return vv.String, nil
	case *sql.RawBytes:
		if len([]byte(*vv)) > 0 {
			src := []byte(*vv)
			dest := make([]byte, len(src))
			copy(dest, src)
			return dest, nil
		}
		return nil, nil
	case *sql.NullInt32:
		return vv.Int32, nil
	case *sql.NullInt64:
		return vv.Int64, nil
	case *NullUint32:
		// Keep the v1 int32 result for values that could already be read.
		if vv.Uint32 > math.MaxInt32 {
			return int64(vv.Uint32), nil
		}
		return int32(vv.Uint32), nil
	case *sql.NullFloat64:
		return vv.Float64, nil
	case *sql.NullBool:
		if vv.Valid {
			return vv.Bool, nil
		}
		return nil, nil
	case *sql.NullTime:
		if vv.Valid {
			return vv.Time.In(userLocation), nil
		}
		return nil, nil
	default:
		return "", fmt.Errorf("convert assign string unsupported type: %#v", vv)
	}
}
