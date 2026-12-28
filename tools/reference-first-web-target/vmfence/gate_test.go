package vmfence

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestIncarnation(t *testing.T) {
	var g Gate
	calls := 0
	// The restored edge has exactly the old private values, even on login.
	edge := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method == "GET" && r.URL.Path == "/" {
			for _, name := range []string{"tei_session", "tei_login"} {
				http.SetCookie(w, &http.Cookie{Name: name, Value: "private", HttpOnly: true, Secure: true, Path: "/", SameSite: http.SameSiteLaxMode, Expires: time.Now().Add(time.Hour)})
			}
		} else if reqCookie(r, "tei_session") != "private" && reqCookie(r, "tei_login") != "private" {
			t.Error("no guest cookie")
		}
	})
	request := func(method, path string, want int, cookies ...*http.Cookie) []*http.Cookie {
		t.Helper()
		r := httptest.NewRequest(method, path, nil)
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("got %d want %d", w.Code, want)
		}
		return w.Result().Cookies()
	}
	request("GET", "/", 503)
	g.Admit(edge)
	old := request("GET", "/", 200)
	for _, c := range old {
		if !c.HttpOnly || !c.Secure || c.Value == "private" || c.SameSite != http.SameSiteLaxMode {
			t.Fatal("cookie boundary")
		}
	}
	request("POST", "/", 200, old[0])
	request("GET", "/callback", 200, old[1])
	request("POST", "/", 401, old[0], old[0])
	request("POST", "/", 401, &http.Cookie{Name: "tei_session", Value: old[1].Value})
	g.Fence()
	request("POST", "/", 503, old[0])
	g.Admit(edge)
	request("POST", "/", 401, old[0])
	request("GET", "/callback", 401, old[1])
	if calls != 3 {
		t.Fatal("request crossed boundary")
	}
	fresh := request("GET", "/", 200, old[0])
	if old[0].Value == fresh[0].Value {
		t.Fatal("handle reused")
	}
	request("POST", "/", 200, fresh[0])
	request("POST", "/", 401, old[0])
}

func TestDrain(t *testing.T) {
	var g Gate
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	g.Admit(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-release
	}))
	go g.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	<-entered
	go func() { g.Fence(); close(done) }()
	select {
	case <-done:
		t.Fatal("restore overlapped a request")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("drain never completed")
	}
}
