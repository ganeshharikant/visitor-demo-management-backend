package store

import (
	"database/sql"
	"strconv"
)

func Migrate(db *sql.DB) error {
	const schema = `PRAGMA foreign_keys = ON;
 CREATE TABLE IF NOT EXISTS visitors (
  id INTEGER PRIMARY KEY AUTOINCREMENT, customer_name TEXT NOT NULL, company_name TEXT NOT NULL,
  email TEXT NOT NULL, phone TEXT NOT NULL, industry_type TEXT NOT NULL, industry_city TEXT NOT NULL,
  industry_state TEXT NOT NULL, visiting_card TEXT NOT NULL DEFAULT '', demo_requested INTEGER NOT NULL DEFAULT 0,
  demo_status TEXT NOT NULL DEFAULT 'pending', created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
 );
 CREATE TABLE IF NOT EXISTS presenters (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL UNIQUE);
 CREATE TABLE IF NOT EXISTS feedback_questions (id INTEGER PRIMARY KEY, prompt TEXT NOT NULL, input_type TEXT NOT NULL DEFAULT 'text', options TEXT NOT NULL DEFAULT '', required INTEGER NOT NULL DEFAULT 0);
 CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY);
 INSERT OR IGNORE INTO schema_migrations(version) VALUES(1);
 CREATE TABLE IF NOT EXISTS demo_feedback (
  id INTEGER PRIMARY KEY AUTOINCREMENT, visitor_id INTEGER NOT NULL REFERENCES visitors(id), presenter_id INTEGER NOT NULL REFERENCES presenters(id),
  demo_status TEXT NOT NULL DEFAULT 'given', notes TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
 );
 CREATE TABLE IF NOT EXISTS demo_feedback_answers (id INTEGER PRIMARY KEY AUTOINCREMENT, feedback_id INTEGER NOT NULL REFERENCES demo_feedback(id) ON DELETE CASCADE, question_id INTEGER NOT NULL, answer TEXT NOT NULL DEFAULT '');
 CREATE TABLE IF NOT EXISTS feedback_images (id INTEGER PRIMARY KEY AUTOINCREMENT, feedback_id INTEGER NOT NULL REFERENCES demo_feedback(id) ON DELETE CASCADE, path TEXT NOT NULL, original_name TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS email_logs (id INTEGER PRIMARY KEY AUTOINCREMENT, visitor_id INTEGER NOT NULL REFERENCES visitors(id), recipient TEXT NOT NULL, status TEXT NOT NULL, error TEXT NOT NULL DEFAULT '', attempted_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP);
 `
	if _, err := db.Exec(schema); err != nil {
		return err
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM feedback_questions`).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		for i := 1; i <= 10; i++ {
			if _, err := db.Exec(`INSERT INTO feedback_questions(id,prompt,input_type,required) VALUES(?,?,?,0)`, i, "Question "+itoa(i)+" (configure this prompt)", "text"); err != nil {
				return err
			}
		}
	}
	return nil
}
func itoa(i int) string { return strconv.Itoa(i) }
