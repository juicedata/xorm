// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"xorm.io/xorm/dialects"
	"xorm.io/xorm/log"
	"xorm.io/xorm/schemas"
)

type recordingSyncLogger struct {
	warnfFormats []string
	infofFormats []string
}

func (l *recordingSyncLogger) BeforeSQL(log.LogContext) {}
func (l *recordingSyncLogger) AfterSQL(log.LogContext)  {}
func (l *recordingSyncLogger) Debugf(string, ...any)    {}
func (l *recordingSyncLogger) Errorf(string, ...any)    {}
func (l *recordingSyncLogger) Infof(format string, v ...any) {
	l.infofFormats = append(l.infofFormats, format)
}
func (l *recordingSyncLogger) Warnf(format string, v ...any) {
	l.warnfFormats = append(l.warnfFormats, format)
}
func (l *recordingSyncLogger) Level() log.LogLevel   { return log.LOG_WARNING }
func (l *recordingSyncLogger) SetLevel(log.LogLevel) {}
func (l *recordingSyncLogger) ShowSQL(...bool)       {}
func (l *recordingSyncLogger) IsShowSQL() bool       { return false }

func mustInitTestDialect(t *testing.T, dbType schemas.DBType) dialects.Dialect {
	t.Helper()

	dialect := dialects.QueryDialect(dbType)
	if dialect == nil {
		t.Fatalf("QueryDialect(%q) returned nil", dbType)
	}

	if err := dialect.Init(&dialects.URI{DBType: dbType}); err != nil {
		t.Fatalf("Init(%q) error = %v", dbType, err)
	}

	return dialect
}

func typeDiffersComparison(expectedType, actualType string, expectedLength, actualLength int64) dialects.ColumnComparison {
	return dialects.ColumnComparison{
		Type: dialects.ColumnCompareField{
			Status:   dialects.ColumnCompareDifferent,
			Expected: expectedType,
			Actual:   actualType,
		},
		Expected: &schemas.Column{Name: "col", Length: expectedLength},
		Actual:   &schemas.Column{Name: "col", Length: actualLength},
	}
}

func TestResolveColumnTypeSyncActionVarcharShrinkStaysSilent(t *testing.T) {
	features := dialects.ColumnSyncFeatures{VarcharLengthChange: true}
	comparison := typeDiffersComparison("VARCHAR(50)", "VARCHAR(100)", 50, 100)

	if got := resolveColumnTypeSyncAction(features, comparison); got != columnTypeSyncActionNone {
		t.Fatalf("resolveColumnTypeSyncAction() = %v, want columnTypeSyncActionNone", got)
	}
}

func TestResolveColumnTypeSyncActionVarcharLengthChangeUnsupportedStaysSilent(t *testing.T) {
	features := dialects.ColumnSyncFeatures{VarcharLengthChange: false}
	comparison := typeDiffersComparison("VARCHAR(100)", "VARCHAR(50)", 100, 50)

	if got := resolveColumnTypeSyncAction(features, comparison); got != columnTypeSyncActionNone {
		t.Fatalf("resolveColumnTypeSyncAction() = %v, want columnTypeSyncActionNone", got)
	}
}

func TestResolveColumnTypeSyncActionVarcharExpandModifies(t *testing.T) {
	features := dialects.ColumnSyncFeatures{VarcharLengthChange: true}
	comparison := typeDiffersComparison("VARCHAR(100)", "VARCHAR(50)", 100, 50)

	if got := resolveColumnTypeSyncAction(features, comparison); got != columnTypeSyncActionModifyVarcharExpand {
		t.Fatalf("resolveColumnTypeSyncAction() = %v, want columnTypeSyncActionModifyVarcharExpand", got)
	}
}

func TestResolveColumnTypeSyncActionTextFromVarcharUnsupportedWarns(t *testing.T) {
	features := dialects.ColumnSyncFeatures{TextFromVarchar: false}
	comparison := typeDiffersComparison(schemas.Text, "VARCHAR(100)", 0, 100)

	if got := resolveColumnTypeSyncAction(features, comparison); got != columnTypeSyncActionWarnTextFromVarchar {
		t.Fatalf("resolveColumnTypeSyncAction() = %v, want columnTypeSyncActionWarnTextFromVarchar", got)
	}
}

func TestResolveColumnTypeSyncActionTextFromVarcharSupportedModifies(t *testing.T) {
	features := dialects.ColumnSyncFeatures{TextFromVarchar: true}
	comparison := typeDiffersComparison(schemas.Text, "VARCHAR(100)", 0, 100)

	if got := resolveColumnTypeSyncAction(features, comparison); got != columnTypeSyncActionModify {
		t.Fatalf("resolveColumnTypeSyncAction() = %v, want columnTypeSyncActionModify", got)
	}
}

// TestResolveColumnTypeSyncActionMySQLNumericPrefixMatchStaysSilent pins
// that a bare "NUMERIC" struct column against a literal "NUMERIC(10,2)" db
// column stays silent: mysql aliases "numeric" to "decimal", so
// CompareColumns reports this pair as ColumnCompareEquivalent (see
// dialects.TestCompareColumnsMySQLNumericPrefixMismatch, whose
// aliasing-both-sides fix is what makes this Equivalent rather than
// Different), and resolveColumnTypeSyncAction stays silent for it via the
// early "!IsDifferent()" return.
func TestResolveColumnTypeSyncActionMySQLNumericPrefixMatchStaysSilent(t *testing.T) {
	dialect := mustInitTestDialect(t, schemas.MYSQL)
	expect := &schemas.Column{Name: "n", SQLType: schemas.SQLType{Name: schemas.Numeric}}
	actual := &schemas.Column{Name: "n", SQLType: schemas.SQLType{Name: schemas.Numeric}, Length: 10, Length2: 2}

	comparison := dialect.CompareColumns(expect, actual)
	if comparison.Type.IsDifferent() {
		t.Fatalf("comparison.Type.IsDifferent() = true, want false")
	}

	features := dialects.ColumnSyncFeatures{TextFromVarchar: true, VarcharLengthChange: true, ColumnComment: true}
	if got := resolveColumnTypeSyncAction(features, comparison); got != columnTypeSyncActionNone {
		t.Fatalf("resolveColumnTypeSyncAction() = %v, want columnTypeSyncActionNone", got)
	}
}

