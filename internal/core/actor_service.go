package core

import (
	"errors"
	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type ActorService struct {
	actorRepo data.ActorRepository
	sceneRepo data.SceneRepository
	logger    *zap.Logger
	indexer   SceneIndexer
}

func NewActorService(actorRepo data.ActorRepository, sceneRepo data.SceneRepository, logger *zap.Logger) *ActorService {
	return &ActorService{
		actorRepo: actorRepo,
		sceneRepo: sceneRepo,
		logger:    logger,
	}
}

// SetIndexer sets the scene indexer for search index updates.
func (s *ActorService) SetIndexer(indexer SceneIndexer) {
	s.indexer = indexer
}

type CreateActorInput struct {
	Name            string
	Aliases         []string
	ImageURL        string
	Gender          string
	Birthday        *time.Time
	DateOfDeath     *time.Time
	Astrology       string
	Birthplace      string
	Ethnicity       string
	Nationality     string
	CareerStartYear *int
	CareerEndYear   *int
	HeightCm        *int
	WeightKg        *int
	Measurements    string
	Cupsize         string
	HairColor       string
	EyeColor        string
	Tattoos         string
	Piercings       string
	FakeBoobs       bool
	SameSexOnly     bool
	// Strict rejects (409, apperrors.EntityConflictError) a name or an alias already used
	// by another actor as its name or alias. Without it, duplicate names are allowed (import
	// clients rely on it) and aliases used by another actor are dropped.
	Strict bool
}

type UpdateActorInput struct {
	Name            *string
	Aliases         *[]string
	ImageURL        *string
	Gender          *string
	Birthday        *time.Time
	DateOfDeath     *time.Time
	Astrology       *string
	Birthplace      *string
	Ethnicity       *string
	Nationality     *string
	CareerStartYear *int
	CareerEndYear   *int
	HeightCm        *int
	WeightKg        *int
	Measurements    *string
	Cupsize         *string
	HairColor       *string
	EyeColor        *string
	Tattoos         *string
	Piercings       *string
	FakeBoobs       *bool
	SameSexOnly     *bool
	// Strict: see CreateActorInput.Strict (the name is only checked when it changes).
	Strict bool
}

func (s *ActorService) Create(input CreateActorInput) (*data.Actor, error) {
	if input.Name == "" {
		return nil, apperrors.NewValidationErrorWithField("name", "actor name is required")
	}
	if len(input.Name) > 255 {
		return nil, apperrors.NewValidationErrorWithField("name", "actor name must be 255 characters or less")
	}
	if input.Strict {
		if err := s.checkNameFree(0, input.Name); err != nil {
			return nil, err
		}
	}
	aliases, err := s.prepareAliases(0, input.Name, input.Aliases, input.Strict)
	if err != nil {
		return nil, err
	}

	actor := &data.Actor{
		UUID:            uuid.New(),
		Name:            input.Name,
		Aliases:         pq.StringArray(aliases),
		ImageURL:        input.ImageURL,
		Gender:          input.Gender,
		Birthday:        input.Birthday,
		DateOfDeath:     input.DateOfDeath,
		Astrology:       input.Astrology,
		Birthplace:      input.Birthplace,
		Ethnicity:       input.Ethnicity,
		Nationality:     input.Nationality,
		CareerStartYear: input.CareerStartYear,
		CareerEndYear:   input.CareerEndYear,
		HeightCm:        input.HeightCm,
		WeightKg:        input.WeightKg,
		Measurements:    input.Measurements,
		Cupsize:         input.Cupsize,
		HairColor:       input.HairColor,
		EyeColor:        input.EyeColor,
		Tattoos:         input.Tattoos,
		Piercings:       input.Piercings,
		FakeBoobs:       input.FakeBoobs,
		SameSexOnly:     input.SameSexOnly,
	}

	if err := s.actorRepo.Create(actor); err != nil {
		return nil, apperrors.NewInternalError("failed to create actor", err)
	}

	s.logger.Info("Actor created", zap.String("name", input.Name), zap.String("uuid", actor.UUID.String()))
	return actor, nil
}

func (s *ActorService) GetByID(id uint) (*data.Actor, error) {
	actor, err := s.actorRepo.GetByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.ErrActorNotFound(id)
		}
		return nil, apperrors.NewInternalError("failed to find actor", err)
	}
	return actor, nil
}

func (s *ActorService) GetByUUID(uuid string) (*data.ActorWithCount, error) {
	actor, err := s.actorRepo.GetByUUID(uuid)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.ErrActorNotFoundByName(uuid)
		}
		return nil, apperrors.NewInternalError("failed to find actor", err)
	}

	sceneCount, err := s.actorRepo.GetSceneCount(actor.ID)
	if err != nil {
		s.logger.Warn("Failed to get scene count for actor", zap.Uint("actor_id", actor.ID), zap.Error(err))
		sceneCount = 0
	}

	return &data.ActorWithCount{
		Actor:      *actor,
		SceneCount: sceneCount,
	}, nil
}

