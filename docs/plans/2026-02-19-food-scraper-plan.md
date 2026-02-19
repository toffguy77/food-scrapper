# Food Database Scraper — Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Build a Go CLI scraper that extracts ~3000+ food products with full nutritional data from health-diet.ru and stores them in PostgreSQL.

**Architecture:** Single Go CLI binary. Colly scrapes pages with rate limiting (1 req/sec + random delay). Data flows through three stages: categories → product lists → product details. Results go to PostgreSQL `food_catalog` schema + JSON backup.

**Tech Stack:** Go 1.21+, colly/v2 (scraping + rate limiting), pgx/v5 (PostgreSQL), encoding/json (backup)

---

## HTML Selectors Reference

**Main page** (`/table_calorie/`):
- Food category links: `a[href*="/base_of_food/food_"]`
- Meal category links: `a[href*="/base_of_meals/meals_"]`

**Category page** (e.g., `/base_of_food/food_24512/`):
- Product table: `table.mzr-tc-group-table`
- Product rows: `table.mzr-tc-group-table tr` (skip header row)
- Product link: `td:first-child a[href*="/sostav/"]`
- Values: `td.uk-text-right` (4 cells: calories, proteins, fats, carbs — values like `"160 кКал"`, `"2 г"`)

**Product detail page** (e.g., `/base_of_food/sostav/16017.php`):
- Nutrient table: `table.mzr-tc-chemical-table`
- Group headers (sections): `td.mzr-tc-chemical-group` — text is group name (Витамины, Макроэлементы, etc.)
- Data rows: `td.mzr-tc-chemical-level-1` (without `mzr-tc-chemical-group`)
- Row structure: `td[0]`=name, `td[1]`=value+unit (e.g., `"0.067 мг"`), `td[2]`=norm, `td[3]`=% of norm

**Nutrient group mapping** (from `mzr-tc-chemical-group` headers):
- Row 1-8: macros (Калорийность, Белки, Жиры, Углеводы, Пищевые волокна, Вода, Зола)
- Row 9: "Витамины" → `vitamin`
- Row 29: "Макроэлементы" → `mineral`
- Row 36: "Микроэлементы" → `mineral`
- Row 43: "Усвояемые углеводы" → `carb_profile`
- Row 50: "Незаменимые аминокислоты" → `amino_acid`
- Row 61: "Заменимые аминокислоты" → `amino_acid`
- Row 70+: "Жирные кислоты", "Насыщенные...", "Мононенасыщенные...", "Полиненасыщенные..." → `fatty_acid`
- "Стеролы (стерины)" → `sterol`

---

## Task 1: Initialize Go project and dependencies

**Files:**
- Create: `go.mod`
- Create: `main.go` (minimal)
- Create: `.env`
- Create: `.gitignore`

**Step 1: Initialize Go module**

```bash
cd /Users/thatguy/src/food-scrapper
go mod init github.com/thatguy/food-scrapper
```

**Step 2: Add dependencies**

```bash
go get github.com/gocolly/colly/v2
go get github.com/jackc/pgx/v5
go get github.com/joho/godotenv
```

**Step 3: Create .gitignore**

```gitignore
.env
data/
```

**Step 4: Create .env with DB credentials**

```env
DB_HOST=rc1b-ods5kpicmkpjaebt.mdb.yandexcloud.net,rc1d-jbhfpip1cv31kq03.mdb.yandexcloud.net
DB_PORT=6432
DB_USER=burcev-web
DB_PASSWORD=ycPXaHbX&hOnSq10|6fE~2r\Ze^'hH8)S8cU
DB_NAME=web-app-db
DB_SSL_MODE=require
```

**Step 5: Create minimal main.go**

```go
package main

import "fmt"

func main() {
	fmt.Println("food-scrapper: starting...")
}
```

**Step 6: Verify build**

```bash
go build -o food-scrapper .
./food-scrapper
```
Expected: `food-scrapper: starting...`

**Step 7: Commit**

```bash
git add go.mod go.sum main.go .gitignore
git commit -m "feat: initialize Go project with dependencies"
```

---

## Task 2: Database connection and schema migration

**Files:**
- Create: `db/db.go`
- Create: `db/schema.sql`
- Modify: `main.go`

**Step 1: Create schema.sql**