// TestResolveColumnTypeSyncActionPostgresDecimalNumericSynonymsMatchSymmetrically
// pins the fix for the regression found in review of xorm/xorm#2587: postgres
// aliases "numeric" to "decimal", but only in that direction, so a bare
// "NUMERIC" struct type against a "NUMERIC(10,2)" column matched the
// unaliased prefix rule directly while a bare "DECIMAL" struct type against
// the same column did not - the same field's warning depended on which
// synonym the user happened to type. All four struct tag spellings -
// "DECIMAL", "DECIMAL(10,2)", "NUMERIC", "NUMERIC(10,2)" - must resolve the
// same way (silent) against a "NUMERIC(10,2)" column, and the two unsized
// spellings must also agree (silent) against a bare "NUMERIC" column.
//
// compareColumnTypes' base-name level (level 4) now aliases both sides (see
// dialects.TestCompareColumnsType's "type aliases still match" case and
// compareColumnTypes itself), so every row here resolves to Equal or
// Equivalent at compareColumnTypes: comparison.Type.IsDifferent() is false
// for all six, and resolveColumnTypeSyncAction never even reaches its
// type-mismatch branch. That is asserted directly below so a future change
// that reopens the single-sided-aliasing gap fails loudly here instead of
// silently regressing.
func TestResolveColumnTypeSyncActionPostgresDecimalNumericSynonymsMatchSymmetrically(t *testing.T) {
	dialect := mustInitTestDialect(t, schemas.POSTGRES)
	features := dialects.ColumnSyncFeatures{TextFromVarchar: true, VarcharLengthChange: true, ColumnComment: true}

	tests := []struct {
		name           string
		expectedName   string
		expectedLength int64
		actualLength   int64
	}{
		{"decimal_vs_sized_numeric_column", schemas.Decimal, 0, 10},
		{"sized_decimal_vs_sized_numeric_column", schemas.Decimal, 10, 10},
		{"numeric_vs_sized_numeric_column", schemas.Numeric, 0, 10},
		{"sized_numeric_vs_sized_numeric_column", schemas.Numeric, 10, 10},
		{"decimal_vs_bare_numeric_column", schemas.Decimal, 0, 0},
		{"numeric_vs_bare_numeric_column", schemas.Numeric, 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect := &schemas.Column{Name: "price", SQLType: schemas.SQLType{Name: tt.expectedName}}
			if tt.expectedLength > 0 {
				expect.Length = tt.expectedLength
				expect.Length2 = 2
			}
			actual := &schemas.Column{Name: "price", SQLType: schemas.SQLType{Name: schemas.Numeric}}
			if tt.actualLength > 0 {
				actual.Length = tt.actualLength
				actual.Length2 = 2
			}

			comparison := dialect.CompareColumns(expect, actual)
			if comparison.Type.IsDifferent() {
				t.Fatalf("comparison.Type.IsDifferent() = true, want false (comparison.Type = %+v)",
					comparison.Type)
			}
			if got := resolveColumnTypeSyncAction(features, comparison); got != columnTypeSyncActionNone {
				t.Fatalf("resolveColumnTypeSyncAction() = %v, want columnTypeSyncActionNone (comparison.Type = %+v)",
					got, comparison.Type)
			}
		})
	}
}

func TestBuildColumnSyncDecisionCommentIgnoredWhenTypeWarns(t *testing.T) {
	features := dialects.ColumnSyncFeatures{ColumnComment: true}
	comparison := typeDiffersComparison("INT", "BIGINT", 0, 0)
	comparison.Comment = dialects.ColumnCompareField{Status: dialects.ColumnCompareDifferent, Expected: "new", Actual: "old"}

	decision := buildColumnSyncDecision(features, comparison)

	if decision.typeAction != columnTypeSyncActionWarn {
		t.Fatalf("decision.typeAction = %v, want columnTypeSyncActionWarn", decision.typeAction)
	}
	if decision.modifyComment {
		t.Fatalf("decision.modifyComment = true, want false: comment sync must not run alongside a warn-only type mismatch")
	}
}

func TestBuildColumnSyncDecisionCommentIgnoredWhenTypeModifies(t *testing.T) {
	features := dialects.ColumnSyncFeatures{ColumnComment: true, TextFromVarchar: true}
	comparison := typeDiffersComparison(schemas.Text, "VARCHAR(100)", 0, 100)
	comparison.Comment = dialects.ColumnCompareField{Status: dialects.ColumnCompareDifferent, Expected: "new", Actual: "old"}

	decision := buildColumnSyncDecision(features, comparison)

	if decision.typeAction != columnTypeSyncActionModify {
		t.Fatalf("decision.typeAction = %v, want columnTypeSyncActionModify", decision.typeAction)
	}
	if decision.modifyComment {
		t.Fatalf("decision.modifyComment = true, want false: at most one ModifyColumnSQL must run per column")
	}
}

func TestBuildColumnSyncDecisionModifiesCommentWhenTypesMatch(t *testing.T) {
	features := dialects.ColumnSyncFeatures{ColumnComment: true}
	comparison := dialects.ColumnComparison{
		Type:     dialects.ColumnCompareField{Status: dialects.ColumnCompareEqual, Expected: "INT", Actual: "INT"},
		Comment:  dialects.ColumnCompareField{Status: dialects.ColumnCompareDifferent, Expected: "new", Actual: "old"},
		Expected: &schemas.Column{Name: "col"},
		Actual:   &schemas.Column{Name: "col"},
	}

	decision := buildColumnSyncDecision(features, comparison)

	if decision.typeAction != columnTypeSyncActionNone {
		t.Fatalf("decision.typeAction = %v, want columnTypeSyncActionNone", decision.typeAction)
	}
	if !decision.modifyComment {
		t.Fatalf("decision.modifyComment = false, want true when types already match and the dialect supports comment sync")
	}
}

func TestBuildColumnSyncDecisionIgnoresCommentWithoutFeature(t *testing.T) {
	features := dialects.ColumnSyncFeatures{ColumnComment: false}
	comparison := dialects.ColumnComparison{
		Type:     dialects.ColumnCompareField{Status: dialects.ColumnCompareEqual, Expected: "INT", Actual: "INT"},
		Comment:  dialects.ColumnCompareField{Status: dialects.ColumnCompareDifferent, Expected: "new", Actual: "old"},
		Expected: &schemas.Column{Name: "col"},
		Actual:   &schemas.Column{Name: "col"},
	}

	decision := buildColumnSyncDecision(features, comparison)

	if decision.modifyComment {
		t.Fatalf("decision.modifyComment = true, want false when the dialect does not support comment sync")
	}
}

// TestBuildColumnSyncDecisionCommentSyncRequiresExactTypeMatch is a P1
// regression guard for xorm/xorm#2591: comparison.Type being merely
// ColumnCompareEquivalent (not ColumnCompareEqual) must not let a comment
// sync through, because applyColumnSyncDecision's modifyComment branch
// runs a full ModifyColumnSQL using the rendered Expected type text. For
// an Equivalent-but-not-Equal pair (a real NUMERIC(19,4) column against a
// struct tagged DECIMAL(10,2), which compareColumnTypes' base-name level
// treats as the same base type), that ModifyColumnSQL genuinely narrows
// the column on postgres/mysql ("ALTER TABLE ... ALTER COLUMN ... TYPE
// DECIMAL(10,2)") as a side effect of "just" syncing a comment. The
// trade-off this enforces: a genuinely Equivalent pair (e.g. db INT(11)
// vs struct INT) no longer gets its comment synced either, which is
// preferable to silently narrowing a column - see resolveCommentSyncDecision.
func TestBuildColumnSyncDecisionCommentSyncRequiresExactTypeMatch(t *testing.T) {
	features := dialects.ColumnSyncFeatures{ColumnComment: true}
	comparison := dialects.ColumnComparison{
		Type:     dialects.ColumnCompareField{Status: dialects.ColumnCompareEquivalent, Expected: "DECIMAL(10,2)", Actual: "NUMERIC(19,4)", Reason: "base sql type name"},
		Comment:  dialects.ColumnCompareField{Status: dialects.ColumnCompareDifferent, Expected: "new", Actual: "old"},
		Expected: &schemas.Column{Name: "price", Length: 10, Length2: 2},
		Actual:   &schemas.Column{Name: "price", Length: 19, Length2: 4},
	}

	decision := buildColumnSyncDecision(features, comparison)

	if decision.typeAction != columnTypeSyncActionNone {
		t.Fatalf("decision.typeAction = %v, want columnTypeSyncActionNone", decision.typeAction)
	}
	if decision.modifyComment {
		t.Fatalf("decision.modifyComment = true, want false: an Equivalent-but-not-Equal type pair must not run ModifyColumnSQL for a comment-only sync")
	}
	if !decision.commentSkippedTypeMismatch {
		t.Fatalf("decision.commentSkippedTypeMismatch = false, want true so applyColumnSyncDecision can log the skip")
	}
}

