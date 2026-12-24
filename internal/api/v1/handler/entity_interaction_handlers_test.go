package handler

import (
	"net/http"
	"testing"

	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// interactionRepoCalls sets what the interaction repository of the entity 7 answers to user 1.
type interactionRepoCalls struct {
	found        func(err error)
	interactions func(rating float64, liked bool, err error)
	upsert       func(rating float64, err error)
	deleteRating func(err error)
	isLiked      func(liked bool, err error)
	setLike      func(err error)
	deleteLike   func(err error)
}

func actorInteractionRoutes(t *testing.T, signedIn bool) (*gin.Engine, interactionRepoCalls) {
	ctrl := gomock.NewController(t)
	repo, actors := mocks.NewMockActorInteractionRepository(ctrl), mocks.NewMockActorRepository(ctrl)
	h := NewActorInteractionHandler(core.NewActorInteractionService(repo, zap.NewNop()), actors)
	r := signedInRouter(signedIn)
	r.GET("/e/:uuid/interactions", h.GetInteractions)
	r.PUT("/e/:uuid/rating", h.SetRating)
	r.DELETE("/e/:uuid/rating", h.DeleteRating)
	r.POST("/e/:uuid/like", h.ToggleLike)
	return r, interactionRepoCalls{
		found: func(err error) {
			if err != nil {
				actors.EXPECT().GetByUUID("u-7").Return(nil, err)
				return
			}
			actors.EXPECT().GetByUUID("u-7").Return(&data.Actor{ID: 7}, nil)
		},
		interactions: func(rating float64, liked bool, err error) {
			repo.EXPECT().GetAllInteractions(uint(1), uint(7)).Return(&data.ActorInteractions{Rating: rating, Liked: liked}, err)
		},
		upsert:       func(rating float64, err error) { repo.EXPECT().UpsertRating(uint(1), uint(7), rating).Return(err) },
		deleteRating: func(err error) { repo.EXPECT().DeleteRating(uint(1), uint(7)).Return(err) },
		isLiked:      func(liked bool, err error) { repo.EXPECT().IsLiked(uint(1), uint(7)).Return(liked, err) },
		setLike:      func(err error) { repo.EXPECT().SetLike(uint(1), uint(7)).Return(err) },
		deleteLike:   func(err error) { repo.EXPECT().DeleteLike(uint(1), uint(7)).Return(err) },
	}
}

func studioInteractionRoutes(t *testing.T, signedIn bool) (*gin.Engine, interactionRepoCalls) {
	ctrl := gomock.NewController(t)
	repo, studios := mocks.NewMockStudioInteractionRepository(ctrl), mocks.NewMockStudioRepository(ctrl)
	h := NewStudioInteractionHandler(core.NewStudioInteractionService(repo, zap.NewNop()), studios)
	r := signedInRouter(signedIn)
	r.GET("/e/:uuid/interactions", h.GetInteractions)
	r.PUT("/e/:uuid/rating", h.SetRating)
	r.DELETE("/e/:uuid/rating", h.DeleteRating)
	r.POST("/e/:uuid/like", h.ToggleLike)
	return r, interactionRepoCalls{
		found: func(err error) {
			if err != nil {
				studios.EXPECT().GetByUUID("u-7").Return(nil, err)
				return
			}
			studios.EXPECT().GetByUUID("u-7").Return(&data.Studio{ID: 7}, nil)
		},
		interactions: func(rating float64, liked bool, err error) {
			repo.EXPECT().GetAllInteractions(uint(1), uint(7)).Return(&data.StudioInteractions{Rating: rating, Liked: liked}, err)
		},
		upsert:       func(rating float64, err error) { repo.EXPECT().UpsertRating(uint(1), uint(7), rating).Return(err) },
		deleteRating: func(err error) { repo.EXPECT().DeleteRating(uint(1), uint(7)).Return(err) },
		isLiked:      func(liked bool, err error) { repo.EXPECT().IsLiked(uint(1), uint(7)).Return(liked, err) },
		setLike:      func(err error) { repo.EXPECT().SetLike(uint(1), uint(7)).Return(err) },
		deleteLike:   func(err error) { repo.EXPECT().DeleteLike(uint(1), uint(7)).Return(err) },
	}
}

// The actor and studio interaction endpoints answer the same way, but for the entity named by
// the 404.
func TestActorAndStudioInteractionEndpoints(t *testing.T) {
	for _, e := range []struct {
		name     string
		routes   func(t *testing.T, signedIn bool) (*gin.Engine, interactionRepoCalls)
		notFound string
	}{
		{"actor", actorInteractionRoutes, `{"error":"Actor not found"}`},
		{"studio", studioInteractionRoutes, `{"error":"Studio not found"}`},
	} {
		t.Run(e.name, func(t *testing.T) {
			endpoints := []struct{ method, path string }{
				{http.MethodGet, "/e/u-7/interactions"},
				{http.MethodPut, "/e/u-7/rating"},
				{http.MethodDelete, "/e/u-7/rating"},
				{http.MethodPost, "/e/u-7/like"},
			}
			r, _ := e.routes(t, false)
			for _, ep := range endpoints {
				wantAnswer(t, r, ep.method, ep.path, "", http.StatusUnauthorized, `{"error":"Unauthorized"}`)
			}

			r, repo := e.routes(t, true)
			// A failing lookup is also a 404, and comes before the body
			for _, err := range []error{gorm.ErrRecordNotFound, errTestDB} {
				for _, ep := range endpoints {
					repo.found(err)
					wantAnswer(t, r, ep.method, ep.path, "", http.StatusNotFound, e.notFound)
				}
			}

			repo.found(nil)
			repo.interactions(3.5, true, nil)
			wantAnswer(t, r, http.MethodGet, "/e/u-7/interactions", "", http.StatusOK, `{"liked":true,"rating":3.5}`)
			repo.found(nil)
			repo.interactions(0, false, errTestDB)
			wantAnswer(t, r, http.MethodGet, "/e/u-7/interactions", "", http.StatusInternalServerError, `{"error":"Failed to get interactions"}`)

			for _, c := range []struct{ body, want string }{
				{`{`, `{"error":"Invalid rating value"}`},
				{`{}`, `{"error":"Invalid rating value"}`},
				{`{"rating":9}`, `{"error":"Invalid rating value"}`},
				{`{"rating":0.2}`, `{"error":"Invalid rating value"}`},
				{`{"rating":3.3}`, `{"error":"rating must be in 0.5 increments"}`},
			} {
				repo.found(nil)
				wantAnswer(t, r, http.MethodPut, "/e/u-7/rating", c.body, http.StatusBadRequest, c.want)
			}
			repo.found(nil)
			repo.upsert(4.5, nil)
			wantAnswer(t, r, http.MethodPut, "/e/u-7/rating", `{"rating":4.5}`, http.StatusOK, `{"rating":4.5}`)
			repo.found(nil)
			repo.upsert(4.5, errTestDB)
			wantAnswer(t, r, http.MethodPut, "/e/u-7/rating", `{"rating":4.5}`, http.StatusBadRequest, `{"error":"failed to set rating: db down"}`)

			repo.found(nil)
			repo.deleteRating(nil)
			wantAnswer(t, r, http.MethodDelete, "/e/u-7/rating", "", http.StatusNoContent, "")
			repo.found(nil)
			repo.deleteRating(errTestDB)
			wantAnswer(t, r, http.MethodDelete, "/e/u-7/rating", "", http.StatusInternalServerError, `{"error":"Failed to delete rating"}`)

			repo.found(nil)
			repo.isLiked(false, nil)
			repo.setLike(nil)
			wantAnswer(t, r, http.MethodPost, "/e/u-7/like", "", http.StatusOK, `{"liked":true}`)
			repo.found(nil)
			repo.isLiked(true, nil)
			repo.deleteLike(nil)
			wantAnswer(t, r, http.MethodPost, "/e/u-7/like", "", http.StatusOK, `{"liked":false}`)
			repo.found(nil)
			repo.isLiked(false, errTestDB)
			wantAnswer(t, r, http.MethodPost, "/e/u-7/like", "", http.StatusInternalServerError, `{"error":"Failed to toggle like"}`)
		})
	}
}

func TestSceneInteractionEndpoints(t *testing.T) {
	routes := func(signedIn bool) (*gin.Engine, *mocks.MockInteractionRepository) {
		repo := mocks.NewMockInteractionRepository(gomock.NewController(t))
		h := NewInteractionHandler(core.NewInteractionService(repo, zap.NewNop()))
		r := signedInRouter(signedIn)
		r.GET("/scenes/:id/interactions", h.GetInteractions)
		r.GET("/scenes/:id/rating", h.GetRating)
		r.PUT("/scenes/:id/rating", h.SetRating)
		r.DELETE("/scenes/:id/rating", h.DeleteRating)
		r.GET("/scenes/:id/like", h.GetLike)
		r.POST("/scenes/:id/like", h.ToggleLike)
		r.GET("/scenes/:id/jizzed", h.GetJizzed)
		r.POST("/scenes/:id/jizzed", h.ToggleJizzed)
		return r, repo
	}
	endpoints := []struct{ method, path string }{
		{http.MethodGet, "/interactions"}, {http.MethodGet, "/rating"}, {http.MethodPut, "/rating"}, {http.MethodDelete, "/rating"},
		{http.MethodGet, "/like"}, {http.MethodPost, "/like"}, {http.MethodGet, "/jizzed"}, {http.MethodPost, "/jizzed"},
	}
	anonymous, _ := routes(false)
	r, repo := routes(true)
	for _, ep := range endpoints {
		wantAnswer(t, anonymous, ep.method, "/scenes/abc"+ep.path, "", http.StatusUnauthorized, `{"error":"Unauthorized"}`)
		for _, id := range []string{"abc", "-1", "4294967296"} {
			wantAnswer(t, r, ep.method, "/scenes/"+id+ep.path, "", http.StatusBadRequest, `{"error":"Invalid scene ID"}`)
		}
	}

	e, u, s := repo.EXPECT(), uint(1), uint(7)
	e.GetAllInteractions(u, s).Return(&data.SceneInteractions{Rating: 2, Liked: true, JizzedCount: 3}, nil)
	wantAnswer(t, r, http.MethodGet, "/scenes/7/interactions", "", http.StatusOK, `{"jizzed_count":3,"liked":true,"rating":2}`)
	e.GetAllInteractions(u, s).Return(nil, errTestDB)
	wantAnswer(t, r, http.MethodGet, "/scenes/7/interactions", "", http.StatusInternalServerError, `{"error":"Failed to get interactions"}`)

	e.GetRating(u, s).Return(&data.UserSceneRating{Rating: 4.5}, nil)
	wantAnswer(t, r, http.MethodGet, "/scenes/7/rating", "", http.StatusOK, `{"rating":4.5}`)
	e.GetRating(u, s).Return(nil, gorm.ErrRecordNotFound)
	wantAnswer(t, r, http.MethodGet, "/scenes/7/rating", "", http.StatusOK, `{"rating":0}`)
	e.GetRating(u, s).Return(nil, errTestDB)
	wantAnswer(t, r, http.MethodGet, "/scenes/7/rating", "", http.StatusInternalServerError, `{"error":"Failed to get rating"}`)

	wantAnswer(t, r, http.MethodPut, "/scenes/7/rating", `{"rating":7}`, http.StatusBadRequest, `{"error":"Invalid rating value"}`)
	wantAnswer(t, r, http.MethodPut, "/scenes/7/rating", `{"rating":1.2}`, http.StatusBadRequest, `{"error":"rating must be in 0.5 increments"}`)
	e.UpsertRating(u, s, 1.5).Return(nil)
	wantAnswer(t, r, http.MethodPut, "/scenes/7/rating", `{"rating":1.5}`, http.StatusOK, `{"rating":1.5}`)

	e.DeleteRating(u, s).Return(nil)
	wantAnswer(t, r, http.MethodDelete, "/scenes/7/rating", "", http.StatusNoContent, "")
	e.DeleteRating(u, s).Return(errTestDB)
	wantAnswer(t, r, http.MethodDelete, "/scenes/7/rating", "", http.StatusInternalServerError, `{"error":"Failed to delete rating"}`)

	e.IsLiked(u, s).Return(true, nil)
	wantAnswer(t, r, http.MethodGet, "/scenes/7/like", "", http.StatusOK, `{"liked":true}`)
	e.IsLiked(u, s).Return(false, errTestDB)
	wantAnswer(t, r, http.MethodGet, "/scenes/7/like", "", http.StatusInternalServerError, `{"error":"Failed to get like status"}`)
	e.IsLiked(u, s).Return(false, nil)
	e.SetLike(u, s).Return(nil)
	wantAnswer(t, r, http.MethodPost, "/scenes/7/like", "", http.StatusOK, `{"liked":true}`)
	e.IsLiked(u, s).Return(false, errTestDB)
	wantAnswer(t, r, http.MethodPost, "/scenes/7/like", "", http.StatusInternalServerError, `{"error":"Failed to toggle like"}`)

	e.GetJizzedCount(u, s).Return(0, errTestDB)
	wantAnswer(t, r, http.MethodGet, "/scenes/7/jizzed", "", http.StatusInternalServerError, `{"error":"Failed to get jizzed count"}`)
	e.IncrementJizzed(u, s).Return(0, errTestDB)
	wantAnswer(t, r, http.MethodPost, "/scenes/7/jizzed", "", http.StatusInternalServerError, `{"error":"Failed to increment jizzed"}`)
	e.IncrementJizzed(u, s).Return(2, nil)
	e.GetJizzEvents(u, s).Return(nil, errTestDB)
	wantAnswer(t, r, http.MethodPost, "/scenes/7/jizzed", "", http.StatusInternalServerError, `{"error":"Failed to get jizz history"}`)
}