```sql
CREATE SCHEMA IF NOT EXISTS food_catalog;

CREATE TABLE IF NOT EXISTS food_catalog.categories (
    id          SERIAL PRIMARY KEY,
    name        TEXT NOT NULL,
    slug        TEXT NOT NULL UNIQUE,
    type        TEXT NOT NULL CHECK (type IN ('food', 'meal')),
    source_url  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS food_catalog.products (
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

CREATE TABLE IF NOT EXISTS food_catalog.nutrients (
    id                  SERIAL PRIMARY KEY,
    product_id          INTEGER NOT NULL REFERENCES food_catalog.products(id),
    nutrient_name       TEXT NOT NULL,
    nutrient_group      TEXT NOT NULL CHECK (nutrient_group IN ('vitamin', 'mineral', 'amino_acid', 'fatty_acid', 'carb_profile', 'sterol')),
    amount              NUMERIC(10,4),
    unit                TEXT NOT NULL,
    daily_norm_percent  NUMERIC(6,2)
);

CREATE INDEX IF NOT EXISTS idx_products_category ON food_catalog.products(category_id);
CREATE INDEX IF NOT EXISTS idx_products_name ON food_catalog.products USING gin(to_tsvector('russian', name));
CREATE INDEX IF NOT EXISTS idx_nutrients_product ON food_catalog.nutrients(product_id);
CREATE INDEX IF NOT EXISTS idx_nutrients_group ON food_catalog.nutrients(nutrient_group);
```

**Step 2: Create db/db.go**

```go
package db

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

func Connect(ctx context.Context) (*pgxpool.Pool, error) {
	hosts := strings.Split(os.Getenv("DB_HOST"), ",")
	connStr := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		hosts[0],
		os.Getenv("DB_PORT"),
		os.Getenv("DB_USER"),
		os.Getenv("DB_PASSWORD"),
		os.Getenv("DB_NAME"),
		os.Getenv("DB_SSL_MODE"),
	)

	config, err := pgxpool.ParseConfig(connStr)
	if err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	config.MaxConns = 3

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}

	return pool, nil
}

func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	schema, err := os.ReadFile("db/schema.sql")
	if err != nil {
		return fmt.Errorf("read schema: %w", err)
	}
	_, err = pool.Exec(ctx, string(schema))
	if err != nil {
		return fmt.Errorf("exec schema: %w", err)
	}
	return nil
}
```

**Step 3: Update main.go to test connection**

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/joho/godotenv"
	"github.com/thatguy/food-scrapper/db"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Fatal("Error loading .env file")
	}

	ctx := context.Background()

	pool, err := db.Connect(ctx)
	if err != nil {
		log.Fatalf("DB connection failed: %v", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("Migration failed: %v", err)
	}

	fmt.Println("DB connected and schema migrated successfully")
}
```

**Step 4: Run and verify**

```bash
go run .
```
Expected: `DB connected and schema migrated successfully`

**Step 5: Commit**

```bash
git add db/ main.go
git commit -m "feat: add DB connection and schema migration"
```

---

## Task 3: Data models and DB insert functions

**Files:**
- Create: `models/models.go`
- Create: `db/insert.go`

**Step 1: Create models/models.go**

```go
package models

type Category struct {
	ID        int
	Name      string
	Slug      string
	Type      string // "food" or "meal"
	SourceURL string
}

type Product struct {
	ID         int
	CategoryID int
	Name       string
	Calories   float64
	Proteins   float64
	Fats       float64
	Carbs      float64
	Fiber      float64
	Water      float64
	SourceURL  string
	Nutrients  []Nutrient
}

type Nutrient struct {
	ID               int
	ProductID        int
	NutrientName     string
	NutrientGroup    string // vitamin, mineral, amino_acid, fatty_acid, carb_profile, sterol
	Amount           float64
	Unit             string
	DailyNormPercent float64
}
```

**Step 2: Create db/insert.go**

```go
package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/thatguy/food-scrapper/models"
)

func InsertCategory(ctx context.Context, pool *pgxpool.Pool, cat *models.Category) (int, error) {
	var id int
	err := pool.QueryRow(ctx,
		`INSERT INTO food_catalog.categories (name, slug, type, source_url)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name
		 RETURNING id`,
		cat.Name, cat.Slug, cat.Type, cat.SourceURL,
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("insert category %q: %w", cat.Name, err)
	}
	return id, nil
}

func InsertProduct(ctx context.Context, pool *pgxpool.Pool, p *models.Product) (int, error) {
	var id int
	err := pool.QueryRow(ctx,
		`INSERT INTO food_catalog.products (category_id, name, calories, proteins, fats, carbs, fiber, water, source_url)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		 RETURNING id`,
		p.CategoryID, p.Name, p.Calories, p.Proteins, p.Fats, p.Carbs, p.Fiber, p.Water, p.SourceURL,
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("insert product %q: %w", p.Name, err)
	}
	return id, nil
}

