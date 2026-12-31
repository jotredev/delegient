package sqlite

import "testing"

// Existing ideas keep the order the wall showed before the person could drag
// them: most recently active first, numbered per project.
func TestPlanningIdeaPositionMigrationKeepsTheShownOrder(t *testing.T) {
	const baseline int64 = 20261230045156774
	db := openMigratedDatabaseCopy(t, baseline)
	mustExec(t, db, `INSERT INTO projects(id,path,registered_at) VALUES ('a','/tmp/a',CURRENT_TIMESTAMP), ('b','/tmp/b',CURRENT_TIMESTAMP)`)
	mustExec(t, db, `INSERT INTO planning_ideas(id,project_id,title,author,created_at,updated_at) VALUES
		('old','a','Old','user','2026-12-01','2026-12-01'),
		('new','a','New','user','2026-12-02','2026-12-03'),
		('tie','a','Tie','user','2026-12-02','2026-12-03'),
		('other','b','Other','user','2026-12-02','2026-12-02')`)

	upTo(t, db, 20261230175502898)

	var got string
	if err := db.QueryRow(`SELECT group_concat(project_id || ':' || id || ':' || position, ' ')
		FROM (SELECT * FROM planning_ideas ORDER BY project_id, position)`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want := "a:new:1 a:tie:2 a:old:3 b:other:1"; got != want {
		t.Fatalf("positions = %q, want %q", got, want)
	}
	downTo(t, db, baseline)
}
