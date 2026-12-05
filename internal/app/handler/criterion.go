package handler

import (
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"wells-risk-backend/internal/app/ds"
	"wells-risk-backend/internal/app/repository"
)

// GetCriteria godoc
// @Summary      Список критериев
// @ID           listCriteria
// @Description  Страница опубликованных критериев с фильтром по минимальному весу
// @Tags         Критерии
// @Produce      json
// @Param        min_points  query     number  false  "минимальный вес критерия в баллах Уэллса"
// @Param        page        query     int     false  "номер страницы" minimum(1) default(1)
// @Param        limit       query     int     false  "критериев на странице" minimum(1) maximum(100) default(10)
// @Success      200         {object}  ds.CriteriaPageResponse
// @Failure      400
// @Failure      500
// @Router       /api/criteria [get]
func (h *Handler) GetCriteria(ctx *gin.Context) {
	physicianID := currentPhysicianID(ctx)

	page, err := strconv.Atoi(ctx.DefaultQuery("page", "1"))
	if err != nil || page < 1 {
		h.errorHandler(ctx, http.StatusBadRequest, fmt.Errorf("номер страницы должен быть положительным целым числом"))
		return
	}
	limit, err := strconv.Atoi(ctx.DefaultQuery("limit", "10"))
	if err != nil || limit < 1 || limit > 100 || page-1 > math.MaxInt/limit {
		h.errorHandler(ctx, http.StatusBadRequest, fmt.Errorf("некорректный размер страницы или смещение"))
		return
	}

	var minPoints *float64
	if input := ctx.Query("min_points"); input != "" {
		points, err := parsePoints(input)
		if err != nil || math.IsNaN(points) || math.IsInf(points, 0) {
			h.errorHandler(ctx, http.StatusBadRequest, fmt.Errorf("некорректный минимальный вес критерия"))
			return
		}
		minPoints = &points
	}

	criteria, total, err := h.Repository.GetPublishedCriteria(
		ctx.Request.Context(), minPoints, physicianID, limit, (page-1)*limit,
	)
	if err != nil {
		h.errorHandler(ctx, http.StatusInternalServerError, err)
		return
	}

	ctx.JSON(http.StatusOK, ds.CriteriaPageResponse{
		Total: total,
		Page:  page,
		Limit: limit,
		Data:  ds.NewCriterionListResponse(criteria, physicianID),
	})
}

// GetCriterionDraft godoc
// @Summary      Черновик критерия
// @ID           getCriterionDraft
// @Description  Черновик текущего врача, ид не указывается. У врача не более одного черновика
// @Tags         Критерии
// @Produce      json
// @Security     ApiKeyAuth
// @Success      200  {object}  ds.CriterionResponse
// @Failure      403
// @Failure      404
// @Router       /api/criteria/draft [get]
func (h *Handler) GetCriterionDraft(ctx *gin.Context) {
	physicianID := currentPhysicianID(ctx)

	criterion, err := h.Repository.GetDraftCriterion(physicianID)
	if err != nil {
		h.errorHandler(ctx, http.StatusNotFound, err)
		return
	}

	ctx.JSON(http.StatusOK, ds.NewCriterionResponse(criterion, physicianID))
}

