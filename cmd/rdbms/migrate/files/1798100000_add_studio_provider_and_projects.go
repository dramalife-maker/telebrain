package files

import "gorm.io/gorm"

// Migrate1798100000 of the AI Provider and the projects of a studio
type Migrate1798100000 struct {
}

// GetDescription of Migrate
func (*Migrate1798100000) GetDescription() string {
	return "studios 新增 provider_id，新增 studio_projects：工作室用的 AI Provider 與可用的專案"
}

// studioProjectsTable lists the projects a studio may use, as agent_projects does for an agent. A deleted project or
// studio takes its rows with it.
const studioProjectsTable = `
CREATE TABLE IF NOT EXISTS studio_projects (
  studio_id  INTEGER NOT NULL REFERENCES studios(id) ON DELETE CASCADE,
  project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  PRIMARY KEY (studio_id, project_id)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_studio_projects_project ON studio_projects (project_id);
`

// Up adds provider_id when it is not there yet and creates studio_projects. provider_id has no foreign key: a studio
// whose provider is gone stays and is refused at assignment. It is NULL for a studio made before the provider was kept.
func (*Migrate1798100000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := ensureColumns(tx, []columnDefinition{
			{table: "studios", column: "provider_id", definition: "INTEGER CHECK (provider_id IS NULL OR (typeof(provider_id) = 'integer' AND provider_id > 0))"},
		}); err != nil {
			return err
		}
		return tx.Exec(studioProjectsTable).Error
	})
}