// TestBuildColumnSyncDecisionCommentOnlyDialectSyncsEquivalentPair is the
// positive counterpart of
// TestBuildColumnSyncDecisionCommentSyncRequiresExactTypeMatch, for a
// dialect whose ColumnSyncFeatures.ColumnCommentOnly is true: the same
// Equivalent-but-not-Equal shape (a real NUMERIC(19,4) column against a
// struct tagged DECIMAL(10,2)) must now sync its comment, because
// ModifyColumnCommentSQL never renders a type clause at all - so there is
// nothing for the type text to narrow, unlike the full-rewrite
// ModifyColumnSQL the Equal-only gate exists to protect.
func TestBuildColumnSyncDecisionCommentOnlyDialectSyncsEquivalentPair(t *testing.T) {
	features := dialects.ColumnSyncFeatures{ColumnComment: true, ColumnCommentOnly: true}
	comparison := dialects.ColumnComparison{
		Type:     dialects.ColumnCompareField{Status: dialects.ColumnCompareEquivalent, Expected: "DECIMAL(10,2)", Actual: "NUMERIC(19,4)", Reason: "base sql type name"},
		Comment:  dialects.ColumnCompareField{Status: dialects.ColumnCompareDifferent, Expected: "new", Actual: "old"},
		Expected: &schemas.Column{Name: "price", Length: 10, Length2: 2},
		Actual:   &schemas.Column{Name: "price", Length: 19, Length2: 4},
	}

	decision := buildColumnSyncDecision(features, comparison)

	if decision.typeAction != columnTypeSyncActionNone {
		t.Fatalf("decision.typeAction = %v, want columnTypeSyncActionNone", decision.typeAction)
	}
	if !decision.modifyComment {
		t.Fatalf("decision.modifyComment = false, want true: a comment-only dialect must sync an Equivalent-but-not-Equal pair's comment")
	}
	if !decision.modifyCommentOnly {
		t.Fatalf("decision.modifyCommentOnly = false, want true so applyColumnSyncDecision calls ModifyColumnCommentSQL, not ModifyColumnSQL")
	}
	if decision.commentSkippedTypeMismatch {
		t.Fatalf("decision.commentSkippedTypeMismatch = true, want false: the comment-only path has nothing to skip")
	}
}

// TestApplyColumnSyncDecisionWarnMessageFormats is a regression guard for
// v1's inconsistent warning texts: the text-from-varchar warning ends with a
// trailing newline, while the general type-mismatch warning does not. Both
// actions must keep their exact original text.
func TestApplyColumnSyncDecisionWarnMessageFormats(t *testing.T) {
	engine := newTestEngine(t)
	session := engine.NewSession()
	defer session.Close()

	comparison := typeDiffersComparison("VARCHAR(100)", "VARCHAR(50)", 100, 50)

	textFromVarchar, err := applyColumnSyncDecision(session, "tbl", "tbl", comparison, columnSyncDecision{typeAction: columnTypeSyncActionWarnTextFromVarchar})
	if err != nil {
		t.Fatalf("applyColumnSyncDecision() error = %v", err)
	}
	generic, err := applyColumnSyncDecision(session, "tbl", "tbl", comparison, columnSyncDecision{typeAction: columnTypeSyncActionWarn})
	if err != nil {
		t.Fatalf("applyColumnSyncDecision() error = %v", err)
	}

	if len(textFromVarchar) != 1 || len(generic) != 1 {
		t.Fatalf("warnings = %d and %d, want 1 and 1", len(textFromVarchar), len(generic))
	}

	wantTextFromVarchar := "Table tbl column " + comparison.Expected.Name + " db type is VARCHAR(50), struct type is VARCHAR(100)\n"
	if textFromVarchar[0].Message != wantTextFromVarchar {
		t.Fatalf("text-from-varchar message = %q, want %q", textFromVarchar[0].Message, wantTextFromVarchar)
	}
	wantGeneric := "Table tbl column " + comparison.Expected.Name + " db type is VARCHAR(50), struct type is VARCHAR(100)"
	if generic[0].Message != wantGeneric {
		t.Fatalf("generic message = %q, want %q", generic[0].Message, wantGeneric)
	}
	if generic[0].Kind != SyncWarningColumnTypeMismatch || generic[0].Object != SyncWarningObjectColumn ||
		generic[0].Name != comparison.Expected.Name || generic[0].Table != "tbl" {
		t.Fatalf("unexpected structured fields: %+v", generic[0])
	}
}

// TestBuildColumnSyncDecisionBareVarcharSuppressesCommentSync is a
// regression guard for v1's second outer-switch case,
// `case expectedType == schemas.Varchar`: when a struct column renders as
// a bare "VARCHAR" (unsized), that case matches even though it cannot
// widen anything, and v1's switch structure prevents the comment case
// below it from ever running. An unsized struct varchar with a comment
// (`xorm:"varchar comment('x')"`) against a sized db column is exactly
// this shape: the type comparison is Equivalent (level 4, "base sql type
// name"), not Different, so it does not go through
// resolveColumnTypeSyncAction at all.
func TestBuildColumnSyncDecisionBareVarcharSuppressesCommentSync(t *testing.T) {
	features := dialects.ColumnSyncFeatures{ColumnComment: true, VarcharLengthChange: true}
	comparison := dialects.ColumnComparison{
		Type: dialects.ColumnCompareField{
			Status:   dialects.ColumnCompareEquivalent,
			Expected: schemas.Varchar,
			Actual:   "VARCHAR(255)",
			Reason:   "base sql type name",
		},
		Comment:  dialects.ColumnCompareField{Status: dialects.ColumnCompareDifferent, Expected: "new", Actual: "old"},
		Expected: &schemas.Column{Name: "col", Length: 0},
		Actual:   &schemas.Column{Name: "col", Length: 255},
	}

	decision := buildColumnSyncDecision(features, comparison)

	if decision.typeAction != columnTypeSyncActionNone {
		t.Fatalf("decision.typeAction = %v, want columnTypeSyncActionNone", decision.typeAction)
	}
	if decision.modifyComment {
		t.Fatalf("decision.modifyComment = true, want false: the bare-VARCHAR arm must suppress comment sync")
	}
}

