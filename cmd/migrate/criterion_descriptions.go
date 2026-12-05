package main

import (
	_ "embed"
	"encoding/json"

	"gorm.io/gorm"

	"wells-risk-backend/internal/app/ds"
)

//go:embed criterion_descriptions.json
var criterionDescriptions []byte

func fillCriterionDescriptions(db *gorm.DB) error {
	var descriptions map[string]string
	if err := json.Unmarshal(criterionDescriptions, &descriptions); err != nil {
		return err
	}

	return db.Transaction(func(tx *gorm.DB) error {
		for name, description := range descriptions {
			err := tx.Model(&ds.WellsCriterion{}).
				Where("criterion_name = ? AND description_en = ''", name).
				Update("description_en", description).Error
			if err != nil {
				return err
			}
		}
		return nil
	})
}
