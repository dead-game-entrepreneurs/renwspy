package kombat

import (
	"github.com/dead-game-entrepreneurs/renwspy/internal/admin/news"
)

// NewsModule is the engine's news for the admin API: the site's index shows
// the newest maxNews posts, each headed by its first line in a 20-byte field
// (docs/games/mkarmps2/README.md#news).
var NewsModule = news.Module{Descriptor: news.Descriptor{
	Kind:     news.KindPosts,
	Locales:  []string{},
	Dated:    true,
	Headline: &news.Headline{Source: news.FirstLine, Max: maxField},
	Body:     news.Body{Max: maxNewsBody, Charset: news.CharsetLatin1, Multiline: true},
	Shown:    maxNews,
	Help: "Shown in the game's online News list, newest first: the first line is the headline and " +
		"the date is shown with it. Every language sees the same text.",
}}

// maxNewsBody is a server limit: the client's own was not read.
const maxNewsBody = 4096

// NewsFeatures are the game's news for the admin API, by catalog game ID.
func (g *Game) NewsFeatures(store news.Store) map[int]*news.Posts {
	out := map[int]*news.Posts{}
	for _, id := range g.GameIDs() {
		out[id] = &news.Posts{Module: NewsModule, GameID: id, Store: store}
	}
	return out
}