// TestBuildColumnSyncDecisionVarcharShrinkSuppressesCommentSync is the
// companion regression for v1's first outer-switch case: once the type
// comparison is Different, v1's outer switch commits to that case even
// when the inner switch performs no action (a shrink), so comment sync
// must stay unreachable there too.
func TestBuildColumnSyncDecisionVarcharShrinkSuppressesCommentSync(t *testing.T) {
	features := dialects.ColumnSyncFeatures{ColumnComment: true, VarcharLengthChange: true}
	comparison := typeDiffersComparison("VARCHAR(50)", "VARCHAR(100)", 50, 100)
	comparison.Comment = dialects.ColumnCompareField{Status: dialects.ColumnCompareDifferent, Expected: "new", Actual: "old"}

	decision := buildColumnSyncDecision(features, comparison)

	if decision.typeAction != columnTypeSyncActionNone {
		t.Fatalf("decision.typeAction = %v, want columnTypeSyncActionNone", decision.typeAction)
	}
	if decision.modifyComment {
		t.Fatalf("decision.modifyComment = true, want false: a varchar shrink must suppress comment sync")
	}
}

// TestApplyColumnSyncDecisionBareVarcharRunsNoSQL exercises the executed
// path, not just the decision struct: applyColumnSyncDecision must not
// call session.exec or log anything for the bare-VARCHAR-plus-differing-
// comment shape. session.exec would panic against this test engine's
// unconnected database, so a silent pass here is a genuine guarantee that
// no SQL was executed, not just an untested assumption.
func TestApplyColumnSyncDecisionBareVarcharRunsNoSQL(t *testing.T) {
	engine := newTestEngine(t)
	logger := &recordingSyncLogger{}
	engine.logger = logger
	session := engine.NewSession()
	defer session.Close()

	features := dialects.ColumnSyncFeatures{ColumnComment: true, VarcharLengthChange: true}
	comparison := dialects.ColumnComparison{
		Type: dialects.ColumnCompareField{
			Status:   dialects.ColumnCompareEquivalent,
			Expected: schemas.Varchar,
			Actual:   "VARCHAR(255)",
			Reason:   "base sql type name",
		},
		Comment:  dialects.ColumnCompareField{Status: dialects.ColumnCompareDifferent, Expected: "new", Actual: "old"},
		Expected: &schemas.Column{Name: "col", Length: 0},
		Actual:   &schemas.Column{Name: "col", Length: 255},
	}
	decision := buildColumnSyncDecision(features, comparison)

	if _, err := applyColumnSyncDecision(session, "tbl", "tbl", comparison, decision); err != nil {
		t.Fatalf("applyColumnSyncDecision() error = %v", err)
	}

	if len(logger.warnfFormats) != 0 {
		t.Fatalf("logger.warnfFormats = %v, want none", logger.warnfFormats)
	}
	if len(logger.infofFormats) != 0 {
		t.Fatalf("logger.infofFormats = %v, want none", logger.infofFormats)
	}
}

// TestApplyColumnSyncDecisionVarcharShrinkRunsNoSQL is the shrink-input
// companion of TestApplyColumnSyncDecisionBareVarcharRunsNoSQL, again
// exercising the executed path rather than only the decision struct.
func TestApplyColumnSyncDecisionVarcharShrinkRunsNoSQL(t *testing.T) {
	engine := newTestEngine(t)
	logger := &recordingSyncLogger{}
	engine.logger = logger
	session := engine.NewSession()
	defer session.Close()

	features := dialects.ColumnSyncFeatures{ColumnComment: true, VarcharLengthChange: true}
	comparison := typeDiffersComparison("VARCHAR(50)", "VARCHAR(100)", 50, 100)
	comparison.Comment = dialects.ColumnCompareField{Status: dialects.ColumnCompareDifferent, Expected: "new", Actual: "old"}
	decision := buildColumnSyncDecision(features, comparison)

	if _, err := applyColumnSyncDecision(session, "tbl", "tbl", comparison, decision); err != nil {
		t.Fatalf("applyColumnSyncDecision() error = %v", err)
	}

	if len(logger.warnfFormats) != 0 {
		t.Fatalf("logger.warnfFormats = %v, want none", logger.warnfFormats)
	}
	if len(logger.infofFormats) != 0 {
		t.Fatalf("logger.infofFormats = %v, want none", logger.infofFormats)
	}
}

// TestApplyColumnSyncDecisionKeepsWarningsWhenExecFails is the Fix-2
// regression: v1 stored the exec result in `err` and only returned it
// after emitting the default/nullable warnings, so a failing ALTER still
// produced both warnings. Using a real sqlite3 database so the ALTER
// genuinely fails (sqlite has no MODIFY COLUMN syntax) instead of relying
// on a mocked exec.
func TestApplyColumnSyncDecisionKeepsWarningsWhenExecFails(t *testing.T) {
	engine, err := NewEngine("sqlite3", filepath.Join(t.TempDir(), "sync-exec-fail.db"))
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}
	defer engine.Close()

	if _, err = engine.Exec("CREATE TABLE sync_exec_fail (col INTEGER)"); err != nil {
		t.Fatalf("CREATE TABLE error = %v", err)
	}

	logger := &recordingSyncLogger{}
	engine.SetLogger(logger)

	session := engine.NewSession()
	defer session.Close()

	comparison := dialects.ColumnComparison{
		Type:     dialects.ColumnCompareField{Status: dialects.ColumnCompareDifferent, Expected: "INT", Actual: "BIGINT"},
		Expected: &schemas.Column{Name: "col", Default: "1", Nullable: true},
		Actual:   &schemas.Column{Name: "col", Default: "2", Nullable: false},
	}
	decision := columnSyncDecision{
		typeAction:   columnTypeSyncActionModify,
		warnDefault:  true,
		warnNullable: true,
	}

	warnings, execErr := applyColumnSyncDecision(session, "sync_exec_fail", "sync_exec_fail", comparison, decision)
	if execErr == nil {
		t.Fatalf("applyColumnSyncDecision() error = nil, want an error from the failing ALTER")
	}

	if len(logger.infofFormats) != 1 {
		t.Fatalf("len(logger.infofFormats) = %d, want 1 (the type-change announcement)", len(logger.infofFormats))
	}
	if len(warnings) != 2 {
		t.Fatalf("len(warnings) = %d, want 2 (default and nullable), still returned alongside the error", len(warnings))
	}

	if warnings[0].Kind != SyncWarningColumnDefaultMismatch || warnings[0].Expected != "1" || warnings[0].Actual != "2" {
		t.Fatalf("unexpected default warning: %+v", warnings[0])
	}
	wantDefaultWarn := "Table sync_exec_fail Column col db default is 2, struct default is 1"
	if warnings[0].Message != wantDefaultWarn {
		t.Fatalf("default warn message = %q, want %q", warnings[0].Message, wantDefaultWarn)
	}

	if warnings[1].Kind != SyncWarningColumnNullableMismatch || warnings[1].Expected != "true" || warnings[1].Actual != "false" {
		t.Fatalf("unexpected nullable warning: %+v", warnings[1])
	}
	wantNullableWarn := "Table sync_exec_fail Column col db nullable is false, struct nullable is true"
	if warnings[1].Message != wantNullableWarn {
		t.Fatalf("nullable warn message = %q, want %q", warnings[1].Message, wantNullableWarn)
	}
}

