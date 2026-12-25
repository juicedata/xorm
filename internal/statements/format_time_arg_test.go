// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package statements

import (
	"testing"
	"time"

	"xorm.io/xorm/schemas"
)

func TestFormatTimeArg(t *testing.T) {
	tz := time.FixedZone("UTC+9", 9*60*60)
	v := time.Date(2024, 1, 2, 3, 4, 5, 123456000, time.UTC)

	type customTime time.Time
	for _, dbType := range []schemas.DBType{schemas.POSTGRES, schemas.ORACLE} {
		st := newTestStatement(t, dbType)
		st.defaultTimeZone = tz
		for name, arg := range map[string]any{"value": v, "pointer": &v, "custom": customTime(v)} {
			got, ok := st.formatTimeArg(arg)
			gt, isTime := got.(time.Time)
			if !ok || !isTime || !gt.Equal(v) || gt.Location() != tz {
				t.Errorf("%s/%s: got %#v (%v)", dbType, name, got, ok)
			}
		}
		var nilTime *time.Time
		if got, ok := st.formatTimeArg(nilTime); !ok || got != nil {
			t.Errorf("%s/nil: got %#v (%v)", dbType, got, ok)
		}
	}

	// other databases get a string in the database time zone
	for _, dbType := range []schemas.DBType{schemas.MYSQL, schemas.SQLITE, schemas.MSSQL} {
		st := newTestStatement(t, dbType)
		st.defaultTimeZone = tz
		for name, arg := range map[string]any{"value": v, "pointer": &v} {
			got, ok := st.formatTimeArg(arg)
			if !ok || got != "2024-01-02 12:04:05" {
				t.Errorf("%s/%s: got %#v (%v)", dbType, name, got, ok)
			}
		}
	}
}
