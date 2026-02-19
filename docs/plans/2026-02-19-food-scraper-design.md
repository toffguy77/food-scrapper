# Food Database Scraper — Design Document

## Problem

Building a local food products database for a Russian nutrition tracking app. OpenFoodFacts covers barcoded packaged goods but lacks basic/raw products and homemade dishes. FatSecret's Cyrillic search requires an inaccessible premium subscription.

## Solution

One-time scraper of health-diet.ru/table_calorie/ — a comprehensive Russian food nutrition database with ~2000-3000 products across 26 food categories and 13 meal/recipe categories.

## Data Source

**health-diet.ru** provides per product (per 100g):
- Macronutrients: calories, proteins, fats, carbs, fiber, water
- Vitamins: 13 types (A, B1, B2, B4, B5, B6, B9, C, E, K, PP, beta-carotene, choline)
- Minerals: 11 types (K, Ca, Mg, Na, S, P, Fe, Mn, Cu, Se, F, Zn)
- Amino acids: 20 types (essential + non-essential)
- Fatty acids: saturated, monounsaturated, polyunsaturated

### Site Structure

```
/table_calorie/                          → main page with category links
  /base_of_food/food_{id}/               → food category page (product list + basic KBJU)
  /base_of_meals/meals_{id}/             → meal category page (same structure)
    /base_of_food/sostav/{id}.php        → detailed product page (full nutrients)
```

- No pagination — full product list on each category page
- Static HTML, no JS rendering required

## Architecture

```
health-diet.ru  →  [Go CLI Scraper]  →  [PostgreSQL: food_catalog schema]
                                     →  [JSON backup files]
```

## Tech Stack

- **Go** — main language
- **colly** — scraping framework with built-in rate limiting
- **goquery** — HTML parsing (bundled with colly)
- **pgx** — PostgreSQL driver
- **encoding/json** — JSON backup export

## Database Schema

Database: `web-app-db` (existing Yandex Cloud PG cluster)
Schema: `food_catalog`

```sql
CREATE SCHEMA IF NOT EXISTS food_catalog;

CREATE TABLE food_catalog.categories (
    id          SERIAL PRIMARY KEY,
    name        TEXT NOT NULL,
    slug        TEXT NOT NULL UNIQUE,
    type        TEXT NOT NULL CHECK (type IN ('food', 'meal')),
    source_url  TEXT NOT NULL
);

CREATE TABLE food_catalog.products (
    id            SERIAL PRIMARY KEY,
    category_id   INTEGER NOT NULL REFERENCES food_catalog.categories(id),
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

CREATE TABLE food_catalog.nutrients (
    id                  SERIAL PRIMARY KEY,
    product_id          INTEGER NOT NULL REFERENCES food_catalog.products(id),
    nutrient_name       TEXT NOT NULL,
    nutrient_group      TEXT NOT NULL CHECK (nutrient_group IN ('vitamin', 'mineral', 'amino_acid', 'fatty_acid', 'carb_profile')),
    amount              NUMERIC(10,4),
    unit                TEXT NOT NULL,
    daily_norm_percent  NUMERIC(6,2)
);

CREATE INDEX idx_products_category ON food_catalog.products(category_id);
CREATE INDEX idx_products_name ON food_catalog.products USING gin(to_tsvector('russian', name));
CREATE INDEX idx_nutrients_product ON food_catalog.nutrients(product_id);
CREATE INDEX idx_nutrients_group ON food_catalog.nutrients(nutrient_group);
```

## Scraping Strategy

### Rate Limiting
- 1 request per 1-2 seconds (random delay to appear human)
- Colly's built-in `LimitRule` with `RandomDelay`
- Retry with exponential backoff on 429/503
- Respect robots.txt

### Process
1. Fetch main page → extract category URLs
2. For each category → fetch product list (name + basic KBJU + detail URL)
3. For each product → fetch detail page → extract vitamins, minerals, amino acids, fatty acids
4. Write to PostgreSQL + export JSON backup

### Estimated Runtime
~2000-3000 detail pages at 1 req/sec ≈ 40-60 minutes

## Output

- PostgreSQL `food_catalog` schema populated with all products
- `data/products.json` — full JSON backup for portability
