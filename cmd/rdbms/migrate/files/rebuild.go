package files

import (
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// tableRebuild describes how one table is replaced by a table of a new shape.
type tableRebuild struct {
	table string
	// create is the CREATE TABLE statement of the new table under its final name.
	create string
	// columns are the columns of the new table that receive the copied rows; selects are the expressions over
	// the old table that fill them, in the same order. where, when set, filters the rows that are copied.
	columns []string
	selects []string
	where   string
	// after are the statements that run once the old table is gone: the indexes of the new table.
	after []string
}

// rebuildTable replaces a table with a new definition inside the transaction db belongs to, with foreign keys on:
// the old table is renamed to <table>_legacy, the new one created, the rows copied, the old table dropped, the
// AUTOINCREMENT high-water mark kept and the foreign keys of the new table checked. A table that another table
// references is refused, because renaming it would rewrite the foreign keys that point at it. Any error leaves the
// rollback to the caller's transaction.
func rebuildTable(db *gorm.DB, plan tableRebuild) error {
	legacy := plan.table + "_legacy"
	if err := refuseReferencedTable(db, plan.table); err != nil {
		return err
	}
	highWater, hasHighWater, err := sequenceOf(db, plan.table)
	if err != nil {
		return err
	}

	copyStatement := fmt.Sprintf("INSERT INTO %s (%s) SELECT %s FROM %s", plan.table, strings.Join(plan.columns, ", "), strings.Join(plan.selects, ", "), legacy)
	if plan.where != "" {
		copyStatement += " WHERE " + plan.where
	}
	statements := []string{
		fmt.Sprintf("ALTER TABLE %s RENAME TO %s", plan.table, legacy),
		plan.create,
		copyStatement,
		fmt.Sprintf("DROP TABLE %s", legacy),
	}
	statements = append(statements, plan.after...)
	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("rebuild %s: %w", plan.table, err)
		}
	}
	if hasHighWater {
		if err := keepSequence(db, plan.table, highWater); err != nil {
			return err
		}
	}
	return checkForeignKeys(db, plan.table)
}

// refuseReferencedTable fails when another table has a foreign key to table.
func refuseReferencedTable(db *gorm.DB, table string) error {
	var referencing []string
	err := db.Raw(`SELECT DISTINCT m.name FROM sqlite_master m, pragma_foreign_key_list(m.name) f
		WHERE m.type = 'table' AND f."table" = ? COLLATE NOCASE AND m.name != ? COLLATE NOCASE`, table, table).Scan(&referencing).Error
	if err != nil {
		return fmt.Errorf("look for tables that reference %s: %w", table, err)
	}
	if len(referencing) > 0 {
		return fmt.Errorf("%s is referenced by %s; it cannot be rebuilt in a transaction", table, strings.Join(referencing, ", "))
	}
	return nil
}

// sequenceOf reads the AUTOINCREMENT high-water mark of table, if the table has one.
func sequenceOf(db *gorm.DB, table string) (int64, bool, error) {
	hasSequences, err := tableExists(db, "sqlite_sequence")
	if err != nil || !hasSequences {
		return 0, false, err
	}
	var rows []int64
	if err := db.Raw("SELECT seq FROM sqlite_sequence WHERE name = ?", table).Scan(&rows).Error; err != nil {
		return 0, false, fmt.Errorf("read the sequence of %s: %w", table, err)
	}
	if len(rows) == 0 {
		return 0, false, nil
	}
	return rows[0], true, nil
}

// keepSequence raises the AUTOINCREMENT high-water mark of the rebuilt table to at least highWater.
func keepSequence(db *gorm.DB, table string, highWater int64) error {
	update := db.Exec("UPDATE sqlite_sequence SET seq = max(seq, ?) WHERE name = ?", highWater, table)
	if update.Error != nil {
		return fmt.Errorf("keep the sequence of %s: %w", table, update.Error)
	}
	if update.RowsAffected > 0 {
		return nil
	}
	if err := db.Exec("INSERT INTO sqlite_sequence (name, seq) VALUES (?, ?)", table, highWater).Error; err != nil {
		return fmt.Errorf("keep the sequence of %s: %w", table, err)
	}
	return nil
}

// checkForeignKeys fails with the first violation PRAGMA foreign_key_check reports for table.
func checkForeignKeys(db *gorm.DB, table string) error {
	var violations []struct {
		Parent string
		RowID  *int64
	}
	if err := db.Raw(fmt.Sprintf(`SELECT "table" AS parent, rowid AS row_id FROM pragma_foreign_key_check('%s') LIMIT 1`, table)).Scan(&violations).Error; err != nil {
		return fmt.Errorf("check the foreign keys of %s: %w", table, err)
	}
	if len(violations) > 0 {
		return fmt.Errorf("rebuild %s: foreign key violation against %s", table, violations[0].Parent)
	}
	return nil
}