// TestApplyColumnSyncDecisionLogsWhenCommentSyncSkippedForTypeMismatch is
// the executed-path counterpart of
// TestBuildColumnSyncDecisionCommentSyncRequiresExactTypeMatch: it pins
// both that no SQL runs (session.exec would panic against this test
// engine's unconnected database) and that the skip is logged, not silent
// (xorm/xorm#2591's review finding). This logs at Infof, not Warnf: the
// skip fires whenever comparison.Type.Status is ColumnCompareEquivalent -
// a pair compareColumnTypes itself considers semantically the same type -
// which is exactly the category xorm/xorm#2583 and go-gitea/gitea#22275
// established must never warn, and unlike a genuine mismatch this
// condition can never be resolved (the comment can never be applied), so
// it would repeat on every startup forever if it warned.
func TestApplyColumnSyncDecisionLogsWhenCommentSyncSkippedForTypeMismatch(t *testing.T) {
	engine := newTestEngine(t)
	logger := &recordingSyncLogger{}
	engine.logger = logger
	session := engine.NewSession()
	defer session.Close()

	features := dialects.ColumnSyncFeatures{ColumnComment: true}
	comparison := dialects.ColumnComparison{
		Type:     dialects.ColumnCompareField{Status: dialects.ColumnCompareEquivalent, Expected: "DECIMAL(10,2)", Actual: "NUMERIC(19,4)", Reason: "base sql type name"},
		Comment:  dialects.ColumnCompareField{Status: dialects.ColumnCompareDifferent, Expected: "new", Actual: "old"},
		Expected: &schemas.Column{Name: "price", Length: 10, Length2: 2},
		Actual:   &schemas.Column{Name: "price", Length: 19, Length2: 4},
	}
	decision := buildColumnSyncDecision(features, comparison)

	if _, err := applyColumnSyncDecision(session, "tbl", "tbl", comparison, decision); err != nil {
		t.Fatalf("applyColumnSyncDecision() error = %v", err)
	}

	if len(logger.warnfFormats) != 0 {
		t.Fatalf("logger.warnfFormats = %v, want none: this must not warn, it is an Equivalent (not Different) type pair", logger.warnfFormats)
	}
	if len(logger.infofFormats) != 1 {
		t.Fatalf("len(logger.infofFormats) = %d, want 1 (the comment-sync-skipped notice)", len(logger.infofFormats))
	}

	wantInfo := "Table %s column %s comment not synced because db type is %s, struct type is %s"
	if logger.infofFormats[0] != wantInfo {
		t.Fatalf("comment-skipped info format = %q, want %q", logger.infofFormats[0], wantInfo)
	}
}

// varcharPairComparison builds the ColumnComparison a real dialect
// produces for a varchar/varchar pair whose length differs:
// compareColumnTypes's level 4 base-sql-type-name fallback never
// distinguishes that from a spelling-only synonym like NUMERIC/DECIMAL, so
// Type.Status is always ColumnCompareEquivalent here, never
// ColumnCompareEqual or ColumnCompareDifferent.
func varcharPairComparison(expectedType, actualType string, expectedLength, actualLength int64) dialects.ColumnComparison {
	return dialects.ColumnComparison{
		Type: dialects.ColumnCompareField{
			Status:   dialects.ColumnCompareEquivalent,
			Expected: expectedType,
			Actual:   actualType,
			Reason:   "base sql type name",
		},
		Expected: &schemas.Column{Name: "col", Length: expectedLength},
		Actual:   &schemas.Column{Name: "col", Length: actualLength, DefaultIsEmpty: true},
	}
}

// TestResolveVarcharWidenSyncActionExpands is the xorm/xorm#2588 fix:
// buildColumnSyncDecision recognizes a varchar/varchar pair independently
// of compareColumnTypes's ColumnCompareEquivalent status, so the sync
// policy can see the length difference and widen the column.
func TestResolveVarcharWidenSyncActionExpands(t *testing.T) {
	features := dialects.ColumnSyncFeatures{VarcharLengthChange: true}
	comparison := varcharPairComparison("VARCHAR(255)", "VARCHAR(64)", 255, 64)

	if got := resolveVarcharWidenSyncAction(features, comparison); got != columnTypeSyncActionModifyVarcharExpand {
		t.Fatalf("resolveVarcharWidenSyncAction() = %v, want columnTypeSyncActionModifyVarcharExpand", got)
	}
}

func TestResolveVarcharWidenSyncActionShrinkStaysSilent(t *testing.T) {
	features := dialects.ColumnSyncFeatures{VarcharLengthChange: true}
	comparison := varcharPairComparison("VARCHAR(64)", "VARCHAR(255)", 64, 255)

	if got := resolveVarcharWidenSyncAction(features, comparison); got != columnTypeSyncActionNone {
		t.Fatalf("resolveVarcharWidenSyncAction() = %v, want columnTypeSyncActionNone", got)
	}
}

func TestResolveVarcharWidenSyncActionUnsupportedDialectStaysSilent(t *testing.T) {
	features := dialects.ColumnSyncFeatures{VarcharLengthChange: false}
	comparison := varcharPairComparison("VARCHAR(255)", "VARCHAR(64)", 255, 64)

	if got := resolveVarcharWidenSyncAction(features, comparison); got != columnTypeSyncActionNone {
		t.Fatalf("resolveVarcharWidenSyncAction() = %v, want columnTypeSyncActionNone", got)
	}
}

// TestResolveVarcharWidenSyncActionUnboundedActualStaysSilent is the
// xorm/xorm#2588 review fix: postgres reports an unbounded "character
// varying" column with Length == 0, and 0 < N reads as "shorter" unless
// this is explicitly excluded - which would otherwise narrow an unbounded
// column into a bounded one via an ALTER TABLE ... TYPE varchar(N).
func TestResolveVarcharWidenSyncActionUnboundedActualStaysSilent(t *testing.T) {
	features := dialects.ColumnSyncFeatures{VarcharLengthChange: true}
	comparison := varcharPairComparison("VARCHAR(255)", "VARCHAR", 255, 0)

	if got := resolveVarcharWidenSyncAction(features, comparison); got != columnTypeSyncActionNone {
		t.Fatalf("resolveVarcharWidenSyncAction() = %v, want columnTypeSyncActionNone", got)
	}
}

// mssql renders TEXT as VARCHAR(MAX); a bounded database varchar must be
// converted when the dialect supports TextFromVarchar.
func TestResolveVarcharWidenSyncActionMaxModifies(t *testing.T) {
	features := dialects.ColumnSyncFeatures{TextFromVarchar: true, VarcharLengthChange: true}
	comparison := varcharPairComparison("VARCHAR(MAX)", "VARCHAR(64)", 0, 64)

	if got := resolveVarcharWidenSyncAction(features, comparison); got != columnTypeSyncActionModify {
		t.Fatalf("resolveVarcharWidenSyncAction() = %v, want columnTypeSyncActionModify", got)
	}
}

