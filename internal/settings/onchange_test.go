package settings

import "testing"

func TestOnChange(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Update(func(s *Settings) { s.Mode = "global" }); err != nil { // nobody listens
		t.Fatal(err)
	}
	var seen []string
	st.OnChange(func() { seen = append(seen, st.Get().Mode) }) // reads them: they are free
	for _, m := range []string{"direct", "rule"} {
		if _, err := st.Update(func(s *Settings) { s.Mode = m }); err != nil {
			t.Fatal(err)
		}
	}
	if len(seen) != 2 || seen[0] != "direct" || seen[1] != "rule" {
		t.Errorf("told of %q", seen)
	}
}