func InsertNutrients(ctx context.Context, pool *pgxpool.Pool, productID int, nutrients []models.Nutrient) error {
	if len(nutrients) == 0 {
		return nil
	}

	batch := &pgx.Batch{}
	for _, n := range nutrients {
		batch.Queue(
			`INSERT INTO food_catalog.nutrients (product_id, nutrient_name, nutrient_group, amount, unit, daily_norm_percent)
			 VALUES ($1, $2, $3, $4, $5, $6)`,
			productID, n.NutrientName, n.NutrientGroup, n.Amount, n.Unit, n.DailyNormPercent,
		)
	}

	br := pool.SendBatch(ctx, batch)
	defer br.Close()

	for range nutrients {
		if _, err := br.Exec(); err != nil {
			return fmt.Errorf("insert nutrient batch: %w", err)
		}
	}
	return br.Close()
}
```

Note: add `"github.com/jackc/pgx/v5"` to imports in insert.go.

**Step 3: Verify build**

```bash
go build ./...
```
Expected: no errors

**Step 4: Commit**

```bash
git add models/ db/insert.go
git commit -m "feat: add data models and DB insert functions"
```

---

## Task 4: Scraper — category collector

**Files:**
- Create: `scraper/scraper.go`
- Modify: `main.go`

**Step 1: Create scraper/scraper.go**

```go
package scraper

import (
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/gocolly/colly/v2"
	"github.com/thatguy/food-scrapper/models"
)

const baseURL = "https://health-diet.ru"

type Scraper struct {
	collector *colly.Collector
}

func New() *Scraper {
	c := colly.NewCollector(
		colly.AllowedDomains("health-diet.ru"),
	)

	c.Limit(&colly.LimitRule{
		DomainGlob:  "*",
		Parallelism: 1,
		Delay:       1 * time.Second,
		RandomDelay: 1 * time.Second,
	})

	c.OnRequest(func(r *colly.Request) {
		r.Headers.Set("User-Agent", "FoodScrapper/1.0 (nutrition tracker; one-time import)")
		log.Printf("Visiting: %s", r.URL.String())
	})

	c.OnError(func(r *colly.Response, err error) {
		log.Printf("Error %d on %s: %v", r.StatusCode, r.Request.URL, err)
	})

	return &Scraper{collector: c}
}

var foodCatRe = regexp.MustCompile(`/base_of_food/food_(\d+)/$`)
var mealCatRe = regexp.MustCompile(`/base_of_meals/meals_(\d+)/$`)

func (s *Scraper) ScrapeCategories() ([]models.Category, error) {
	var categories []models.Category
	seen := make(map[string]bool)

	c := s.collector.Clone()

	c.OnHTML("a[href]", func(e *colly.HTMLElement) {
		href := e.Attr("href")
		name := strings.TrimSpace(e.Text)
		if name == "" || seen[href] {
			return
		}

		if foodCatRe.MatchString(href) {
			seen[href] = true
			slug := strings.Trim(href, "/")
			categories = append(categories, models.Category{
				Name:      name,
				Slug:      slug,
				Type:      "food",
				SourceURL: baseURL + href,
			})
		} else if mealCatRe.MatchString(href) {
			seen[href] = true
			slug := strings.Trim(href, "/")
			categories = append(categories, models.Category{
				Name:      name,
				Slug:      slug,
				Type:      "meal",
				SourceURL: baseURL + href,
			})
		}
	})

	err := c.Visit(baseURL + "/table_calorie/")
	if err != nil {
		return nil, fmt.Errorf("visit main page: %w", err)
	}

	log.Printf("Found %d categories", len(categories))
	return categories, nil
}
```

**Step 2: Update main.go to test category scraping**

Add after migration:

```go
	s := scraper.New()

	categories, err := s.ScrapeCategories()
	if err != nil {
		log.Fatalf("Scrape categories failed: %v", err)
	}

	for _, cat := range categories {
		fmt.Printf("[%s] %s -> %s\n", cat.Type, cat.Name, cat.SourceURL)
	}
