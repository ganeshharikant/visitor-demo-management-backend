-- Visitor & Demo Management System (VDMS)
-- MySQL 8.0+ schema for import with MySQL Workbench.

CREATE DATABASE IF NOT EXISTS vdms_local
  CHARACTER SET utf8mb4
  COLLATE utf8mb4_0900_ai_ci;
USE vdms_local;

CREATE TABLE IF NOT EXISTS users (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  name VARCHAR(160) NOT NULL,
  password_hash VARCHAR(60) NOT NULL,
  role ENUM('admin', 'presenter') NOT NULL DEFAULT 'presenter',
  active BOOLEAN NOT NULL DEFAULT TRUE,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uq_users_name (name),
  INDEX idx_users_role_active (role, active)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS industries (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  name VARCHAR(120) NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_industries_name (name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS visitors (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  customer_name VARCHAR(160) NOT NULL,
  company_name VARCHAR(200) NOT NULL,
  email VARCHAR(254) NOT NULL,
  phone VARCHAR(32) NOT NULL,
  industry_type VARCHAR(120) NOT NULL,
  industry_city VARCHAR(120) NOT NULL,
  industry_state VARCHAR(120) NOT NULL,
  priority ENUM('High', 'Medium', 'Low') NOT NULL DEFAULT 'Medium',
  interest ENUM('High', 'Medium', 'Low') NOT NULL DEFAULT 'Medium',
  visiting_card VARCHAR(512) NOT NULL DEFAULT '' COMMENT 'S3 object key under visiting_cards/; legacy local path allowed',
  demo_requested BOOLEAN NOT NULL,
  demo_status ENUM('pending', 'given', 'not_given') NOT NULL DEFAULT 'pending',
  email_status ENUM('pending', 'sent', 'failed') NOT NULL DEFAULT 'pending',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  INDEX idx_visitors_customer_name (customer_name),
  INDEX idx_visitors_company_name (company_name),
  INDEX idx_visitors_email (email),
  INDEX idx_visitors_phone (phone),
  INDEX idx_visitors_industry_type (industry_type),
  INDEX idx_visitors_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS demo (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  visitor_id BIGINT UNSIGNED NOT NULL,
  presenter_name VARCHAR(160) NOT NULL,
  demo_status ENUM('given', 'not_given') NOT NULL DEFAULT 'given',
  answers JSON NOT NULL,
  notes TEXT NOT NULL,
  image_path VARCHAR(512) NOT NULL DEFAULT '' COMMENT 'S3 object key under feedback_pics/; legacy local path allowed',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  INDEX idx_demo_visitor (visitor_id),
  INDEX idx_demo_presenter (presenter_name),
  INDEX idx_demo_created_at (created_at),
  CONSTRAINT fk_demo_visitor
    FOREIGN KEY (visitor_id) REFERENCES visitors (id)
    ON UPDATE CASCADE ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

INSERT IGNORE INTO industries (name)
VALUES
  ('Commercial and Offset'),
  ('Web Offset Printing'),
  ('Carton Manufacturing'),
  ('Flexographic Printing'),
  ('Rotogravure Printing'),
  ('Flexible Packaging'),
  ('Flex Banner and Signage'),
  ('Label and Digital Printing'),
  ('Paper and Board Converting'),
  ('Packaging and Finishing Units'),
  ('Specialty / High Security Printing');
