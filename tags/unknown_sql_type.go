// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tags

import (
	"fmt"
	"strings"
)

// looksLikeUnknownSQLType reports whether an unrecognised tag token has
// the shape of an SQL type with a length spec, such as VARCAHR(255) or
// NUMERIX(10,2), rather than a column name override (xorm/xorm#2596).
//
// Only this shape is flagged because it is unambiguous: splitTag always
// treats an unquoted "(" as the start of a length/precision spec, so no
// legitimate unquoted column name is ever written this way, whatever its
// case. A bare token such as MYCOL is deliberately not flagged: it cannot
// be told apart from a real column name override.
func looksLikeUnknownSQLType(name string, params []string) bool {
	if name == "" || len(params) == 0 {
		return false
	}
	for _, param := range params {
		if !isAllDigits(param) {
			return false
		}
	}
	return true
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// Warning is a non-fatal problem found while parsing a struct's tags. Parsing
// still succeeds; the caller decides what to do with it.
type Warning struct {
	// Field is the struct field the warning is about, as a dotted path
	// (e.g. "Emb.Inner") for a field of an embedded struct.
	Field string
	// Tag is the offending tag token as written, e.g. "VARCAHR(255)".
	Tag string
	// Message is a human readable description.
	Message string
}

// unknownSQLTypeWarning formats the tagStr token back into the shape it
// had in the struct tag (splitTag already separated NAME(params) into
// tag.name and tag.params by the time this runs), for a warning that
// names the struct field and the exact token that triggered it.
func unknownSQLTypeWarning(fieldName string, t tag) Warning {
	tagStr := t.name
	if len(t.params) > 0 {
		tagStr = fmt.Sprintf("%s(%s)", t.name, strings.Join(t.params, ","))
	}
	return Warning{
		Field: fieldName,
		Tag:   tagStr,
		Message: fmt.Sprintf("xorm: struct field %s has tag %q, which looks like an unrecognised SQL type name; it is being used as a column name override instead; if it is meant as a column name, quote it as '%s' to silence this warning",
			fieldName, tagStr, tagStr),
	}
}
