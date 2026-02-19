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

func parseNumber(s string) float64 {
	s = strings.TrimSpace(s)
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

var groupMapping = map[string]string{
	"Витамины":                       "vitamin",
	"Макроэлементы":                  "mineral",
	"Микроэлементы":                  "mineral",
	"Усвояемые углеводы":             "carb_profile",
	"Незаменимые аминокислоты":        "amino_acid",
	"Заменимые аминокислоты":          "amino_acid",
	"Жирные кислоты":                 "fatty_acid",
	"Насыщенные жирные кислоты":       "fatty_acid",
	"Мононенасыщенные жирные кислоты": "fatty_acid",
	"Полиненасыщенные жирные кислоты": "fatty_acid",
	"Стеролы (стерины)":              "sterol",
}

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
			if name == "Калорийность" {
				currentGroup = ""
			}
			return
		}

		// Skip rows without a current group (macros already at product level)
		if currentGroup == "" {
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

		// Skip "detailed" sub-rows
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