```

Add `"github.com/thatguy/food-scrapper/scraper"` to imports.

**Step 3: Run and verify**

```bash
go run .
```
Expected: list of ~39 categories (26 food + 13 meal)

**Step 4: Commit**

```bash
git add scraper/ main.go
git commit -m "feat: add category scraper with rate limiting"
```

---

## Task 5: Scraper — product list collector

**Files:**
- Modify: `scraper/scraper.go`

**Step 1: Add ScrapeProducts method**

```go
func (s *Scraper) ScrapeProducts(categoryURL string) ([]models.Product, error) {
	var products []models.Product

	c := s.collector.Clone()

	c.OnHTML("table.mzr-tc-group-table tr", func(e *colly.HTMLElement) {
		link := e.ChildAttr("td:first-child a", "href")
		name := strings.TrimSpace(e.ChildText("td:first-child a"))
		if link == "" || name == "" {
			return // skip header row
		}

		tds := e.ChildTexts("td.uk-text-right")
		if len(tds) < 4 {
			return
		}

		products = append(products, models.Product{
			Name:      name,
			Calories:  parseNumber(tds[0]),
			Proteins:  parseNumber(tds[1]),
			Fats:      parseNumber(tds[2]),
			Carbs:     parseNumber(tds[3]),
			SourceURL: baseURL + link,
		})
	})

	err := c.Visit(categoryURL)
	if err != nil {
		return nil, fmt.Errorf("visit category %s: %w", categoryURL, err)
	}

	log.Printf("Found %d products in %s", len(products), categoryURL)
	return products, nil
}
```

**Step 2: Add parseNumber helper**

```go
func parseNumber(s string) float64 {
	s = strings.TrimSpace(s)
	// Remove units: "160 кКал" -> "160", "14,66 г" -> "14,66"
	parts := strings.Fields(s)
	if len(parts) == 0 {
		return 0
	}
	numStr := strings.ReplaceAll(parts[0], ",", ".")
	numStr = strings.ReplaceAll(numStr, "~", "")
	numStr = strings.ReplaceAll(numStr, "-", "")
	if numStr == "" {
		return 0
	}
	var val float64
	fmt.Sscanf(numStr, "%f", &val)
	return val
}
```

Add `"fmt"` to imports if not present.

**Step 3: Test with one category**

Update main.go temporarily:

```go
	products, err := s.ScrapeProducts(categories[0].SourceURL)
	if err != nil {
		log.Fatalf("Scrape products failed: %v", err)
	}
	for _, p := range products[:min(5, len(products))] {
		fmt.Printf("  %s: %.0f kcal, P=%.1f F=%.1f C=%.1f\n", p.Name, p.Calories, p.Proteins, p.Fats, p.Carbs)
	}
```

```bash
go run .
```
Expected: first 5 products from first category with KBJU values

**Step 4: Commit**

```bash
git add scraper/
git commit -m "feat: add product list scraper with number parsing"
```

---

## Task 6: Scraper — product detail page (nutrients)

**Files:**
- Modify: `scraper/scraper.go`

**Step 1: Add nutrient group mapping**

```go
var groupMapping = map[string]string{
	"Витамины":                         "vitamin",
	"Макроэлементы":                    "mineral",
	"Микроэлементы":                    "mineral",
	"Усвояемые углеводы":               "carb_profile",
	"Незаменимые аминокислоты":          "amino_acid",
	"Заменимые аминокислоты":            "amino_acid",
	"Жирные кислоты":                   "fatty_acid",
	"Насыщенные жирные кислоты":         "fatty_acid",
	"Мононенасыщенные жирные кислоты":   "fatty_acid",
	"Полиненасыщенные жирные кислоты":   "fatty_acid",
	"Стеролы (стерины)":                "sterol",
}
```

**Step 2: Add ScrapeProductDetail method**

```go
func (s *Scraper) ScrapeProductDetail(product *models.Product) error {
	c := s.collector.Clone()

	currentGroup := ""

	c.OnHTML("table.mzr-tc-chemical-table tr", func(e *colly.HTMLElement) {
		firstTD := e.DOM.Find("td").First()
		if firstTD.Length() == 0 {
			return // header row
		}

		class, _ := firstTD.Attr("class")
		name := strings.TrimSpace(firstTD.Text())

		// Check if this is a group header
		if strings.Contains(class, "mzr-tc-chemical-group") {
			if mapped, ok := groupMapping[name]; ok {
				currentGroup = mapped
			}
			// Also handle "Калорийность" group row — extract macros separately
			if name == "Калорийность" {
				currentGroup = "" // macros handled at product level
			}
			return
		}

		// Skip rows without a current group (macros are already in product)
		if currentGroup == "" {
			// But capture fiber and water from macro section
			tds := e.ChildTexts("td")
			if len(tds) >= 2 {
				val := parseNumber(tds[1])
				switch {
				case strings.HasPrefix(name, "Пищевые волокна"):
					product.Fiber = val
				case name == "Вода":
					product.Water = val
				}
			}
			return
		}

		// Skip "detailed" sub-rows (e.g., alpha-carotene under Vitamin A)
		if strings.Contains(class, "mzr-tc-chemical-detailed") {
			return
		}

		tds := e.ChildTexts("td")
		if len(tds) < 2 {
			return
		}

		amount, unit := parseValueUnit(tds[1])
		var normPct float64
		if len(tds) >= 4 {
			normPct = parsePercent(tds[3])
		}

		product.Nutrients = append(product.Nutrients, models.Nutrient{
			NutrientName:     name,
			NutrientGroup:    currentGroup,
			Amount:           amount,
			Unit:             unit,
			DailyNormPercent: normPct,
		})
	})

	err := c.Visit(product.SourceURL)
	if err != nil {
		return fmt.Errorf("visit product %s: %w", product.SourceURL, err)
	}

	return nil
}

