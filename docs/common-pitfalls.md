# Common pitfalls

A checklist of behaviours that regularly surprise xorm users. Each entry
describes the current behaviour and the recommended way to deal with it.
See also [#2615](https://gitea.com/xorm/xorm/issues/2615).

## Update without a condition

`engine.Update(&bean)` without any `Where`, `ID` or condition bean updates
every row of the table. Enable the guard once, when creating the engine:

```go
engine.SetOptions(xorm.WithRequireUpdateCond(true))
```

`Update` then returns `xorm.ErrNeedUpdateCond` when no condition is given
(a `Limit` also counts as a condition). It is off by default for backward
compatibility.

## Partial table migrations

`Sync` makes the database match the struct, which includes **dropping indexes
and unique constraints that are not declared on the struct**. When you only
sync some tables, or indexes were created by hand or by a migration, use
`SyncWithOptions` to keep them:

```go
_, err := engine.SyncWithOptions(xorm.SyncOptions{
	IgnoreDropIndices: true, // never drop indexes
	// IgnoreIndices:  true, // do not add or drop indexes
	// IgnoreConstrains: true, // do not touch unique constraints
}, new(MyTable))
```

If a program calls `Sync` on every start, declare every index created by a
migration on the struct too (also in backported branches), otherwise the next
start drops it. `Sync` only logs a warning when nullability or the default
value differs; change those with an explicit migration.

## Inserting rows with preset IDs

xorm does not adjust identity or sequence state when you insert explicit
values into an auto-increment column:

- MSSQL needs `SET IDENTITY_INSERT <table> ON` on the same connection (use a
  session/transaction) and `OFF` afterwards.
- PostgreSQL does not advance the sequence. Afterwards run, for example,
  `SELECT setval(pg_get_serial_sequence('table', 'id'), (SELECT MAX(id) FROM table))`.

## Struct conditions skip zero values

Non-zero fields of a bean passed to `Get`, `Find`, `Count`, `Delete`, `Exist`
or `Update` (as the condition bean) become conditions; zero values are
ignored. `Get(&Reaction{IssueID: 1})` therefore does not filter on `CommentID`, and
may return a comment reaction instead of an issue reaction. When a zero value matters, use
`Where`, `builder.Eq` or `MustCols`:

```go
engine.Where(builder.Eq{"issue_id": 1, "comment_id": 0}).Get(&r)
```

## Struct updates skip zero values

`Update(&bean)` only writes non-zero fields. To write zero values:

- `Cols("a", "b")` writes exactly these columns.
- `AllCols()` writes every column.
- `MustCols("a")` writes these columns even if they are zero.

Things to watch out for:

- `Cols` silently ignores names that do not match a column, so a typo
  updates nothing for that column. Enable `engine.SetOptions(xorm.WithStrictCols(true))`
  to make `Update` and struct `Insert` return `xorm.ErrUnknownColumn` for
  unknown names in `Cols`, `MustCols` and `Omit`.
- A column tagged `updated` is always written with the current time. Use
  `NoAutoTime()` to avoid it.
- `Update` on a bool field needs `UseBool` / `Cols` / `MustCols`.

## Soft delete (`xorm:"deleted"`) columns

xorm treats both the zero value and `NULL` as "not deleted". Hand-written
SQL or `Where` conditions on such a column must accept both, for example
for a nullable time column:

```go
engine.Where("deleted_at IS NULL OR deleted_at = ?", zeroTime)
```

Queries built by xorm (`Get`, `Find`, `Update`, ...) already add the right
condition; use `Unscoped()` to include soft deleted rows. For hand-written
conditions, joins and sub queries get the same condition from
`engine.SoftDeleteCond(new(MyTable), "alias")`:

```go
cond, err := engine.SoftDeleteCond(new(Issue), "issue")
engine.Table("issue").Join("INNER", "repo", "repo.id = issue.repo_id").
	Where(cond).Find(&list)
```

## Database specific limits

- `ForUpdate()` supports MySQL, PostgreSQL, Oracle, and Dameng. Use it inside
  a transaction. Other built-in dialects return an error.
- Oracle cannot combine `FOR UPDATE` with `OFFSET ... FETCH` in the same query
  block. Xorm uses `ROWNUM` for simple limits (including `Get()`). Ordered or
  offset pages use a `ROWID` subquery and require a single table. Order by
  table columns rather than select-list aliases or positions in this case.
- MSSQL cannot compare `TEXT` columns with `=` in struct conditions (use
  `NVARCHAR(MAX)`/`VARCHAR(n)` or a different column type) and rejects
  inserts of more than 1000 rows in one statement (insert in batches).

## Stable pagination

`Limit` with `OrderBy` on a non-unique column may return overlapping or
missing rows across pages. Always add a unique tiebreaker, usually the
primary key:

```go
engine.OrderBy("created_unix DESC, id DESC").Limit(20, offset).Find(&list)
```
