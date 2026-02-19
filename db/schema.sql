-- Note: Using public schema because the DB user lacks CREATE privilege on the database,
-- which is required for CREATE SCHEMA. The table/index structure is identical.

CREATE TABLE IF NOT EXISTS categories (
    id          SERIAL PRIMARY KEY,
    name        TEXT NOT NULL,
    slug        TEXT NOT NULL UNIQUE,
    type        TEXT NOT NULL CHECK (type IN ('food', 'meal')),
    source_url  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS products (
    id            SERIAL PRIMARY KEY,
    category_id   INTEGER NOT NULL REFERENCES categories(id),
    name          TEXT NOT NULL,
    calories      NUMERIC(8,2),
    proteins      NUMERIC(8,2),
    fats          NUMERIC(8,2),
    carbs         NUMERIC(8,2),
    fiber         NUMERIC(8,2),
    water         NUMERIC(8,2),
    source_url    TEXT,
    created_at    TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS nutrients (
    id                  SERIAL PRIMARY KEY,
    product_id          INTEGER NOT NULL REFERENCES products(id),
    nutrient_name       TEXT NOT NULL,
    nutrient_group      TEXT NOT NULL CHECK (nutrient_group IN ('vitamin', 'mineral', 'amino_acid', 'fatty_acid', 'carb_profile', 'sterol')),
    amount              NUMERIC(10,4),
    unit                TEXT NOT NULL,
    daily_norm_percent  NUMERIC(6,2)
);

CREATE INDEX IF NOT EXISTS idx_products_category ON products(category_id);
CREATE INDEX IF NOT EXISTS idx_products_name ON products USING gin(to_tsvector('russian', name));
CREATE INDEX IF NOT EXISTS idx_nutrients_product ON nutrients(product_id);
CREATE INDEX IF NOT EXISTS idx_nutrients_group ON nutrients(nutrient_group);