func parseValueUnit(s string) (float64, string) {
	s = strings.TrimSpace(s)
	parts := strings.Fields(s)
	if len(parts) == 0 {
		return 0, ""
	}
	numStr := strings.ReplaceAll(parts[0], ",", ".")
	numStr = strings.ReplaceAll(numStr, "~", "")
	if numStr == "" || numStr == "-" {
		return 0, ""
	}
	var val float64
	fmt.Sscanf(numStr, "%f", &val)

	unit := ""
	if len(parts) > 1 {
		unit = parts[1]
	}
	return val, unit
}

func parsePercent(s string) float64 {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, "%")
	s = strings.ReplaceAll(s, ",", ".")
	if s == "" || s == "~" || s == "-" {
		return 0
	}
	var val float64
	fmt.Sscanf(s, "%f", &val)
	return val
}
```

**Step 3: Test with one product**

```go
	prod := &products[0]
	if err := s.ScrapeProductDetail(prod); err != nil {
		log.Fatalf("Detail scrape failed: %v", err)
	}
	fmt.Printf("Product: %s, Fiber=%.1f, Water=%.1f, Nutrients=%d\n",
		prod.Name, prod.Fiber, prod.Water, len(prod.Nutrients))
	for _, n := range prod.Nutrients[:min(5, len(prod.Nutrients))] {
		fmt.Printf("  [%s] %s: %.4f %s (%.1f%%)\n", n.NutrientGroup, n.NutrientName, n.Amount, n.Unit, n.DailyNormPercent)
	}
```

```bash
go run .
```
Expected: product with fiber, water, and ~30-50 nutrients with correct groups

**Step 4: Commit**

```bash
git add scraper/
git commit -m "feat: add product detail scraper with nutrient extraction"
```

---

## Task 7: JSON export

**Files:**
- Create: `export/json.go`

**Step 1: Create export/json.go**

```go
package export

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/thatguy/food-scrapper/models"
)

type ExportData struct {
	Categories []models.Category `json:"categories"`
	Products   []models.Product  `json:"products"`
}