func (s *ActorService) Update(id uint, input UpdateActorInput) (*data.Actor, error) {
	actor, err := s.actorRepo.GetByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.ErrActorNotFound(id)
		}
		return nil, apperrors.NewInternalError("failed to find actor", err)
	}

	nameChanged := false
	oldAliases := append([]string{}, actor.Aliases...)
	if input.Name != nil {
		if *input.Name == "" {
			return nil, apperrors.NewValidationErrorWithField("name", "actor name is required")
		}
		if len(*input.Name) > 255 {
			return nil, apperrors.NewValidationErrorWithField("name", "actor name must be 255 characters or less")
		}
		if actor.Name != *input.Name {
			nameChanged = true
			if input.Strict {
				if err := s.checkNameFree(id, *input.Name); err != nil {
					return nil, err
				}
			}
		}
		actor.Name = *input.Name
	}
	if input.ImageURL != nil {
		actor.ImageURL = *input.ImageURL
	}
	if input.Gender != nil {
		actor.Gender = *input.Gender
	}
	if input.Birthday != nil {
		actor.Birthday = input.Birthday
	}
	if input.DateOfDeath != nil {
		actor.DateOfDeath = input.DateOfDeath
	}
	if input.Astrology != nil {
		actor.Astrology = *input.Astrology
	}
	if input.Birthplace != nil {
		actor.Birthplace = *input.Birthplace
	}
	if input.Ethnicity != nil {
		actor.Ethnicity = *input.Ethnicity
	}
	if input.Nationality != nil {
		actor.Nationality = *input.Nationality
	}
	if input.CareerStartYear != nil {
		actor.CareerStartYear = input.CareerStartYear
	}
	if input.CareerEndYear != nil {
		actor.CareerEndYear = input.CareerEndYear
	}
	if input.HeightCm != nil {
		actor.HeightCm = input.HeightCm
	}
	if input.WeightKg != nil {
		actor.WeightKg = input.WeightKg
	}
	if input.Measurements != nil {
		actor.Measurements = *input.Measurements
	}
	if input.Cupsize != nil {
		actor.Cupsize = *input.Cupsize
	}
	if input.HairColor != nil {
		actor.HairColor = *input.HairColor
	}
	if input.EyeColor != nil {
		actor.EyeColor = *input.EyeColor
	}
	if input.Tattoos != nil {
		actor.Tattoos = *input.Tattoos
	}
	if input.Piercings != nil {
		actor.Piercings = *input.Piercings
	}
	if input.FakeBoobs != nil {
		actor.FakeBoobs = *input.FakeBoobs
	}
	if input.SameSexOnly != nil {
		actor.SameSexOnly = *input.SameSexOnly
	}
	if input.Aliases != nil {
		aliases, err := s.prepareAliases(id, actor.Name, *input.Aliases, input.Strict)
		if err != nil {
			return nil, err
		}
		actor.Aliases = pq.StringArray(aliases)
	} else if nameChanged {
		// the new name may be one of the aliases: it is no longer an alias
		if aliases, err := NormalizeAliases(actor.Name, actor.Aliases); err == nil {
			actor.Aliases = pq.StringArray(aliases)
		}
	}

	if err := s.actorRepo.Update(actor); err != nil {
		return nil, apperrors.NewInternalError("failed to update actor", err)
	}

	// When the actor name or aliases change, update denormalized actors field and re-index
	// all associated scenes (aliases are searchable)
	if nameChanged || !sameStrings(oldAliases, actor.Aliases) {
		s.reindexActorScenes(id)
	}

	s.logger.Info("Actor updated", zap.Uint("id", id), zap.String("name", actor.Name))
	return actor, nil
}

