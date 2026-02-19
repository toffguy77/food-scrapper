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