// mssql cannot ALTER a column to VARCHAR(MAX) while a default constraint,
// index or primary key depends on it, so the migration degrades to a warning.
func TestResolveVarcharWidenSyncActionMaxBlockedByDependenciesWarns(t *testing.T) {
	features := dialects.ColumnSyncFeatures{TextFromVarchar: true, VarcharLengthChange: true}

	withDefault := varcharPairComparison("VARCHAR(MAX)", "VARCHAR(64)", 0, 64)
	withDefault.Actual.DefaultIsEmpty = false
	withDefault.Actual.Default = "x"
	withIndex := varcharPairComparison("VARCHAR(MAX)", "VARCHAR(64)", 0, 64)
	withIndex.Actual.Indexes = map[string]int{"ix": schemas.IndexType}
	withPK := varcharPairComparison("VARCHAR(MAX)", "VARCHAR(64)", 0, 64)
	withPK.Actual.IsPrimaryKey = true

	for name, comparison := range map[string]dialects.ColumnComparison{"default": withDefault, "index": withIndex, "pk": withPK} {
		if got := resolveVarcharWidenSyncAction(features, comparison); got != columnTypeSyncActionWarnTextFromVarchar {
			t.Fatalf("%s: resolveVarcharWidenSyncAction() = %v, want columnTypeSyncActionWarnTextFromVarchar", name, got)
		}
	}
}

func TestIsVarcharToVarcharRequiresSameFamily(t *testing.T) {
	cases := []struct {
		expected, actual string
		want             bool
	}{
		{"VARCHAR(255)", "VARCHAR(64)", true},
		{"NVARCHAR(255)", "NVARCHAR(64)", true},
		{"VARCHAR(255)", "NVARCHAR(64)", false},
		{"NVARCHAR(255)", "VARCHAR(64)", false},
		{"TEXT", "VARCHAR(64)", false},
	}
	for _, c := range cases {
		if got := isVarcharToVarchar(c.expected, c.actual); got != c.want {
			t.Fatalf("isVarcharToVarchar(%q, %q) = %v, want %v", c.expected, c.actual, got, c.want)
		}
	}
}

func TestResolveVarcharWidenSyncActionNVarcharMaxModifies(t *testing.T) {
	features := dialects.ColumnSyncFeatures{TextFromVarchar: true, VarcharLengthChange: true}

	comparison := varcharPairComparison("NVARCHAR(MAX)", "NVARCHAR(64)", 0, 64)
	if got := resolveVarcharWidenSyncAction(features, comparison); got != columnTypeSyncActionModify {
		t.Fatalf("NVARCHAR(MAX): resolveVarcharWidenSyncAction() = %v, want columnTypeSyncActionModify", got)
	}

	comparison = varcharPairComparison("NVARCHAR(255)", "NVARCHAR(64)", 255, 64)
	if got := resolveVarcharWidenSyncAction(features, comparison); got != columnTypeSyncActionModifyVarcharExpand {
		t.Fatalf("NVARCHAR(255): resolveVarcharWidenSyncAction() = %v, want columnTypeSyncActionModifyVarcharExpand", got)
	}
}

func TestResolveVarcharWidenSyncActionMaxUnsupportedStaysSilent(t *testing.T) {
	features := dialects.ColumnSyncFeatures{VarcharLengthChange: true}
	comparison := varcharPairComparison("VARCHAR(MAX)", "VARCHAR(64)", 0, 64)

	if got := resolveVarcharWidenSyncAction(features, comparison); got != columnTypeSyncActionNone {
		t.Fatalf("resolveVarcharWidenSyncAction() = %v, want columnTypeSyncActionNone", got)
	}
}

// An actual VARCHAR(MAX) column reports Length == -1 and must not be touched.
func TestResolveVarcharWidenSyncActionMaxAlreadyUnboundedStaysSilent(t *testing.T) {
	features := dialects.ColumnSyncFeatures{TextFromVarchar: true, VarcharLengthChange: true}
	comparison := varcharPairComparison("VARCHAR(MAX)", "VARCHAR(MAX)", 0, -1)

	if got := resolveVarcharWidenSyncAction(features, comparison); got != columnTypeSyncActionNone {
		t.Fatalf("resolveVarcharWidenSyncAction() = %v, want columnTypeSyncActionNone", got)
	}
}

func TestMSSQLFeaturesEnableVarcharSync(t *testing.T) {
	features := mustInitTestDialect(t, schemas.MSSQL).Features().ColumnSync
	if !features.TextFromVarchar || !features.VarcharLengthChange {
		t.Fatalf("mssql ColumnSync = %+v, want TextFromVarchar and VarcharLengthChange enabled", features)
	}
}

// TestBuildColumnSyncDecisionVarcharPairWidens exercises the new arm end
// to end: a varchar/varchar pair with a widening-capable dialect must
// produce the expand action and must not also sync the comment (at most
// one ModifyColumnSQL per column).
func TestBuildColumnSyncDecisionVarcharPairWidens(t *testing.T) {
	features := dialects.ColumnSyncFeatures{VarcharLengthChange: true, ColumnComment: true}
	comparison := varcharPairComparison("VARCHAR(255)", "VARCHAR(64)", 255, 64)
	comparison.Comment = dialects.ColumnCompareField{Status: dialects.ColumnCompareDifferent, Expected: "new", Actual: "old"}

	decision := buildColumnSyncDecision(features, comparison)

	if decision.typeAction != columnTypeSyncActionModifyVarcharExpand {
		t.Fatalf("decision.typeAction = %v, want columnTypeSyncActionModifyVarcharExpand", decision.typeAction)
	}
	if decision.modifyComment {
		t.Fatalf("decision.modifyComment = true, want false: at most one ModifyColumnSQL must run per column")
	}
}

// TestBuildColumnSyncDecisionVarcharPairFallsThroughToCommentGate is the
// composition-bug regression found in review of the entangled
// xorm/xorm#2588/#2589/#2591 work: when the varchar arm resolves to no
// action (a shrink, an unbounded actual column, or a dialect without
// VarcharLengthChange, such as gbase8s), it must fall through to
// resolveCommentSyncDecision - the same shared gate every other arm uses -
// rather than syncing the comment unconditionally. A varchar/varchar pair
// whose lengths differ is always ColumnCompareEquivalent, never Equal, so
// the gate must refuse the comment here too: syncing "just" the comment
// would still run ModifyColumnSQL with the struct's full (narrower)
// column definition, silently shrinking the actual column. This is
// stricter than the varchar-widen fix's original behavior, which synced
// the comment unconditionally on this fall-through - that unconditional
// sync was the P1 bug: see
// TestBuildColumnSyncDecisionVarcharPairFallsThroughWhenTypesMatchExactly
// for the shape (a genuine length-preserving change) where the comment
// still does get synced.
func TestBuildColumnSyncDecisionVarcharPairFallsThroughToCommentGate(t *testing.T) {
	features := dialects.ColumnSyncFeatures{VarcharLengthChange: false, ColumnComment: true}
	comparison := varcharPairComparison("VARCHAR(255)", "VARCHAR(64)", 255, 64)
	comparison.Comment = dialects.ColumnCompareField{Status: dialects.ColumnCompareDifferent, Expected: "new", Actual: "old"}

	decision := buildColumnSyncDecision(features, comparison)

	if decision.typeAction != columnTypeSyncActionNone {
		t.Fatalf("decision.typeAction = %v, want columnTypeSyncActionNone", decision.typeAction)
	}
	if decision.modifyComment {
		t.Fatalf("decision.modifyComment = true, want false: a varchar length difference is never ColumnCompareEqual, so the shared gate must refuse the comment sync too")
	}
	if !decision.commentSkippedTypeMismatch {
		t.Fatalf("decision.commentSkippedTypeMismatch = false, want true so the skip is logged")
	}
}