// reindexActorScenes updates the denormalized actors field and Meilisearch index
// for all scenes associated with the given actor.
func (s *ActorService) reindexActorScenes(actorID uint) {
	sceneIDs, err := s.actorRepo.GetActorSceneIDs(actorID)
	if err != nil {
		s.logger.Warn("Failed to get scene IDs for actor re-indexing",
			zap.Uint("actor_id", actorID),
			zap.Error(err),
		)
		return
	}

	if len(sceneIDs) == 0 {
		return
	}

	// The actors of all the scenes, in one query
	actorsByScene, err := s.actorRepo.GetSceneActorsMultiple(sceneIDs)
	if err != nil {
		s.logger.Warn("Failed to get actors for scenes during re-index",
			zap.Uint("actor_id", actorID),
			zap.Error(err),
		)
		return
	}

	// Update the denormalized actors field of the scenes, in one transaction
	updates := make([]data.SceneActorNames, len(sceneIDs))
	for i, sceneID := range sceneIDs {
		actors := actorsByScene[sceneID]
		actorNames := make([]string, len(actors))
		for j, a := range actors {
			actorNames[j] = a.Name
		}
		updates[i] = data.SceneActorNames{SceneID: sceneID, Actors: actorNames}
	}
	if err := s.sceneRepo.UpdateActorsBatch(updates); err != nil {
		// Scene by scene then, each failure logged
		s.logger.Warn("Failed to update denormalized actors fields in one transaction, updating them one by one",
			zap.Uint("actor_id", actorID),
			zap.Error(err),
		)
		for _, u := range updates {
			if err := s.sceneRepo.UpdateActors(u.SceneID, u.Actors); err != nil {
				s.logger.Warn("Failed to update denormalized actors field",
					zap.Uint("scene_id", u.SceneID),
					zap.Error(err),
				)
			}
		}
	}

	// Re-index the scenes in Meilisearch (trashed ones are not indexed), in batches
	if s.indexer == nil {
		return
	}
	for start := 0; start < len(sceneIDs); start += actorReindexBatch {
		batch := sceneIDs[start:min(start+actorReindexBatch, len(sceneIDs))]
		scenes, err := s.sceneRepo.GetByIDs(batch)
		if err != nil {
			s.logger.Warn("Failed to get scenes for re-index after actor rename",
				zap.Uint("actor_id", actorID),
				zap.Error(err),
			)
			continue
		}
		if err := s.indexer.BulkUpdateSceneIndex(scenes); err != nil {
			s.logger.Warn("Failed to re-index scenes after actor rename",
				zap.Uint("actor_id", actorID),
				zap.Int("count", len(scenes)),
				zap.Error(err),
			)
		}
	}
}

// actorReindexBatch bounds the scenes read and sent to the search index per request when an
// actor is renamed.
const actorReindexBatch = 500

func (s *ActorService) Delete(id uint) error {
	if _, err := s.actorRepo.GetByID(id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperrors.ErrActorNotFound(id)
		}
		return apperrors.NewInternalError("failed to find actor", err)
	}

	if err := s.actorRepo.Delete(id); err != nil {
		return apperrors.NewInternalError("failed to delete actor", err)
	}

	s.logger.Info("Actor deleted", zap.Uint("id", id))
	return nil
}

func (s *ActorService) List(page, limit int, query, sort string, genders []string) ([]data.ActorWithCount, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	if query != "" {
		return s.actorRepo.Search(query, page, limit, sort, genders)
	}
	return s.actorRepo.List(page, limit, sort, genders)
}

func (s *ActorService) GetSceneActors(sceneID uint) ([]data.Actor, error) {
	if _, err := s.sceneRepo.GetByID(sceneID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.ErrSceneNotFound(sceneID)
		}
		return nil, apperrors.NewInternalError("failed to find scene", err)
	}

	return s.actorRepo.GetSceneActors(sceneID)
}

func (s *ActorService) SetSceneActors(sceneID uint, actorIDs []uint) ([]data.Actor, error) {
	if _, err := s.sceneRepo.GetByID(sceneID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.ErrSceneNotFound(sceneID)
		}
		return nil, apperrors.NewInternalError("failed to find scene", err)
	}

	if err := s.actorRepo.SetSceneActors(sceneID, actorIDs); err != nil {
		return nil, apperrors.NewInternalError("failed to set scene actors", err)
	}

	// Get actor names for the denormalized field
	actors, err := s.actorRepo.GetSceneActors(sceneID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to get scene actors", err)
	}

	// Sync denormalized actors field on scene
	actorNames := make([]string, len(actors))
	for i, actor := range actors {
		actorNames[i] = actor.Name
	}
	if err := s.sceneRepo.UpdateActors(sceneID, actorNames); err != nil {
		s.logger.Warn("Failed to update denormalized actors field",
			zap.Uint("scene_id", sceneID),
			zap.Error(err),
		)
	}

	// Re-index scene in search engine after actor changes
	if s.indexer != nil {
		// Fetch fresh scene with updated actors
		scene, err := s.sceneRepo.GetByID(sceneID)
		if err == nil {
			if err := s.indexer.UpdateSceneIndex(scene); err != nil {
				s.logger.Warn("Failed to update scene in search index after actor change",
					zap.Uint("scene_id", sceneID),
					zap.Error(err),
				)
			}
		}
	}

	return actors, nil
}

func (s *ActorService) GetActorScenes(actorID uint, page, limit int) ([]data.Scene, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	if _, err := s.actorRepo.GetByID(actorID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, 0, apperrors.ErrActorNotFound(actorID)
		}
		return nil, 0, apperrors.NewInternalError("failed to find actor", err)
	}

	return s.actorRepo.GetActorScenes(actorID, page, limit)
}

func (s *ActorService) UpdateImageURL(id uint, imageURL string) (*data.Actor, error) {
	actor, err := s.actorRepo.GetByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.ErrActorNotFound(id)
		}
		return nil, apperrors.NewInternalError("failed to find actor", err)
	}

	actor.ImageURL = imageURL
	if err := s.actorRepo.Update(actor); err != nil {
		return nil, apperrors.NewInternalError("failed to update actor image", err)
	}

	s.logger.Info("Actor image updated", zap.Uint("id", id), zap.String("image_url", imageURL))
	return actor, nil
}