func ToJSON(data ExportData, outputPath string) error {
	dir := filepath.Dir(outputPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}

	f, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("create file: %w", err)
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)

	if err := enc.Encode(data); err != nil {
		return fmt.Errorf("encode json: %w", err)
	}

	return nil
}
```

**Step 2: Verify build**

```bash
go build ./...
```

**Step 3: Commit**

```bash
git add export/
git commit -m "feat: add JSON export"
```

---

## Task 8: Main orchestration — full pipeline

**Files:**
- Modify: `main.go`

**Step 1: Rewrite main.go with full pipeline**

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/joho/godotenv"
	"github.com/thatguy/food-scrapper/db"
	"github.com/thatguy/food-scrapper/export"
	"github.com/thatguy/food-scrapper/models"
	"github.com/thatguy/food-scrapper/scraper"
)

func main() {
	start := time.Now()

	if err := godotenv.Load(); err != nil {
		log.Fatal("Error loading .env file")
	}

	ctx := context.Background()

	// Connect to DB
	pool, err := db.Connect(ctx)
	if err != nil {
		log.Fatalf("DB connection failed: %v", err)
	}
	defer pool.Close()

	// Migrate schema
	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("Migration failed: %v", err)
	}
	log.Println("DB connected and schema migrated")

	// Scrape categories
	s := scraper.New()

	categories, err := s.ScrapeCategories()
	if err != nil {
		log.Fatalf("Scrape categories failed: %v", err)
	}

	// Insert categories into DB
	for i := range categories {
		id, err := db.InsertCategory(ctx, pool, &categories[i])
		if err != nil {
			log.Printf("WARN: skip category %q: %v", categories[i].Name, err)
			continue
		}
		categories[i].ID = id
	}
	log.Printf("Inserted %d categories", len(categories))

	// Scrape and insert products
	var allProducts []models.Product
	totalProducts := 0
	totalNutrients := 0

	for _, cat := range categories {
		if cat.ID == 0 {
			continue
		}

		products, err := s.ScrapeProducts(cat.SourceURL)
		if err != nil {
			log.Printf("WARN: skip category %q: %v", cat.Name, err)
			continue
		}

		for i := range products {
			products[i].CategoryID = cat.ID

			// Scrape detail page
			if err := s.ScrapeProductDetail(&products[i]); err != nil {
				log.Printf("WARN: skip detail for %q: %v", products[i].Name, err)
			}

			// Insert product
			productID, err := db.InsertProduct(ctx, pool, &products[i])
			if err != nil {
				log.Printf("WARN: skip product %q: %v", products[i].Name, err)
				continue
			}
			products[i].ID = productID

			// Insert nutrients
			if err := db.InsertNutrients(ctx, pool, productID, products[i].Nutrients); err != nil {
				log.Printf("WARN: nutrients for %q: %v", products[i].Name, err)
			}

			totalProducts++
			totalNutrients += len(products[i].Nutrients)

			if totalProducts%100 == 0 {
				log.Printf("Progress: %d products, %d nutrients scraped", totalProducts, totalNutrients)
			}
		}

		allProducts = append(allProducts, products...)
	}

	// Export JSON backup
	exportData := export.ExportData{
		Categories: categories,
		Products:   allProducts,
	}
	if err := export.ToJSON(exportData, "data/products.json"); err != nil {
		log.Printf("WARN: JSON export failed: %v", err)
	} else {
		log.Println("JSON backup saved to data/products.json")
	}

	elapsed := time.Since(start)
	fmt.Printf("\nDone! %d products, %d nutrients in %s\n", totalProducts, totalNutrients, elapsed.Round(time.Second))
}
```

**Step 2: Run full scrape (test with one category first)**

For testing, temporarily limit to first 2 categories in the loop:

```go
	for _, cat := range categories[:min(2, len(categories))] {
```

```bash
go run .
```
Expected: products from 2 categories scraped, inserted into DB, JSON exported

**Step 3: Verify DB data**

```bash
# Check row counts via go or psql
```

**Step 4: Remove the 2-category limit and run full scrape**

```bash
go run .
```
Expected: all ~3000+ products scraped over ~40-60 minutes

**Step 5: Commit**

```bash
git add main.go
git commit -m "feat: full scraping pipeline with progress logging"
```

---

## Task 9: Verify and finalize

**Step 1: Check DB counts**

```sql
SELECT COUNT(*) FROM food_catalog.categories;
SELECT COUNT(*) FROM food_catalog.products;
SELECT COUNT(*) FROM food_catalog.nutrients;
SELECT type, COUNT(*) FROM food_catalog.categories GROUP BY type;
SELECT c.name, COUNT(p.id) as products
  FROM food_catalog.categories c
  JOIN food_catalog.products p ON p.category_id = c.id
  GROUP BY c.name ORDER BY products DESC;
```

**Step 2: Spot-check product data**

```sql
SELECT p.name, p.calories, p.proteins, p.fats, p.carbs
  FROM food_catalog.products p
  WHERE p.name ILIKE '%авокадо%'
  LIMIT 5;

SELECT n.nutrient_group, n.nutrient_name, n.amount, n.unit, n.daily_norm_percent
  FROM food_catalog.nutrients n
  JOIN food_catalog.products p ON p.id = n.product_id
  WHERE p.name = 'Авокадо'
  ORDER BY n.nutrient_group, n.nutrient_name;
```

**Step 3: Verify JSON backup**

```bash
wc -l data/products.json
# Should be a large file
python3 -c "import json; d=json.load(open('data/products.json')); print(f'Categories: {len(d[\"categories\"])}, Products: {len(d[\"products\"])}')"
```

**Step 4: Final commit**

```bash
git add -A
git commit -m "feat: complete food database scraper v1.0"
```
