package gsa

import (
	"encoding/json"
	"net/http"
)

// Game is one entry of /software/games.json: what a client needs to list a game and find its
// lobby, without its secret key.
type Game struct {
	ID       int    `json:"id"`
	Gamename string `json:"gamename"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
}

// Games lists the game catalog (the embedded catalog in the server).
type Games interface {
	List() []Game
}

// gamesDocument is /software/games.json. The original Arcade never asks for it: it is renwspy's
// own addition for new clients, docs/services/web.md.
type gamesDocument struct {
	Schema string `json:"schema"`
	Games  []Game `json:"games"`
}

func (s *Service) serveGames(w http.ResponseWriter) {
	s.gamesOnce.Do(func() {
		doc := gamesDocument{Schema: "renwspy-games/v1", Games: []Game{}}
		if s.deps.Games != nil {
			doc.Games = append(doc.Games, s.deps.Games.List()...)
		}
		s.gamesJSON, _ = json.Marshal(doc) // plain structs: Marshal cannot fail
	})
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(s.gamesJSON)
}