// TestBuildColumnSyncDecisionVarcharPairFallsThroughWhenTypesMatchExactly
// is the positive counterpart: when the varchar arm's own Type.Status
// genuinely is ColumnCompareEqual (both sides render identically) and
// only the comment differs, the shared gate still lets the sync through
// via the fall-through path, exactly as it would from the plain comment
// arm.
func TestBuildColumnSyncDecisionVarcharPairFallsThroughWhenTypesMatchExactly(t *testing.T) {
	features := dialects.ColumnSyncFeatures{VarcharLengthChange: true, ColumnComment: true}
	comparison := dialects.ColumnComparison{
		Type:     dialects.ColumnCompareField{Status: dialects.ColumnCompareEqual, Expected: "VARCHAR(255)", Actual: "VARCHAR(255)"},
		Comment:  dialects.ColumnCompareField{Status: dialects.ColumnCompareDifferent, Expected: "new", Actual: "old"},
		Expected: &schemas.Column{Name: "col", Length: 255},
		Actual:   &schemas.Column{Name: "col", Length: 255},
	}

	decision := buildColumnSyncDecision(features, comparison)

	if decision.typeAction != columnTypeSyncActionNone {
		t.Fatalf("decision.typeAction = %v, want columnTypeSyncActionNone", decision.typeAction)
	}
	if !decision.modifyComment {
		t.Fatalf("decision.modifyComment = false, want true: a byte-identical varchar pair must still let its comment sync")
	}
}

// TestBuildColumnSyncDecisionBareVarcharTakesPriorityOverSizedPair pins
// arm 2's exclusivity (resolveBareVarcharSyncAction) over the new arm: a
// bare "VARCHAR" expected type against a sized actual column satisfies
// both arm 2's condition and the new arm's isVarcharToVarchar condition,
// and arm 2 (which always suppresses comment sync) must keep taking
// priority, exactly as it did before this fix.
func TestBuildColumnSyncDecisionBareVarcharTakesPriorityOverSizedPair(t *testing.T) {
	features := dialects.ColumnSyncFeatures{ColumnComment: true, VarcharLengthChange: true}
	comparison := varcharPairComparison(schemas.Varchar, "VARCHAR(255)", 0, 255)
	comparison.Comment = dialects.ColumnCompareField{Status: dialects.ColumnCompareDifferent, Expected: "new", Actual: "old"}

	decision := buildColumnSyncDecision(features, comparison)

	if decision.typeAction != columnTypeSyncActionNone {
		t.Fatalf("decision.typeAction = %v, want columnTypeSyncActionNone", decision.typeAction)
	}
	if decision.modifyComment {
		t.Fatalf("decision.modifyComment = true, want false: the bare-VARCHAR arm must still suppress comment sync")
	}
}

// commentOnlySyncTestDialect wraps a real dialect and reports
// implements dialects.ColumnCommentModifier, with ModifyColumnSQL and
// ModifyColumnCommentSQL each rendering a distinct, independently
// executable CREATE TABLE statement. This lets a test observe which of
// the two methods applyColumnSyncDecision actually invoked by checking
// which marker table exists afterwards, rather than by mocking
// session.exec itself. It deliberately does NOT set ColumnCommentOnly in
// its Features() override: columnSyncFeaturesFor (sync.go) is supposed to
// derive that flag from this type actually implementing
// ModifyColumnCommentSQL, and this test exercises that derivation rather
// than assuming it.
type commentOnlySyncTestDialect struct {
	dialects.Dialect
}

const (
	commentOnlySyncTestMarkerFullRewrite = "sync_test_marker_full_rewrite"
	commentOnlySyncTestMarkerCommentOnly = "sync_test_marker_comment_only"
)

func (d *commentOnlySyncTestDialect) Features() *dialects.DialectFeatures {
	features := *d.Dialect.Features()
	features.ColumnSync.ColumnComment = true
	return &features
}

func (d *commentOnlySyncTestDialect) ModifyColumnSQL(tableName string, col *schemas.Column) string {
	return "CREATE TABLE " + commentOnlySyncTestMarkerFullRewrite + " (x INTEGER)"
}

func (d *commentOnlySyncTestDialect) ModifyColumnCommentSQL(tableName string, col *schemas.Column) string {
	return "CREATE TABLE " + commentOnlySyncTestMarkerCommentOnly + " (x INTEGER)"
}

// TestApplyColumnSyncDecisionUsesCommentOnlyDDLWhenAvailable is the
// executed-path counterpart of
// TestBuildColumnSyncDecisionCommentOnlyDialectSyncsEquivalentPair: for a
// decision resolved through a comment-only dialect,
// applyColumnSyncDecision must run ModifyColumnCommentSQL's statement and
// must never run ModifyColumnSQL's, confirmed against a real (temp-file)
// sqlite3 database rather than through a side channel.
func TestApplyColumnSyncDecisionUsesCommentOnlyDDLWhenAvailable(t *testing.T) {
	engine, err := NewEngine("sqlite3", filepath.Join(t.TempDir(), "sync-comment-only.db"))
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}
	defer engine.Close()

	engine.dialect = &commentOnlySyncTestDialect{Dialect: engine.dialect}

	features := columnSyncFeaturesFor(engine.dialect)
	if !features.ColumnCommentOnly {
		t.Fatalf("columnSyncFeaturesFor(engine.dialect).ColumnCommentOnly = false, want true: engine.dialect implements dialects.ColumnCommentModifier")
	}
	comparison := dialects.ColumnComparison{
		Type:     dialects.ColumnCompareField{Status: dialects.ColumnCompareEquivalent, Expected: "INT", Actual: "INT(11)", Reason: "normalized sql type"},
		Comment:  dialects.ColumnCompareField{Status: dialects.ColumnCompareDifferent, Expected: "new", Actual: "old"},
		Expected: &schemas.Column{Name: "col"},
		Actual:   &schemas.Column{Name: "col"},
	}
	decision := buildColumnSyncDecision(features, comparison)
	if !decision.modifyComment || !decision.modifyCommentOnly {
		t.Fatalf("decision = %+v, want modifyComment && modifyCommentOnly", decision)
	}

	session := engine.NewSession()
	defer session.Close()

	if _, err := applyColumnSyncDecision(session, "tbl", "tbl", comparison, decision); err != nil {
		t.Fatalf("applyColumnSyncDecision() error = %v", err)
	}

	commentOnlyExists, err := engine.IsTableExist(commentOnlySyncTestMarkerCommentOnly)
	if err != nil {
		t.Fatalf("IsTableExist(%q) error = %v", commentOnlySyncTestMarkerCommentOnly, err)
	}
	if !commentOnlyExists {
		t.Fatalf("expected %q to exist: applyColumnSyncDecision must run ModifyColumnCommentSQL's statement", commentOnlySyncTestMarkerCommentOnly)
	}

	fullRewriteExists, err := engine.IsTableExist(commentOnlySyncTestMarkerFullRewrite)
	if err != nil {
		t.Fatalf("IsTableExist(%q) error = %v", commentOnlySyncTestMarkerFullRewrite, err)
	}
	if fullRewriteExists {
		t.Fatalf("expected %q to not exist: applyColumnSyncDecision must not run ModifyColumnSQL's statement for a comment-only decision", commentOnlySyncTestMarkerFullRewrite)
	}
}

