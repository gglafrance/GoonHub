package core

import (
	"errors"
	"strings"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// entityNames holds the rules on the names and aliases of the actors and of the studios (T).
// kind ("actor", "studio") names the entity in the logs and errors.
type entityNames[T any] struct {
	kind string
	// find returns the entities other than excludeID having one of names as name or alias,
	// oldest first
	find func(names []string, excludeID uint) ([]T, error)
	// of returns the ID, name and aliases of an entity
	of     func(*T) (id uint, name string, aliases []string)
	logger *zap.Logger
}

// validate checks the length of a name.
func (n *entityNames[T]) validate(name string) error {
	if name == "" {
		return apperrors.NewValidationErrorWithField("name", n.kind+" name is required")
	}
	if len(name) > 255 {
		return apperrors.NewValidationErrorWithField("name", n.kind+" name must be 255 characters or less")
	}
	return nil
}

// best picks a name match before an alias match (matches are oldest first), with the alias
// that matched.
func (n *entityNames[T]) best(matches []T, name string) (*T, string) {
	for i := range matches {
		if _, entityName, _ := n.of(&matches[i]); strings.EqualFold(entityName, strings.TrimSpace(name)) {
			return &matches[i], ""
		}
	}
	if match, alias := n.using(matches, name); match != nil {
		return match, alias
	}
	// the database folds case slightly differently than Go: trust it
	return &matches[0], ""
}

// using returns the first entity having value as its name or one of its aliases, with the
// alias that matched ("" for the name).
func (n *entityNames[T]) using(entities []T, value string) (*T, string) {
	for i := range entities {
		_, name, aliases := n.of(&entities[i])
		if alias, ok := matchedName(name, aliases, value); ok {
			return &entities[i], alias
		}
	}
	return nil, ""
}

// checkFree returns an EntityConflictError when another entity (than selfID) already has
// name as its name or one of its aliases.
func (n *entityNames[T]) checkFree(selfID uint, name string) error {
	matches, err := n.find([]string{strings.TrimSpace(name)}, selfID)
	if err != nil {
		return apperrors.NewInternalError("failed to check "+n.kind+" name", err)
	}
	if len(matches) == 0 {
		return nil
	}
	existing, _ := n.best(matches, name)
	_, existingName, _ := n.of(existing)
	return apperrors.NewEntityConflictError(n.kind, "name", name, existingName, existing)
}

// prepareAliases normalizes the aliases of entity selfID (0 = new entity) named name, and
// handles those already used by another entity as its name or alias: an EntityConflictError
// when strict, dropped otherwise.
func (n *entityNames[T]) prepareAliases(selfID uint, name string, aliases []string, strict bool) ([]string, error) {
	normalized, err := NormalizeAliases(name, aliases)
	if err != nil {
		return nil, err
	}
	if len(normalized) == 0 {
		return normalized, nil
	}
	others, err := n.find(normalized, selfID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to check "+n.kind+" aliases", err)
	}
	if len(others) == 0 {
		return normalized, nil
	}
	kept := make([]string, 0, len(normalized))
	for _, alias := range normalized {
		owner, _ := n.using(others, alias)
		if owner == nil {
			kept = append(kept, alias)
			continue
		}
		ownerID, ownerName, _ := n.of(owner)
		if strict {
			return nil, apperrors.NewEntityConflictError(n.kind, "aliases", alias, ownerName, owner)
		}
		n.logger.Info("Alias dropped: already used by another "+n.kind,
			zap.String(n.kind, name), zap.String("alias", alias), zap.Uint("used_by", ownerID))
	}
	return kept, nil
}

// findScene returns the scene edited by an actor or studio endpoint, an
// apperrors.NotFoundError when it does not exist.
func findScene(scenes data.SceneRepository, sceneID uint) (*data.Scene, error) {
	scene, err := scenes.GetByID(sceneID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.ErrSceneNotFound(sceneID)
		}
		return nil, apperrors.NewInternalError("failed to find scene", err)
	}
	return scene, nil
}
