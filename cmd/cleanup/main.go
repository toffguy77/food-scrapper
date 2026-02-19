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

	var n, p, c int64

	tag, _ := pool.Exec(ctx, "DELETE FROM nutrients")
	n = tag.RowsAffected()
	tag, _ = pool.Exec(ctx, "DELETE FROM products")
	p = tag.RowsAffected()
	tag, _ = pool.Exec(ctx, "DELETE FROM categories")
	c = tag.RowsAffected()

	fmt.Printf("Deleted: %d nutrients, %d products, %d categories\n", n, p, c)
}
