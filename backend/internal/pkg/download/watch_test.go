package download

import "testing"

func TestLinkLines(t *testing.T) {
	got := LinkLines("# note\nhttps://a.example/x\nhttps://a.example/x\nnot a url\n")
	if len(got) != 1 || got[0] != "https://a.example/x" {
		t.Fatalf("%v", got)
	}
}