// TestColumnSyncFeaturesForDerivesColumnCommentOnly pins the fix for the
// flag/implementation split found in review: ColumnSyncFeatures.ColumnCommentOnly
// must never be a hand-set literal a real dialect's Features() method can
// get wrong or forget; columnSyncFeaturesFor is the single place that
// sets it, and it does so purely from whether the dialect implements
// dialects.ColumnCommentModifier - so the flag and the capability are the
// same fact, checked twice (once here, once in applyColumnSyncDecision)
// but never able to disagree.
func TestColumnSyncFeaturesForDerivesColumnCommentOnly(t *testing.T) {
	sqliteDialect, err := dialects.OpenDialect("sqlite3", "file:test.db?mode=memory")
	if err != nil {
		t.Fatalf("OpenDialect(sqlite3) error = %v", err)
	}
	if _, ok := sqliteDialect.(dialects.ColumnCommentModifier); ok {
		t.Fatalf("sanity: sqlite3 must not implement dialects.ColumnCommentModifier")
	}
	if got := columnSyncFeaturesFor(sqliteDialect).ColumnCommentOnly; got {
		t.Fatalf("columnSyncFeaturesFor(sqlite3).ColumnCommentOnly = true, want false")
	}

	wrapped := &commentOnlySyncTestDialect{Dialect: sqliteDialect}
	if _, ok := dialects.Dialect(wrapped).(dialects.ColumnCommentModifier); !ok {
		t.Fatalf("sanity: commentOnlySyncTestDialect must implement dialects.ColumnCommentModifier")
	}
	if got := columnSyncFeaturesFor(wrapped).ColumnCommentOnly; !got {
		t.Fatalf("columnSyncFeaturesFor(wrapped).ColumnCommentOnly = false, want true")
	}
}

// commentOnlyClaimDialect claims (via decision.modifyCommentOnly) that a
// comment-only sync is available without implementing
// dialects.ColumnCommentModifier - the shape a hand-built
// columnSyncDecision (as tests elsewhere in this file build) could
// produce by mistake, or that a future bug in columnSyncFeaturesFor could
// produce.
type commentOnlyClaimDialect struct {
	dialects.Dialect
}

// TestApplyColumnSyncDecisionFailsLoudlyWhenCommentOnlyDialectMismatch
// pins the defensive branch in applyColumnSyncDecision: if
// decision.modifyCommentOnly is true but the dialect does not actually
// implement dialects.ColumnCommentModifier, applyColumnSyncDecision must
// return an error and must not fall back to ModifyColumnSQL's full
// rewrite - falling back silently would reintroduce exactly the
// type-rewriting side effect this whole comment-only path exists to
// prevent.
func TestApplyColumnSyncDecisionFailsLoudlyWhenCommentOnlyDialectMismatch(t *testing.T) {
	engine, err := NewEngine("sqlite3", filepath.Join(t.TempDir(), "sync-comment-only-mismatch.db"))
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}
	defer engine.Close()

	engine.dialect = &commentOnlyClaimDialect{Dialect: engine.dialect}
	if _, ok := engine.dialect.(dialects.ColumnCommentModifier); ok {
		t.Fatalf("sanity: commentOnlyClaimDialect must not implement dialects.ColumnCommentModifier")
	}

	comparison := dialects.ColumnComparison{
		Type:     dialects.ColumnCompareField{Status: dialects.ColumnCompareEquivalent, Expected: "INT", Actual: "INT(11)"},
		Comment:  dialects.ColumnCompareField{Status: dialects.ColumnCompareDifferent, Expected: "new", Actual: "old"},
		Expected: &schemas.Column{Name: "col"},
		Actual:   &schemas.Column{Name: "col"},
	}
	decision := columnSyncDecision{modifyComment: true, modifyCommentOnly: true}

	session := engine.NewSession()
	defer session.Close()

	_, err = applyColumnSyncDecision(session, "tbl", "tbl", comparison, decision)
	if err == nil {
		t.Fatalf("applyColumnSyncDecision() error = nil, want an error: the dialect does not implement dialects.ColumnCommentModifier")
	}
}

// TestMSSQLUUIDSyncKeepsStringFamily checks that Sync widens a shorter column
// for a UUID field only within the same string family. UUID follows the
// configured default varchar type, which must not turn an existing VARCHAR
// column into NVARCHAR or the reverse (xorm/xorm#2344).
func TestMSSQLUUIDSyncKeepsStringFamily(t *testing.T) {
	const (
		none   = columnTypeSyncActionNone
		expand = columnTypeSyncActionModifyVarcharExpand
	)
	tests := []struct {
		defaultVarchar string
		actual         string
		length         int64
		want           columnTypeSyncAction
	}{
		{"VARCHAR", schemas.Varchar, 36, expand},
		{"VARCHAR", schemas.Varchar, 40, none},
		{"VARCHAR", schemas.Varchar, 64, none},
		{"VARCHAR", schemas.Varchar, -1, none},
		{"VARCHAR", schemas.NVarchar, 36, none},
		{"VARCHAR", schemas.NVarchar, 40, none},
		{"VARCHAR", schemas.NVarchar, -1, none},
		{"NVARCHAR", schemas.NVarchar, 36, expand},
		{"NVARCHAR", schemas.NVarchar, 40, none},
		{"NVARCHAR", schemas.NVarchar, 64, none},
		{"NVARCHAR", schemas.NVarchar, -1, none},
		{"NVARCHAR", schemas.Varchar, 36, none},
		{"NVARCHAR", schemas.Varchar, 40, none},
		{"NVARCHAR", schemas.Varchar, -1, none},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s/%s(%d)", tt.defaultVarchar, tt.actual, tt.length), func(t *testing.T) {
			dialect := mustInitTestDialect(t, schemas.MSSQL)
			dialect.SetParams(map[string]string{"DEFAULT_VARCHAR": tt.defaultVarchar})

			comparison := dialect.CompareColumns(
				&schemas.Column{Name: "uuid", SQLType: schemas.SQLType{Name: schemas.Uuid}},
				&schemas.Column{Name: "uuid", SQLType: schemas.SQLType{Name: tt.actual}, Length: tt.length},
			)
			decision := buildColumnSyncDecision(columnSyncFeaturesFor(dialect), comparison)
			if decision.typeAction != tt.want {
				t.Fatalf("typeAction = %v, want %v (%+v)", decision.typeAction, tt.want, comparison.Type)
			}
			if tt.want == expand {
				want := "[uuid] " + tt.actual + "(40)"
				if sql := dialect.ModifyColumnSQL("attachment", comparison.Expected); !strings.Contains(sql, want) {
					t.Fatalf("ModifyColumnSQL = %q, want it to contain %q", sql, want)
				}
			}
		})
	}
}
