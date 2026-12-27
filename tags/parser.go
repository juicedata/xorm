// Copyright 2020 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tags

import (
	"encoding/gob"
	"errors"
	"reflect"
	"strings"
	"sync"
	"time"
	"unicode"

	"xorm.io/xorm/caches"
	"xorm.io/xorm/convert"
	"xorm.io/xorm/dialects"
	"xorm.io/xorm/names"
	"xorm.io/xorm/schemas"
)

// ErrUnsupportedType represents an unsupported type error
var ErrUnsupportedType = errors.New("unsupported type")

// TableIndices is an interface that describes structs that provide additional index information above that which is automatically parsed
type TableIndices interface {
	TableIndices() []*schemas.Index
}

var tpTableIndices = reflect.TypeOf((*TableIndices)(nil)).Elem()

type TableCollations interface {
	TableCollations() []*schemas.Collation
}

var tpTableCollations = reflect.TypeOf((*TableCollations)(nil)).Elem()

// Parser represents a parser for xorm tag
type Parser struct {
	identifier   string
	dialect      dialects.Dialect
	columnMapper names.Mapper
	tableMapper  names.Mapper
	handlers     map[string]Handler
	cacherMgr    *caches.Manager
	tableCache   sync.Map // map[reflect.Type]*schemas.Table
	// warningCache holds the warnings found while parsing each cached type.
	// They are kept apart from schemas.Table so they are only reachable by
	// the code that asked for them (Sync), not through TableInfo.
	warningCache sync.Map // map[reflect.Type][]Warning
}

// NewParser creates a tag parser
func NewParser(identifier string, dialect dialects.Dialect, tableMapper, columnMapper names.Mapper, cacherMgr *caches.Manager) *Parser {
	return &Parser{
		identifier:   identifier,
		dialect:      dialect,
		tableMapper:  tableMapper,
		columnMapper: columnMapper,
		handlers:     defaultTagHandlers,
		cacherMgr:    cacherMgr,
	}
}

// GetTableMapper returns table mapper
func (parser *Parser) GetTableMapper() names.Mapper {
	return parser.tableMapper
}

// SetTableMapper sets table mapper
func (parser *Parser) SetTableMapper(mapper names.Mapper) {
	parser.ClearCaches()
	parser.tableMapper = mapper
}

// GetColumnMapper returns column mapper
func (parser *Parser) GetColumnMapper() names.Mapper {
	return parser.columnMapper
}

// SetColumnMapper sets column mapper
func (parser *Parser) SetColumnMapper(mapper names.Mapper) {
	parser.ClearCaches()
	parser.columnMapper = mapper
}

// SetIdentifier sets tag identifier
func (parser *Parser) SetIdentifier(identifier string) {
	parser.ClearCaches()
	parser.identifier = identifier
}

// ParseWithCache parse a struct with cache
func (parser *Parser) ParseWithCache(v reflect.Value) (*schemas.Table, error) {
	table, _, err := parser.ParseWithCacheAndWarnings(v)
	return table, err
}

// ParseWithCacheAndWarnings is ParseWithCache that also returns the
// non-fatal warnings found while parsing the struct's tags (such as a tag
// that looks like an unrecognised SQL type name). The warnings are cached
// with the table and are the same on every call.
func (parser *Parser) ParseWithCacheAndWarnings(v reflect.Value) (*schemas.Table, []Warning, error) {
	t := v.Type()
	tableI, ok := parser.tableCache.Load(t)
	if ok {
		var warnings []Warning
		if w, ok := parser.warningCache.Load(t); ok {
			warnings = w.([]Warning)
		}
		return tableI.(*schemas.Table), append([]Warning(nil), warnings...), nil
	}

	table, warnings, err := parser.parse(v)
	if err != nil {
		return nil, nil, err
	}

	// gob panics when a type is registered both as T and as *T, so always
	// register *T whatever form v has: beans are cached as pointers and the
	// code reading them back expects pointers. Do it before storing the table,
	// so that a reader that finds the table can already encode its beans.
	if parser.cacherMgr.GetDefaultCacher() != nil {
		gob.Register(reflect.New(table.Type).Interface())
	}

	// Store the warnings first so a reader that finds the table also finds
	// its warnings.
	parser.warningCache.Store(t, warnings)
	parser.tableCache.Store(t, table)

	return table, append([]Warning(nil), warnings...), nil
}

// ClearCacheTable removes the database mapper of a type from the cache
func (parser *Parser) ClearCacheTable(t reflect.Type) {
	parser.tableCache.Delete(t)
	parser.warningCache.Delete(t)
}

// ClearCaches removes all the cached table information parsed by structs
func (parser *Parser) ClearCaches() {
	parser.tableCache = sync.Map{}
	parser.warningCache = sync.Map{}
}

func addIndex(indexName string, table *schemas.Table, col *schemas.Column, indexType int) {
	if index, ok := table.Indexes[indexName]; ok {
		index.AddColumn(col.Name)
		col.Indexes[index.Name] = indexType
	} else {
		index := schemas.NewIndex(indexName, indexType)
		index.AddColumn(col.Name)
		table.AddIndex(index)
		col.Indexes[index.Name] = indexType
	}
}