// CreateCriterion godoc
// @Summary      Добавление критерия
// @ID           createCriterion
// @Description  Новый критерий в статусе черновик, создатель берётся из JWT. Изображение и видео загружаются в MinIO, в БД сохраняются ключи файлов
// @Tags         Критерии
// @Accept       multipart/form-data
// @Produce      json
// @Security     ApiKeyAuth
// @Param        criterion_name     formData  string  true   "название критерия"
// @Param        short_description  formData  string  false  "краткое описание"
// @Param        criterion_group    formData  string  false  "группа критерия"
// @Param        wells_points       formData  number  false  "вес критерия в баллах Уэллса"
// @Param        image              formData  file    false  "изображение критерия"
// @Param        video              formData  file    false  "короткое видео критерия"
// @Success      201                {object}  ds.CriterionResponse
// @Failure      400
// @Failure      403
// @Failure      409
// @Failure      500
// @Router       /api/criteria [post]
func (h *Handler) CreateCriterion(ctx *gin.Context) {
	physicianID := currentPhysicianID(ctx)

	if err := ctx.Request.ParseMultipartForm(32 << 20); err != nil {
		h.errorHandler(ctx, http.StatusBadRequest, err)
		return
	}

	name := strings.TrimSpace(ctx.Request.FormValue("criterion_name"))
	if name == "" {
		h.errorHandler(ctx, http.StatusBadRequest, fmt.Errorf("не указано название критерия"))
		return
	}

	criterion := ds.WellsCriterion{
		CriterionName:    name,
		ShortDescription: strings.TrimSpace(ctx.Request.FormValue("short_description")),
		CriterionGroup:   strings.TrimSpace(ctx.Request.FormValue("criterion_group")),
		CriterionStatus:  ds.StatusDraft,
		CreatedAt:        time.Now(),
		CreatorID:        physicianID,
	}

	if input := ctx.Request.FormValue("wells_points"); input != "" {
		points, err := parsePoints(input)
		if err != nil {
			h.errorHandler(ctx, http.StatusBadRequest, err)
			return
		}

		criterion.WellsPoints = points
	}

	imageHeader, hasImage, err := formFile(ctx, "image")
	if err != nil {
		h.errorHandler(ctx, http.StatusBadRequest, err)
		return
	}

	if hasImage {
		if err := validateUpload(imageHeader, imageTypes); err != nil {
			h.errorHandler(ctx, http.StatusBadRequest, err)
			return
		}
	}

	videoHeader, hasVideo, err := formFile(ctx, "video")
	if err != nil {
		h.errorHandler(ctx, http.StatusBadRequest, err)
		return
	}

	if hasVideo {
		if err := validateUpload(videoHeader, videoTypes); err != nil {
			h.errorHandler(ctx, http.StatusBadRequest, err)
			return
		}
	}

	// У врача не может быть больше одного черновика критерия.
	drafts, err := h.Repository.CountDrafts(physicianID)
	if err != nil {
		h.errorHandler(ctx, http.StatusInternalServerError, err)
		return
	}

	if drafts > 0 {
		h.errorHandler(ctx, http.StatusConflict, fmt.Errorf("у врача уже есть черновик критерия"))
		return
	}

	if err := h.Repository.CreateCriterion(&criterion); err != nil {
		h.errorHandler(ctx, http.StatusInternalServerError, err)
		return
	}

	if hasImage {
		if _, err := h.Repository.UploadCriterionFile(criterion.CriterionID, repository.FileImage, imageHeader); err != nil {
			h.errorHandler(ctx, http.StatusInternalServerError, err)
			return
		}
	}

	if hasVideo {
		if _, err := h.Repository.UploadCriterionFile(criterion.CriterionID, repository.FileVideo, videoHeader); err != nil {
			h.errorHandler(ctx, http.StatusInternalServerError, err)
			return
		}
	}

	created, err := h.Repository.GetCriterion(criterion.CriterionID, physicianID)
	if err != nil {
		h.errorHandler(ctx, http.StatusInternalServerError, err)
		return
	}

	ctx.JSON(http.StatusCreated, ds.NewCriterionResponse(created, physicianID))
}

type publishCriterionRequest struct {
	ShortDescription string   `json:"short_description" binding:"required,max=500"`
	DescriptionEN    *string  `json:"description_en" binding:"omitempty,min=50,max=100"`
	CriterionGroup   string   `json:"criterion_group" binding:"required,max=50"`
	WellsPoints      *float64 `json:"wells_points" binding:"required,gte=-2,lte=3"`
}

var englishDescription = regexp.MustCompile(`^[A-Za-z0-9 ,.;:()'!?/-]{50,100}$`)
var englishLetter = regexp.MustCompile(`[A-Za-z]`)

