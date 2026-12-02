package settings

import (
	"path/filepath"
	"testing"

	"github.com/oboo/moho/internal/routes"
)

// TestHeroRouteSaved: the route the home's first card shows is kept in the
// file, and a file from before it shows the default route.
func TestHeroRouteSaved(t *testing.T) {
	st := openWith(t, `{"mixedPort": 7899}`)
	if got := st.Get().HeroRoute; got != "" {
		t.Fatalf("an old file chose %q", got)
	}
	if _, err := st.Update(func(s *Settings) { s.HeroRoute = "ai" }); err != nil {
		t.Fatal(err)
	}
	again, err := Open(filepath.Dir(st.path))
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Get().HeroRoute; got != "ai" {
		t.Errorf("after reopening: %q, want ai", got)
	}
	if err := again.Get().Validate(); err != nil {
		t.Errorf("not valid with a hero route: %v", err)
	}
}

// TestHeroFallsBack: a route that is gone, or none chosen, is the default.
func TestHeroFallsBack(t *testing.T) {
	ids := []string{routes.Default, "ai", "media"}
	for chosen, want := range map[string]string{
		"":             routes.Default,
		"ai":           "ai",
		routes.Default: routes.Default,
		"g7":           routes.Default, // deleted since
	} {
		s := Defaults.Clone()
		s.HeroRoute = chosen
		if got := s.Hero(ids); got != want {
			t.Errorf("HeroRoute %q: %q, want %q", chosen, got, want)
		}
	}
}