// ErrIgnoreField represents an error to ignore field
var ErrIgnoreField = errors.New("field will be ignored")

func (parser *Parser) getSQLTypeByType(t reflect.Type) (schemas.SQLType, error) {
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	if t.Kind() == reflect.Struct {
		v, ok := parser.tableCache.Load(t)
		if ok {
			pkCols := v.(*schemas.Table).PKColumns()
			if len(pkCols) == 1 {
				return pkCols[0].SQLType, nil
			}
			if len(pkCols) > 1 {
				return schemas.SQLType{}, errors.New("unsupported mulitiple primary key on cascade")
			}
		}
	}
	return schemas.Type2SQLType(t), nil
}

func (parser *Parser) parseFieldWithNoTag(fieldIndex int, field reflect.StructField, fieldValue reflect.Value) (*schemas.Column, error) {
	var sqlType schemas.SQLType
	hasAddrConversion := false
	if fieldValue.CanAddr() {
		_, hasAddrConversion = fieldValue.Addr().Interface().(convert.Conversion)
	}
	if _, ok := fieldValue.Interface().(convert.Conversion); ok || hasAddrConversion {
		sqlType = schemas.SQLType{Name: schemas.Text}
	} else {
		var err error
		sqlType, err = parser.getSQLTypeByType(field.Type)
		if err != nil {
			return nil, err
		}
	}
	col := schemas.NewColumn(parser.columnMapper.Obj2Table(field.Name),
		field.Name, sqlType, sqlType.DefaultLength,
		sqlType.DefaultLength2, true)
	col.FieldIndex = []int{fieldIndex}

	fieldNameUpper := strings.ToUpper(col.FieldName)
	if field.Type.Kind() == reflect.Int64 && (strings.EqualFold(col.FieldName, "ID") || strings.HasSuffix(fieldNameUpper, ".ID")) {
		col.IsAutoIncrement = true
		col.IsPrimaryKey = true
		col.Nullable = false
	}
	return col, nil
}

func (parser *Parser) parseFieldWithTags(table *schemas.Table, fieldIndex int, field reflect.StructField, fieldValue reflect.Value, tags []tag) (*schemas.Column, []Warning, error) {
	col := &schemas.Column{
		FieldName:       field.Name,
		FieldIndex:      []int{fieldIndex},
		Nullable:        true,
		IsPrimaryKey:    false,
		IsAutoIncrement: false,
		MapType:         schemas.TWOSIDES,
		Indexes:         make(map[string]int),
		DefaultIsEmpty:  true,
	}

	ctx := Context{
		table:      table,
		col:        col,
		fieldValue: fieldValue,
		indexNames: make(map[string]int),
		parser:     parser,
	}

	for j, tag := range tags {
		if ctx.ignoreNext {
			ctx.ignoreNext = false
			continue
		}

		ctx.tag = tag
		ctx.tagUname = strings.ToUpper(tag.name)

		if j > 0 {
			ctx.preTag = strings.ToUpper(tags[j-1].name)
		}
		if j < len(tags)-1 {
			ctx.nextTag = tags[j+1].name
		} else {
			ctx.nextTag = ""
		}

		if h, ok := parser.handlers[ctx.tagUname]; ok {
			if err := h(&ctx); err != nil {
				// Keep what the handler found even when it ends the field
				// early (extends returns ErrIgnoreField after moving the
				// embedded struct's columns onto the table).
				return nil, ctx.warnings, err
			}
		} else {
			if strings.HasPrefix(ctx.tag.name, "'") && strings.HasSuffix(ctx.tag.name, "'") {
				col.Name = ctx.tag.name[1 : len(ctx.tag.name)-1]
			} else {
				if looksLikeUnknownSQLType(ctx.tag.name, ctx.tag.params) {
					ctx.warnings = append(ctx.warnings, unknownSQLTypeWarning(field.Name, ctx.tag))
				}
				col.Name = ctx.tag.name
			}
		}

		if ctx.hasCacheTag {
			if parser.cacherMgr.GetDefaultCacher() != nil {
				parser.cacherMgr.SetCacher(table.Name, parser.cacherMgr.GetDefaultCacher())
			} else {
				parser.cacherMgr.SetCacher(table.Name, caches.NewLRUCacher2(caches.NewMemoryStore(), time.Hour, 10000))
			}
		}
		if ctx.hasNoCacheTag {
			parser.cacherMgr.SetCacher(table.Name, nil)
		}
	}

	if col.SQLType.Name == "" {
		switch {
		case col.IsJSONB: // check is jsonb first because it is also json
			col.SQLType = schemas.SQLType{Name: schemas.Jsonb}
		case col.IsJSON:
			col.SQLType = schemas.SQLType{Name: schemas.Json}
		default:
			var err error
			col.SQLType, err = parser.getSQLTypeByType(field.Type)
			if err != nil {
				return nil, nil, err
			}
		}
	}
	if ctx.isUnsigned && col.SQLType.IsNumeric() && !strings.HasPrefix(col.SQLType.Name, "UNSIGNED") {
		col.SQLType.Name = "UNSIGNED " + col.SQLType.Name
	}

	parser.dialect.SQLType(col)
	if col.Length == 0 {
		col.Length = col.SQLType.DefaultLength
	}
	if col.Length2 == 0 {
		col.Length2 = col.SQLType.DefaultLength2
	}
	if col.Name == "" {
		col.Name = parser.columnMapper.Obj2Table(field.Name)
	}

	if ctx.isUnique {
		ctx.indexNames[col.Name] = schemas.UniqueType
	} else if ctx.isIndex {
		ctx.indexNames[col.Name] = schemas.IndexType
	}

	for indexName, indexType := range ctx.indexNames {
		addIndex(indexName, table, col, indexType)
	}

	return col, ctx.warnings, nil
}

