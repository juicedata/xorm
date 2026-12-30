// Copyright 2022 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package statements

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"xorm.io/builder"
	"xorm.io/xorm/dialects"
	"xorm.io/xorm/internal/utils"
	"xorm.io/xorm/schemas"
)

// Join The joinOP should be one of INNER, LEFT OUTER, CROSS etc - this will be prepended to JOIN
func (statement *Statement) Join(joinOP string, joinTable, condition any, args ...any) *Statement {
	statement.joins = append(statement.joins, join{
		op:        joinOP,
		table:     joinTable,
		condition: condition,
		args:      args,
	})
	return statement
}

func (statement *Statement) writeJoins(w *builder.BytesWriter) error {
	for _, join := range statement.joins {
		if err := statement.writeJoin(w, join); err != nil {
			return err
		}
	}
	return nil
}

// builderJoinAlias validates an explicit subquery alias, which must be a single
// identifier optionally wrapped in common or dialect quotes, and returns it quoted.
func (statement *Statement) builderJoinAlias(alias any) (string, error) {
	name, ok := alias.(string)
	if !ok {
		return "", fmt.Errorf("join subquery alias must be a string, got %T", alias)
	}
	for _, q := range []schemas.Quoter{schemas.CommonQuoter, statement.dialect.Quoter()} {
		if !q.IsEmpty() && len(name) >= 2 && name[0] == q.Prefix && name[len(name)-1] == q.Suffix {
			name = name[1 : len(name)-1]
			break
		}
	}
	// The quote policy may leave the alias unquoted, so only accept characters
	// that are safe without quotes.
	for i, r := range name {
		if r == '_' || unicode.IsLetter(r) ||
			i > 0 && (r == '$' || unicode.IsDigit(r) || unicode.IsMark(r)) {
			continue
		}
		return "", fmt.Errorf("invalid join subquery alias: %q", alias)
	}
	if name == "" {
		return "", fmt.Errorf("invalid join subquery alias: %q", alias)
	}
	return statement.quote(name), nil
}

// writeJoinBuilder writes a builder subquery followed by its quoted alias. An
// empty alias defaults to the table name of the subquery.
func (statement *Statement) writeJoinBuilder(buf *builder.BytesWriter, sub *builder.Builder, alias string) error {
	if sub == nil {
		return errors.New("join subquery builder is nil")
	}
	if alias == "" {
		fields := strings.Split(sub.TableName(), ".")
		aliasName := statement.dialect.Quoter().Trim(fields[len(fields)-1])
		alias = statement.quote(schemas.CommonQuoter.Trim(aliasName))
	}

	if _, err := fmt.Fprint(buf, " ("); err != nil {
		return err
	}
	if err := sub.WriteTo(statement.QuoteReplacer(buf)); err != nil {
		return err
	}
	_, err := fmt.Fprintf(buf, ") %s", alias)
	return err
}

func (statement *Statement) writeJoinTable(buf *builder.BytesWriter, join join) error {
	// []any{subquery, "alias"} names a builder subquery explicitly
	if table, ok := join.table.([]any); ok && len(table) > 0 {
		var sub *builder.Builder
		isBuilder := true
		switch tp := table[0].(type) {
		case nil:
			return errors.New("join table is nil")
		case builder.Builder:
			sub = &tp
		case *builder.Builder:
			sub = tp
		default:
			isBuilder = false
		}
		if isBuilder {
			if len(table) != 2 {
				return fmt.Errorf("join subquery needs a builder and an alias, got %d elements", len(table))
			}
			alias, err := statement.builderJoinAlias(table[1])
			if err != nil {
				return err
			}
			return statement.writeJoinBuilder(buf, sub, alias)
		}
	}

	switch tp := join.table.(type) {
	case nil:
		return errors.New("join table is nil")
	case builder.Builder:
		return statement.writeJoinBuilder(buf, &tp, "")
	case *builder.Builder:
		return statement.writeJoinBuilder(buf, tp, "")
	default:
		tbName := dialects.FullTableName(statement.dialect, statement.tagParser.GetTableMapper(), join.table, true)
		if !utils.IsSubQuery(tbName) {
			if statement.dialect.URI().DBType == schemas.ORACLE {
				fields := strings.Fields(tbName)
				if len(fields) == 3 && strings.EqualFold(fields[1], "AS") {
					tbName = fields[0] + " " + fields[2]
				}
			}
			var sb strings.Builder
			if err := statement.dialect.Quoter().QuoteTo(&sb, tbName); err != nil {
				return err
			}
			tbName = sb.String()
		} else {
			tbName = statement.ReplaceQuote(tbName)
		}
		if _, err := fmt.Fprint(buf, " ", tbName); err != nil {
			return err
		}
	}
	return nil
}

func (statement *Statement) writeJoin(buf *builder.BytesWriter, join join) error {
	// write join operator
	if _, err := fmt.Fprint(buf, " ", join.op, " JOIN"); err != nil {
		return err
	}

	// write join table or subquery
	if err := statement.writeJoinTable(buf, join); err != nil {
		return err
	}

	// write on condition
	if _, err := fmt.Fprint(buf, " ON "); err != nil {
		return err
	}

	switch condTp := join.condition.(type) {
	case string:
		if _, err := fmt.Fprint(buf, statement.ReplaceQuote(condTp)); err != nil {
			return err
		}
	case builder.Cond:
		if err := condTp.WriteTo(statement.QuoteReplacer(buf)); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unsupported join condition type: %v", condTp)
	}
	buf.Append(join.args...)

	return nil
}

func (statement *Statement) convertJoinCondition(join join) (builder.Cond, error) {
	switch condTp := join.condition.(type) {
	case string:
		return builder.Expr(statement.ReplaceQuote(condTp), join.args...), nil
	case builder.Cond:
		return condTp, nil
	default:
		return nil, fmt.Errorf("unsupported join condition type: %v", condTp)
	}
}
