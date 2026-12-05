package repository

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"wells-risk-backend/internal/app/ds"
)

func (r *Repository) GetPublishedCriteria(ctx context.Context, minPoints *float64, physicianID, limit, offset int) ([]ds.WellsCriterion, int64, error) {
	var criteria []ds.WellsCriterion
	var total int64

	query := r.db.WithContext(ctx).Model(&ds.WellsCriterion{}).Where("criterion_status = ?", ds.StatusPublished)
	if minPoints != nil {
		query = query.Where("wells_points >= ?", *minPoints)
	}

	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := query.Order("criterion_id").Limit(limit).Offset(offset).Find(&criteria).Error; err != nil {
		return nil, 0, err
	}
	if err := r.fillLikes(criteria, physicianID); err != nil {
		return nil, 0, err
	}

	return criteria, total, nil
}

// GetCriterionCatalog возвращает критерии с английскими описаниями для поиска по изображению.
func (r *Repository) GetCriterionCatalog(ctx context.Context) ([]ds.WellsCriterion, error) {
	var criteria []ds.WellsCriterion
	err := r.db.WithContext(ctx).
		Where("criterion_status = ? AND description_en <> ''", ds.StatusPublished).
		Order("criterion_id").Find(&criteria).Error
	if err != nil {
		return nil, err
	}
	if err := r.fillLikes(criteria, 0); err != nil {
		return nil, err
	}
	return criteria, nil
}

// GetPublishedCriterion возвращает один опубликованный критерий для ленты.
func (r *Repository) GetPublishedCriterion(criterionID, physicianID int) (ds.WellsCriterion, error) {
	var criterion ds.WellsCriterion

	err := r.db.
		Where("criterion_id = ? AND criterion_status = ?", criterionID, ds.StatusPublished).
		First(&criterion).Error
	if err != nil {
		return ds.WellsCriterion{}, err
	}

	return r.withLikes(criterion, physicianID)
}

// GetRandomPublishedCriterionIDs отдаёт случайные ид, по возможности без повторов из предыдущей сотни.
func (r *Repository) GetRandomPublishedCriterionIDs(ctx context.Context, limit int, previous []int) ([]int, error) {
	var ids []int
	query := r.db.WithContext(ctx).Model(&ds.WellsCriterion{}).
		Where("criterion_status = ?", ds.StatusPublished).Limit(limit)

	if len(previous) == 0 {
		query = query.Order("RANDOM()")
	} else {
		query = query.Order(clause.OrderBy{Expression: clause.Expr{
			SQL:  "CASE WHEN criterion_id IN ? THEN 1 ELSE 0 END, RANDOM()",
			Vars: []interface{}{previous},
		}})
	}

	err := query.Pluck("criterion_id", &ids).Error
	return ids, err
}

// GetDraftCriterion — черновик текущего врача
func (r *Repository) GetDraftCriterion(physicianID int) (ds.WellsCriterion, error) {
	var criterion ds.WellsCriterion

	err := r.db.
		Where("criterion_status = ? AND creator_id = ?", ds.StatusDraft, physicianID).
		Order("criterion_id").
		First(&criterion).Error
	if err != nil {
		return ds.WellsCriterion{}, err
	}

	return r.withLikes(criterion, physicianID)
}

// CountDrafts считает черновики врача: их не может быть больше одного.
func (r *Repository) CountDrafts(physicianID int) (int64, error) {
	var drafts int64

	err := r.db.Model(&ds.WellsCriterion{}).
		Where("criterion_status = ? AND creator_id = ?", ds.StatusDraft, physicianID).
		Count(&drafts).Error

	return drafts, err
}

// CreateCriterion добавляет новую карточку критерия в статусе черновик.
func (r *Repository) CreateCriterion(criterion *ds.WellsCriterion) error {
	return r.db.Create(criterion).Error
}

