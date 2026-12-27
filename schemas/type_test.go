// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package schemas

import (
	"reflect"
	"testing"
)

func TestUnsignedFloatingSQLType2Type(t *testing.T) {
	for name, want := range map[string]reflect.Type{
		"UNSIGNED FLOAT":  Float32Type,
		"UNSIGNED DOUBLE": Float64Type,
	} {
		if got := SQLType2Type(SQLType{Name: name}); got != want {
			t.Errorf("SQLType2Type(%s) = %v, want %v", name, got, want)
		}
	}
}

func TestUnsignedDecimalIsNumeric(t *testing.T) {
	st := SQLType{Name: UnsignedDecimal}
	if !st.IsNumeric() {
		t.Fatalf("expected %s to be numeric", UnsignedDecimal)
	}
}

func TestSmallSerialIsNumeric(t *testing.T) {
	st := SQLType{Name: SmallSerial}
	if !st.IsNumeric() {
		t.Fatalf("expected %s to be numeric", SmallSerial)
	}
	if _, ok := SqlTypes[SmallSerial]; !ok {
		t.Fatalf("expected %s to be registered in SqlTypes", SmallSerial)
	}
}
