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