// PublishCriterion переводит черновик врача в статус опубликован.
func (r *Repository) PublishCriterion(criterionID, physicianID int, details *ds.CriterionDetails) error {
	updates := map[string]interface{}{
		"criterion_status": ds.StatusPublished,
		"formed_at":        time.Now(),
	}
	if details != nil {
		updates["short_description"] = details.ShortDescription
		updates["criterion_group"] = details.CriterionGroup
		updates["wells_points"] = details.WellsPoints
		if details.DescriptionEN != nil {
			updates["description_en"] = *details.DescriptionEN
		}
	}

	result := r.db.Model(&ds.WellsCriterion{}).
		Where("criterion_id = ? AND creator_id = ? AND criterion_status = ?",
			criterionID, physicianID, ds.StatusDraft).
		Updates(updates)

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("черновик критерия %d у врача %d не найден", criterionID, physicianID)
	}

	return nil
}

// DeleteCriterion — логическое удаление критерия одним SQL-запросом без ORM.
func (r *Repository) DeleteCriterion(criterionID, physicianID int) error {
	result := r.db.Exec(
		"UPDATE wells_criteria SET criterion_status = ? WHERE criterion_id = ? AND creator_id = ? AND criterion_status <> ?",
		ds.StatusDeleted, criterionID, physicianID, ds.StatusDeleted,
	)

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("критерий %d у врача %d не найден", criterionID, physicianID)
	}

	return nil
}

// GetCriterion возвращает критерий врача в любом статусе, кроме удалённого.
func (r *Repository) GetCriterion(criterionID, physicianID int) (ds.WellsCriterion, error) {
	var criterion ds.WellsCriterion

	err := r.db.
		Where("criterion_id = ? AND criterion_status <> ?", criterionID, ds.StatusDeleted).
		First(&criterion).Error
	if err != nil {
		return ds.WellsCriterion{}, err
	}

	return r.withLikes(criterion, physicianID)
}

// SetLike ставит отметку врача критерию
func (r *Repository) SetLike(criterionID, physicianID, value int) error {
	if value == 0 {
		return r.db.
			Where("criterion_id = ? AND physician_id = ?", criterionID, physicianID).
			Delete(&ds.CriterionLike{}).Error
	}

	like := ds.CriterionLike{
		LikedCriterionID: criterionID,
		LikedByID:        physicianID,
	}

	return r.db.
		Where("criterion_id = ? AND physician_id = ?", criterionID, physicianID).
		FirstOrCreate(&like).Error
}

// likeStat — строка агрегата по таблице отметок.
type likeStat struct {
	CriterionID int
	LikeCount   int
	LikedByMe   int
}

// fillLikes одним запросом считает отметки для списка критериев.
func (r *Repository) fillLikes(criteria []ds.WellsCriterion, physicianID int) error {
	if len(criteria) == 0 {
		return nil
	}

	criterionIDs := make([]int, 0, len(criteria))
	for _, criterion := range criteria {
		criterionIDs = append(criterionIDs, criterion.CriterionID)
	}

	var stats []likeStat

	err := r.db.Model(&ds.CriterionLike{}).
		Select("criterion_id, COUNT(*) AS like_count, COUNT(CASE WHEN physician_id = ? THEN 1 END) AS liked_by_me", physicianID).
		Where("criterion_id IN ?", criterionIDs).
		Group("criterion_id").
		Scan(&stats).Error
	if err != nil {
		return err
	}

	byCriterion := make(map[int]likeStat, len(stats))
	for _, stat := range stats {
		byCriterion[stat.CriterionID] = stat
	}

	for i := range criteria {
		stat := byCriterion[criteria[i].CriterionID]
		criteria[i].LikeCount = stat.LikeCount
		criteria[i].LikedByMe = stat.LikedByMe > 0
	}

	return nil
}

// withLikes считает отметки для одного критерия.
func (r *Repository) withLikes(criterion ds.WellsCriterion, physicianID int) (ds.WellsCriterion, error) {
	criteria := []ds.WellsCriterion{criterion}

	if err := r.fillLikes(criteria, physicianID); err != nil {
		return ds.WellsCriterion{}, err
	}

	return criteria[0], nil
}
