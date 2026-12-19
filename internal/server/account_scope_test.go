package server

import (
	"dedao-learn/internal/db"
	"errors"
	"testing"
)

type accountBackend struct {
	*autoRefreshMockBackend
	offline bool
}

func (b *accountBackend) EbookNotes(string) ([]EbookNote, error) {
	if b.offline {
		return nil, errors.New("offline")
	}
	u, err := b.CurrentUser()
	if err != nil {
		return nil, err
	}
	return []EbookNote{{Note: u.UIDHazy}}, nil
}
func (b *accountBackend) Comments(q CommentQuery) (*CommentPage, error) {
	u, err := b.CurrentUser()
	if err != nil {
		return nil, err
	}
	return &CommentPage{List: []Comment{{ID: u.UIDHazy}}}, nil
}
func TestAccountScopedLibraryNotesComments(t *testing.T) {
	b := &accountBackend{autoRefreshMockBackend: newAutoRefreshMockBackend()}
	dir := t.TempDir()
	open := func() *Server {
		s, e := New(Config{DataDir: dir, Backend: b, DisableMCP: true})
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	s := open()
	defer func() { s.Close() }()
	call := func(method, path string, body any) []any {
		t.Helper()
		r, j := doBrainJSON(t, s, method, path, body)
		if r.Code != 200 {
			t.Fatalf("%s: %d", path, r.Code)
		}
		if path == "/api/lesson/course/x/comments" {
			return j["data"].(map[string]any)["list"].([]any)
		}
		list, _ := j["data"].([]any)
		return list
	}
	if err := s.db.PutEntityCache("ebook_notes", "book", `[{"note":"legacy"}]`, 1); err != nil {
		t.Fatal(err)
	}
	const notes = "/api/ebook/book/notes"
	for i, uid := range []string{"u_auto_refresh", "u_local", "u_auto_refresh", "u_local"} {
		if i == 2 {
			s.Close()
			s = open()
			b.offline = true
			b.setProductsErr(errors.New("offline"))
		}
		call("POST", "/api/auth/switch", map[string]string{"uidHazy": uid})
		if i < 2 {
			b.setProducts("bauhinia", []db.Product{{Enid: uid, Category: "bauhinia", Kind: "course", Title: uid}})
		}
		for path, field := range map[string]string{"/api/library": "enid", notes: "note", "/api/lesson/course/x/comments": "id"} {
			list := call("GET", path, nil)
			if len(list) != 1 || list[0].(map[string]any)[field] != uid {
				t.Errorf("wrong account for %s at step %d", path, i)
			}
		}
	}
	if b.getProductsHits("bauhinia") != 2 {
		t.Error("offline switches should reuse each account's own cache")
	}
	rec, _ := doBrainJSON(t, s, "POST", "/api/lesson/course/x/comments?expectedUid=u_auto_refresh", map[string]string{"content": "test"})
	if rec.Code != 409 {
		t.Errorf("expected stale account rejection, got %d", rec.Code)
	}
	call("POST", "/api/auth/logout", nil)
	if len(call("GET", notes, nil)) != 0 || len(call("GET", "/api/library?localOnly=1", nil)) != 0 {
		t.Error("personal data after logout")
	}
}
