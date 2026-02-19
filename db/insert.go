package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/thatguy/food-scrapper/models"
)

func InsertCategory(ctx context.Context, pool *pgxpool.Pool, cat *models.Category) (int, error) {
	var id int
	err := pool.QueryRow(ctx,
		`INSERT INTO categories (name, slug, type, source_url)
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
		`INSERT INTO products (category_id, name, calories, proteins, fats, carbs, fiber, water, source_url)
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
			`INSERT INTO nutrients (product_id, nutrient_name, nutrient_group, amount, unit, daily_norm_percent)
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
