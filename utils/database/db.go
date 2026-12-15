package database

import (
	"database/sql"
	"fmt"
)

// Alive verifies that the database connection is reachable.
func Alive(db *sql.DB) error {
	return db.Ping()
}

// Migrate creates VDMS tables, ensures required columns exist, and seeds default industries.
// Every statement is idempotent and leaves existing application data intact.
func Migrate(db *sql.DB) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
			name VARCHAR(160) NOT NULL,
			password_hash VARCHAR(60) NOT NULL,
			role ENUM('admin','presenter') NOT NULL DEFAULT 'presenter',
			active BOOLEAN NOT NULL DEFAULT TRUE,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uq_users_name (name),
			INDEX idx_users_role_active (role, active)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`,
		`CREATE TABLE IF NOT EXISTS industries (
			id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
			name VARCHAR(120) NOT NULL,
			UNIQUE KEY uq_industries_name (name)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`,
		`CREATE TABLE IF NOT EXISTS visitors (
			id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
			customer_name VARCHAR(160) NOT NULL,
			company_name VARCHAR(200) NOT NULL,
			email VARCHAR(254) NOT NULL,
			phone VARCHAR(32) NOT NULL,
			industry_type VARCHAR(120) NOT NULL,
			industry_city VARCHAR(120) NOT NULL,
			industry_state VARCHAR(120) NOT NULL,
			priority ENUM('High','Medium','Low') NOT NULL DEFAULT 'Medium',
			interest ENUM('High','Medium','Low') NOT NULL DEFAULT 'Medium',
			visiting_card VARCHAR(512) NOT NULL DEFAULT '' COMMENT 'S3 object key under visiting_cards/; legacy local path allowed',
			demo_requested BOOLEAN NOT NULL,
			demo_status ENUM('pending','given','not_given') NOT NULL DEFAULT 'pending',
			email_status ENUM('pending','sent','failed') NOT NULL DEFAULT 'pending',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			INDEX idx_visitors_customer_name (customer_name),
			INDEX idx_visitors_company_name (company_name),
			INDEX idx_visitors_email (email),
			INDEX idx_visitors_phone (phone),
			INDEX idx_visitors_industry_type (industry_type),
			INDEX idx_visitors_created_at (created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`,
		`CREATE TABLE IF NOT EXISTS demo (
			id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
			visitor_id BIGINT UNSIGNED NOT NULL,
			presenter_name VARCHAR(160) NOT NULL,
			demo_status ENUM('given','not_given') NOT NULL DEFAULT 'given',
			answers JSON NOT NULL,
			notes TEXT NOT NULL,
			image_path VARCHAR(512) NOT NULL DEFAULT '' COMMENT 'S3 object key under feedback_pics/; legacy local path allowed',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			INDEX idx_demo_visitor (visitor_id),
			INDEX idx_demo_presenter (presenter_name),
			INDEX idx_demo_created_at (created_at),
			CONSTRAINT fk_demo_visitor FOREIGN KEY (visitor_id) REFERENCES visitors(id) ON UPDATE CASCADE ON DELETE RESTRICT
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			return fmt.Errorf("create VDMS table: %w", err)
		}
	}

	// Ensure email_status column exists on pre-existing visitors tables.
	var colCount int
	if err := db.QueryRow(
		`SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'visitors' AND COLUMN_NAME = 'email_status'`,
	).Scan(&colCount); err == nil && colCount == 0 {
		if _, err := db.Exec(`ALTER TABLE visitors ADD COLUMN email_status ENUM('pending','sent','failed') NOT NULL DEFAULT 'pending' AFTER demo_status`); err != nil {
			return fmt.Errorf("add email_status column: %w", err)
		}
	}
	for _, column := range []struct{ name, definition string }{
		{"priority", "ENUM('High','Medium','Low') NOT NULL DEFAULT 'Medium'"},
		{"interest", "ENUM('High','Medium','Low') NOT NULL DEFAULT 'Medium'"},
	} {
		var count int
		if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'visitors' AND COLUMN_NAME = ?`, column.name).Scan(&count); err != nil {
			return fmt.Errorf("check %s column: %w", column.name, err)
		}
		if count == 0 {
			if _, err := db.Exec(`ALTER TABLE visitors ADD COLUMN ` + column.name + ` ` + column.definition); err != nil {
				return fmt.Errorf("add %s column: %w", column.name, err)
			}
		}
	}

	defaultIndustries := []string{
		"Commercial and Offset",
		"Web Offset Printing",
		"Carton Manufacturing",
		"Flexographic Printing",
		"Rotogravure Printing",
		"Flexible Packaging",
		"Flex Banner and Signage",
		"Label and Digital Printing",
		"Paper and Board Converting",
		"Packaging and Finishing Units",
		"Specialty / High Security Printing",
	}
	for _, name := range defaultIndustries {
		if _, err := db.Exec(`INSERT IGNORE INTO industries (name) VALUES (?)`, name); err != nil {
			return fmt.Errorf("seed industry %s: %w", name, err)
		}
	}
	return nil
}
