schema "vdms_local" {
  charset = "utf8mb4"
  collate = "utf8mb4_0900_ai_ci"
  comment = "Visitor and Demo Management System"
}

table "users" {
  schema = schema.vdms_local

  column "id" {
    null           = false
    type           = bigint
    unsigned       = true
    auto_increment = true
  }
  column "name" {
    null = false
    type = varchar(160)
  }
  column "password_hash" {
    null = false
    type = varchar(60)
  }
  column "role" {
    null    = false
    type    = enum("admin", "presenter")
    default = "presenter"
  }
  column "active" {
    null    = false
    type    = bool
    default = true
  }
  column "created_at" {
    null    = false
    type    = datetime
    default = sql("CURRENT_TIMESTAMP")
  }

  primary_key {
    columns = [column.id]
  }
  index "uq_users_name" {
    columns = [column.name]
    unique  = true
  }
  index "idx_users_role_active" {
    columns = [column.role, column.active]
  }
}

table "industries" {
  schema = schema.vdms_local

  column "id" {
    null           = false
    type           = bigint
    unsigned       = true
    auto_increment = true
  }

  column "name" {
    null = false
    type = varchar(120)
  }

  primary_key {
    columns = [column.id]
  }

  index "uq_industries_name" {
    columns = [column.name]
    unique  = true
  }
}

table "visitors" {
  schema = schema.vdms_local

  column "id" {
    null           = false
    type           = bigint
    unsigned       = true
    auto_increment = true
  }
  column "customer_name" {
    null = false
    type = varchar(160)
  }
  column "company_name" {
    null = false
    type = varchar(200)
  }
  column "email" {
    null = false
    type = varchar(254)
  }
  column "phone" {
    null = false
    type = varchar(32)
  }
  column "industry_type" {
    null = false
    type = varchar(120)
  }
  column "industry_city" {
    null = false
    type = varchar(120)
  }
  column "industry_state" {
    null = false
    type = varchar(120)
  }
  column "priority" {
    null    = false
    type    = enum("High", "Medium", "Low")
    default = "Medium"
  }
  column "interest" {
    null    = false
    type    = enum("High", "Medium", "Low")
    default = "Medium"
  }
  column "visiting_card" {
    null    = false
    type    = varchar(512)
    default = ""
    comment = "S3 object key under visiting_cards/; legacy local path allowed"
  }
  column "demo_requested" {
    null = false
    type = bool
  }
  column "demo_status" {
    null    = false
    type    = enum("pending", "given", "not_given")
    default = "pending"
  }
  column "email_status" {
    null    = false
    type    = enum("pending", "sent", "failed")
    default = "pending"
  }
  column "created_at" {
    null    = false
    type    = datetime
    default = sql("CURRENT_TIMESTAMP")
  }

  primary_key {
    columns = [column.id]
  }

  index "idx_visitors_customer_name" {
    columns = [column.customer_name]
  }
  index "idx_visitors_company_name" {
    columns = [column.company_name]
  }
  index "idx_visitors_email" {
    columns = [column.email]
  }
  index "idx_visitors_phone" {
    columns = [column.phone]
  }
  index "idx_visitors_industry_type" {
    columns = [column.industry_type]
  }
  index "idx_visitors_created_at" {
    columns = [column.created_at]
  }
}

table "demo" {
  schema = schema.vdms_local

  column "id" {
    null           = false
    type           = bigint
    unsigned       = true
    auto_increment = true
  }
  column "visitor_id" {
    null     = false
    type     = bigint
    unsigned = true
  }
  column "presenter_name" {
    null = false
    type = varchar(160)
  }
  column "demo_status" {
    null    = false
    type    = enum("given", "not_given")
    default = "given"
  }
  column "answers" {
    null = false
    type = json
  }
  column "notes" {
    null = false
    type = text
  }
  column "image_path" {
    null    = false
    type    = varchar(512)
    default = ""
    comment = "S3 object key under feedback_pics/; legacy local path allowed"
  }
  column "created_at" {
    null    = false
    type    = datetime
    default = sql("CURRENT_TIMESTAMP")
  }

  primary_key {
    columns = [column.id]
  }

  index "idx_demo_visitor" {
    columns = [column.visitor_id]
  }
  index "idx_demo_presenter" {
    columns = [column.presenter_name]
  }
  index "idx_demo_created_at" {
    columns = [column.created_at]
  }

  foreign_key "fk_demo_visitor" {
    columns     = [column.visitor_id]
    ref_columns = [table.visitors.column.id]
    on_update   = CASCADE
    on_delete   = RESTRICT
  }
}
