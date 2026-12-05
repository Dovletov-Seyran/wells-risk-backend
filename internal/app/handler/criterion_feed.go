package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"wells-risk-backend/internal/app/ds"
	"wells-risk-backend/internal/app/redis"
)

const criterionFeedSize = 100

// GetCriterionFeed godoc
// @Summary      Лента критериев
// @ID           getCriterionFeed
// @Description  Случайная лента из 100 неповторяющихся критериев в Redis. При первом запросе создаётся сессия гостя или врача. Следующий запрос использует сессию и номер сотни из предыдущего ответа
// @Tags         Критерии
// @Produce      json
// @Param        feed_session_id  query     string  false  "ид сессии ленты"
// @Param        feed_batch       query     int     false  "номер текущей сотни"
// @Param        criterion_id    query     int     false  "ид текущего критерия"
// @Param        next            query     bool    false  "запросить следующий критерий"
// @Success      200             {object}  ds.CriterionFeedResponse
// @Failure      400
// @Failure      404
// @Failure      500
// @Router       /api/criteria/feed [get]
func (h *Handler) GetCriterionFeed(ctx *gin.Context) {
	sessionID := ctx.Query("feed_session_id")
	if sessionID != "" {
		parsedID, err := uuid.Parse(sessionID)
		if err != nil {
			h.errorHandler(ctx, http.StatusBadRequest, fmt.Errorf("некорректный ид сессии ленты"))
			return
		}
		sessionID = parsedID.String()
	}

	criterionID, err := feedQueryNumber(ctx, "criterion_id")
	if err != nil {
		h.errorHandler(ctx, http.StatusBadRequest, err)
		return
	}
	feedNumber, err := feedQueryNumber(ctx, "feed_batch")
	if err != nil {
		h.errorHandler(ctx, http.StatusBadRequest, err)
		return
	}
	next, err := strconv.ParseBool(ctx.DefaultQuery("next", "false"))
	if err != nil {
		h.errorHandler(ctx, http.StatusBadRequest, fmt.Errorf("next должен быть логическим значением"))
		return
	}

	physicianID := currentPhysicianID(ctx)
	response, err := h.readCriterionFeed(ctx.Request.Context(), sessionID, feedNumber, criterionID, physicianID, next)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		h.errorHandler(ctx, http.StatusNotFound, err)
		return
	}
	if err != nil {
		h.errorHandler(ctx, http.StatusInternalServerError, err)
		return
	}

	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(http.StatusOK, response)
}

func feedQueryNumber(ctx *gin.Context, name string) (int, error) {
	text, present := ctx.GetQuery(name)
	if !present {
		return 0, nil
	}
	value, err := strconv.Atoi(text)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("%s должен быть положительным целым числом", name)
	}
	return value, nil
}

func (h *Handler) readCriterionFeed(ctx context.Context, sessionID string, feedNumber, criterionID, physicianID int, next bool) (ds.CriterionFeedResponse, error) {
	var batch *redis.CriterionFeedBatch
	var err error

	if sessionID != "" {
		batch, err = h.Redis.LoadCriterionFeed(ctx, sessionID)
		if err != nil {
			return ds.CriterionFeedResponse{}, err
		}
	}
	if batch == nil {
		batch, sessionID, err = h.startCriterionFeed(ctx)
		if err != nil {
			return ds.CriterionFeedResponse{}, err
		}
	}

	index := slices.IndexFunc(batch.Criteria, func(entry redis.CriterionFeedEntry) bool {
		return entry.CriterionID == criterionID
	})

	if criterionID != 0 && !next {
		criterion, err := h.Repository.GetPublishedCriterion(criterionID, physicianID)
		return criterionFeedResponse(criterion, sessionID, batch.Number, index+1, physicianID), err
	}

	start := 0
	if next && (feedNumber == 0 || feedNumber == batch.Number) {
		start = index + 1
	}

	criterion, position, err := h.nextPublishedCriterion(batch.Criteria[start:], physicianID)
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return criterionFeedResponse(criterion, sessionID, batch.Number, position, physicianID), err
	}

	previous := make([]int, 0, len(batch.Criteria))
	for _, entry := range batch.Criteria {
		previous = append(previous, entry.CriterionID)
	}
	ids, err := h.Repository.GetRandomPublishedCriterionIDs(ctx, criterionFeedSize, previous)
	if err != nil {
		return ds.CriterionFeedResponse{}, err
	}

	batch, err = h.Redis.AdvanceCriterionFeed(ctx, sessionID, batch.Number, ids)
	if err != nil {
		return ds.CriterionFeedResponse{}, err
	}
	if batch == nil {
		batch, sessionID, err = h.startCriterionFeed(ctx)
		if err != nil {
			return ds.CriterionFeedResponse{}, err
		}
	}

	criterion, position, err = h.nextPublishedCriterion(batch.Criteria, physicianID)
	return criterionFeedResponse(criterion, sessionID, batch.Number, position, physicianID), err
}

func (h *Handler) startCriterionFeed(ctx context.Context) (*redis.CriterionFeedBatch, string, error) {
	ids, err := h.Repository.GetRandomPublishedCriterionIDs(ctx, criterionFeedSize, nil)
	if err != nil {
		return nil, "", err
	}
	if len(ids) == 0 {
		return nil, "", gorm.ErrRecordNotFound
	}
	id := uuid.NewString()
	batch, err := h.Redis.StartCriterionFeed(ctx, id, ids)
	return batch, id, err
}

func (h *Handler) nextPublishedCriterion(entries []redis.CriterionFeedEntry, physicianID int) (ds.WellsCriterion, int, error) {
	for _, entry := range entries {
		criterion, err := h.Repository.GetPublishedCriterion(entry.CriterionID, physicianID)
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return criterion, entry.Position, err
		}
	}

	return ds.WellsCriterion{}, 0, gorm.ErrRecordNotFound
}

func criterionFeedResponse(criterion ds.WellsCriterion, sessionID string, batch, position, physicianID int) ds.CriterionFeedResponse {
	return ds.CriterionFeedResponse{
		CriterionResponse: ds.NewCriterionResponse(criterion, physicianID),
		FeedSessionID:     sessionID,
		FeedBatch:         batch,
		FeedPosition:      position,
	}
}