// GetCriterionCatalog godoc
// @Summary      Каталог для поиска по изображению
// @ID           getCriterionCatalog
// @Description  Опубликованные критерии с английскими описаниями для нативного приложения
// @Tags         Критерии
// @Produce      json
// @Success      200  {array}   ds.CriterionResponse
// @Failure      500
// @Router       /api/criteria/catalog [get]
func (h *Handler) GetCriterionCatalog(ctx *gin.Context) {
	criteria, err := h.Repository.GetCriterionCatalog(ctx.Request.Context())
	if err != nil {
		h.errorHandler(ctx, http.StatusInternalServerError, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(http.StatusOK, ds.NewCriterionListResponse(criteria, 0))
}

// PublishCriterion godoc
// @Summary      Публикация критерия
// @ID           publishCriterion
// @Description  Публикует свой черновик, заполняет дату формирования и сохраняет описание, группу и баллы из JSON. Если тела нет, публикует с сохранёнными полями
// @Tags         Критерии
// @Accept       json
// @Produce      json
// @Security     ApiKeyAuth
// @Param        id   path      int                      true   "ид критерия"
// @Param        body body      publishCriterionRequest  false  "описание, группа, вес критерия"
// @Success      200  {object}  ds.CriterionResponse
// @Failure      400
// @Failure      403
// @Failure      404
// @Router       /api/criteria/{id}/publish [put]
func (h *Handler) PublishCriterion(ctx *gin.Context) {
	physicianID := currentPhysicianID(ctx)

	criterionID, err := parseID(ctx)
	if err != nil {
		h.errorHandler(ctx, http.StatusBadRequest, err)
		return
	}

	var details *ds.CriterionDetails

	if ctx.Request.Body != nil && ctx.Request.ContentLength != 0 {
		var request publishCriterionRequest
		if err := ctx.ShouldBindJSON(&request); err != nil {
			h.errorHandler(ctx, http.StatusBadRequest, err)
			return
		}
		if request.DescriptionEN != nil {
			description := strings.TrimSpace(*request.DescriptionEN)
			if !englishDescription.MatchString(description) || !englishLetter.MatchString(description) {
				h.errorHandler(ctx, http.StatusBadRequest, fmt.Errorf("укажите описание на английском языке длиной от 50 до 100 символов"))
				return
			}
			request.DescriptionEN = &description
		}

		details = &ds.CriterionDetails{
			ShortDescription: strings.TrimSpace(request.ShortDescription),
			DescriptionEN:    request.DescriptionEN,
			CriterionGroup:   strings.TrimSpace(request.CriterionGroup),
			WellsPoints:      *request.WellsPoints,
		}
		if details.ShortDescription == "" || details.CriterionGroup == "" {
			h.errorHandler(ctx, http.StatusBadRequest, fmt.Errorf("укажите описание и группу критерия"))
			return
		}
	}

	if err := h.Repository.PublishCriterion(criterionID, physicianID, details); err != nil {
		h.errorHandler(ctx, http.StatusNotFound, err)
		return
	}

	criterion, err := h.Repository.GetCriterion(criterionID, physicianID)
	if err != nil {
		h.errorHandler(ctx, http.StatusInternalServerError, err)
		return
	}

	ctx.JSON(http.StatusOK, ds.NewCriterionResponse(criterion, physicianID))
}

// DeleteCriterion godoc
// @Summary      Удаление критерия
// @ID           deleteCriterion
// @Description  Логическое удаление: статус меняется на удалён. Только свои критерии
// @Tags         Критерии
// @Security     ApiKeyAuth
// @Param        id   path  int  true  "ид критерия"
// @Success      204
// @Failure      400
// @Failure      403
// @Failure      404
// @Router       /api/criteria/{id} [delete]
func (h *Handler) DeleteCriterion(ctx *gin.Context) {
	physicianID := currentPhysicianID(ctx)

	criterionID, err := parseID(ctx)
	if err != nil {
		h.errorHandler(ctx, http.StatusBadRequest, err)
		return
	}

	if err := h.Repository.DeleteCriterion(criterionID, physicianID); err != nil {
		h.errorHandler(ctx, http.StatusNotFound, err)
		return
	}

	ctx.Status(http.StatusNoContent)
}

// likeRequest — тело запроса отметки
type likeRequest struct {
	Value *int `json:"value" binding:"required" example:"1"`
}

// LikeCriterion godoc
// @Summary      Лайк критерия
// @ID           setCriterionLike
// @Description  Лайк текущего врача: value = 1 ставит лайк, value = 0 отменяет
// @Tags         Критерии
// @Accept       json
// @Produce      json
// @Security     ApiKeyAuth
// @Param        id    path      int          true  "ид критерия"
// @Param        body  body      likeRequest  true  "значение лайка"
// @Success      200   {object}  ds.CriterionResponse
// @Failure      400
// @Failure      403
// @Failure      404
// @Router       /api/criteria/{id}/like [post]
func (h *Handler) LikeCriterion(ctx *gin.Context) {
	physicianID := currentPhysicianID(ctx)

	criterionID, err := parseID(ctx)
	if err != nil {
		h.errorHandler(ctx, http.StatusBadRequest, err)
		return
	}

	var request likeRequest

	if err := ctx.ShouldBindJSON(&request); err != nil {
		h.errorHandler(ctx, http.StatusBadRequest, err)
		return
	}

	if *request.Value != 0 && *request.Value != 1 {
		h.errorHandler(ctx, http.StatusBadRequest, fmt.Errorf("value должно быть 0 или 1"))
		return
	}

	criterion, err := h.Repository.GetPublishedCriterion(criterionID, physicianID)
	if err != nil {
		h.errorHandler(ctx, http.StatusNotFound, err)
		return
	}

	if err := h.Repository.SetLike(criterion.CriterionID, physicianID, *request.Value); err != nil {
		h.errorHandler(ctx, http.StatusInternalServerError, err)
		return
	}

	updated, err := h.Repository.GetPublishedCriterion(criterionID, physicianID)
	if err != nil {
		h.errorHandler(ctx, http.StatusInternalServerError, err)
		return
	}

	ctx.JSON(http.StatusOK, ds.NewCriterionResponse(updated, physicianID))
}