func (parser *Parser) parseField(table *schemas.Table, fieldIndex int, field reflect.StructField, fieldValue reflect.Value) (*schemas.Column, []Warning, error) {
	if isNotTitle(field.Name) {
		return nil, nil, ErrIgnoreField
	}

	var (
		tag       = field.Tag
		ormTagStr = strings.TrimSpace(tag.Get(parser.identifier))
	)
	if ormTagStr == "-" {
		return nil, nil, ErrIgnoreField
	}
	if ormTagStr == "" {
		col, err := parser.parseFieldWithNoTag(fieldIndex, field, fieldValue)
		return col, nil, err
	}
	tags, err := splitTag(ormTagStr)
	if err != nil {
		return nil, nil, err
	}
	return parser.parseFieldWithTags(table, fieldIndex, field, fieldValue, tags)
}

func isNotTitle(n string) bool {
	for _, c := range n {
		return unicode.IsLower(c)
	}
	return true
}

// Parse parses a struct as a table information
func (parser *Parser) Parse(v reflect.Value) (*schemas.Table, error) {
	table, _, err := parser.parse(v)
	return table, err
}

// parse is Parse that also returns the non-fatal warnings found in the
// struct's tags.
func (parser *Parser) parse(v reflect.Value) (*schemas.Table, []Warning, error) {
	t := v.Type()
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
		v = v.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil, nil, ErrUnsupportedType
	}

	var warnings []Warning
	table := schemas.NewEmptyTable()
	table.Type = t
	table.Name = names.GetTableName(parser.tableMapper, v)
	table.Comment = names.GetTableComment(v)

	for i := 0; i < t.NumField(); i++ {
		col, fieldWarnings, err := parser.parseField(table, i, t.Field(i), v.Field(i))
		warnings = append(warnings, fieldWarnings...)
		if err == ErrIgnoreField {
			continue
		} else if err != nil {
			return nil, nil, err
		}

		table.AddColumn(col)
	} // end for

	indices := tableIndices(v)
	for _, index := range indices {
		// Override old information
		if oldIndex, ok := table.Indexes[index.Name]; ok {
			for _, colName := range oldIndex.Cols {
				col := table.GetColumn(colName)
				if col == nil {
					return nil, nil, ErrUnsupportedType
				}
				delete(col.Indexes, index.Name)
			}
		}
		table.AddIndex(index)
		for _, colName := range index.Cols {
			col := table.GetColumn(colName)
			if col == nil {
				return nil, nil, ErrUnsupportedType
			}
			col.Indexes[index.Name] = index.Type
		}
	}

	collations := tableCollations(v)
	for _, collation := range collations {
		if collation.Name == "" {
			continue
		}
		if collation.Column == "" {
			table.Collation = collation.Name
		} else {
			col := table.GetColumn(collation.Column)
			if col == nil {
				return nil, nil, ErrUnsupportedType
			}
			col.Collation = collation.Name // this may override definition in struct tag
		}
	}

	return table, warnings, nil
}

func tableIndices(v reflect.Value) []*schemas.Index {
	if v.Type().Implements(tpTableIndices) {
		return v.Interface().(TableIndices).TableIndices()
	}

	if v.Kind() == reflect.Ptr {
		v = v.Elem()
		if v.Type().Implements(tpTableIndices) {
			return v.Interface().(TableIndices).TableIndices()
		}
	} else if v.CanAddr() {
		v1 := v.Addr()
		if v1.Type().Implements(tpTableIndices) {
			return v1.Interface().(TableIndices).TableIndices()
		}
	}
	return nil
}

func tableCollations(v reflect.Value) []*schemas.Collation {
	if v.Type().Implements(tpTableCollations) {
		return v.Interface().(TableCollations).TableCollations()
	}

	if v.Kind() == reflect.Ptr {
		v = v.Elem()
		if v.Type().Implements(tpTableCollations) {
			return v.Interface().(TableCollations).TableCollations()
		}
	} else if v.CanAddr() {
		v1 := v.Addr()
		if v1.Type().Implements(tpTableCollations) {
			return v1.Interface().(TableCollations).TableCollations()
		}
	}
	return nil
}
