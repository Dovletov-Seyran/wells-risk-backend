package main

import (
	"fmt"
	"log"
	"math/rand/v2"
	"time"

	"github.com/go-faker/faker/v4"
	"github.com/joho/godotenv"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"wells-risk-backend/internal/app/ds"
	"wells-risk-backend/internal/app/dsn"
)

const (
	seedCount  = 100_001
	batchSize  = 500
	seedPrefix = "Учебный критерий Уэллса"
)

var criterionExamples = []struct {
	name  string
	group string
}{
	{"Локальная болезненность", "осмотр"},
	{"Увеличение окружности голени", "измерение"},
	{"Предшествующий тромбоз глубоких вен", "анамнез"},
	{"Операция в последние 12 недель", "анамнез"},
	{"Отёк нижней конечности", "осмотр"},
}

func main() {
	_ = godotenv.Load()
	db, err := gorm.Open(postgres.Open(dsn.FromEnv()), &gorm.Config{})
	if err != nil {
		log.Fatal(err)
	}

	var physician ds.Physician
	if err := db.Where("login = ?", "doctor").First(&physician).Error; err != nil {
		log.Fatalf("врач по умолчанию не найден, выполните go run ./cmd/migrate: %v", err)
	}

	created := 0
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "wells_criteria_seed").Error; err != nil {
			return err
		}

		var existing int64
		if err := tx.Model(&ds.WellsCriterion{}).
			Where("creator_id = ? AND criterion_status = ? AND criterion_name LIKE ?",
				physician.PhysicianID, ds.StatusPublished, seedPrefix+" %").
			Count(&existing).Error; err != nil {
			return err
		}

		now := time.Now()
		for first := int(existing); first < seedCount; first += batchSize {
			limit := min(first+batchSize, seedCount)
			criteria := make([]ds.WellsCriterion, 0, limit-first)
			for position := first; position < limit; position++ {
				example := criterionExamples[rand.IntN(len(criterionExamples))]
				points := float64(rand.IntN(10))/2 - 2
				if position%200 == 0 {
					points = 3
				}
				criteria = append(criteria, ds.WellsCriterion{
					CriterionName:    fmt.Sprintf("%s %06d: %s", seedPrefix, position+1, example.name),
					ShortDescription: "Синтетическая учебная запись. " + faker.Sentence(),
					CriterionGroup:   example.group,
					WellsPoints:      points,
					CriterionStatus:  ds.StatusPublished,
					CreatedAt:        now,
					FormedAt:         &now,
					CreatorID:        physician.PhysicianID,
				})
			}
			if err := tx.Create(&criteria).Error; err != nil {
				return err
			}
			created += len(criteria)
		}
		return nil
	})
	if err != nil {
		log.Fatalf("не удалось заполнить критерии: %v", err)
	}

	if err := db.Exec("ANALYZE wells_criteria").Error; err != nil {
		log.Fatalf("не удалось обновить статистику PostgreSQL: %v", err)
	}
	log.Printf("Добавлено учебных критериев: %d", created)
}
