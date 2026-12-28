// gchat-gui serves a local, same-origin interface to the current gchat profile.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/justn-hyeok/gchat/internal/app"
)

//go:embed index.html style.css ui.js
var files embed.FS

type request struct {
	Space, Alias, Before, Text, ID, Hash string
}

type service struct {
	host    string
	profile *app.App
}

func (s service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'; object-src 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	if r.Host != s.host {
		http.Error(w, "Forbidden", 403)
		return
	}
	if r.Method == "GET" && (r.URL.Path == "/" || r.URL.Path == "/style.css" || r.URL.Path == "/ui.js") {
		http.FileServerFS(files).ServeHTTP(w, r)
		return
	}
	if r.Method != "POST" || r.Header.Get("Origin") != "http://"+s.host || r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "Forbidden", 403)
		return
	}
	var q request
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 150000)).Decode(&q) != nil {
		http.Error(w, "Invalid request", 400)
		return
	}
	defer func() {
		if recover() != nil {
			http.Error(w, "Operation failed", 400)
		}
	}()
	h.Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	if r.URL.Path == "/mode" {
		enc.Encode(map[string]bool{"demo": s.profile == nil})
		return
	}
	if s.profile == nil {
		http.Error(w, "Demo only", 403)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	a := s.profile.Scoped(ctx)
	switch r.URL.Path {
	case "/rooms":
		enc.Encode(a.Spaces())
	case "/read":
		enc.Encode(a.Read(q.Space, "", q.Before, 40))
	case "/drafts":
		enc.Encode(a.DraftList())
	case "/draft":
		if q.Space == "" || a.Targets()[q.Alias] != q.Space {
			http.Error(w, "Target changed", 409)
			return
		}
		d := a.CreateDraft(app.DraftInput{Target: q.Alias, Text: q.Text})
		if d.Space != q.Space {
			http.Error(w, "Target changed", 409)
			return
		}
		enc.Encode(d)
	case "/send":
		d := a.Preview(q.ID)
		if d.Space != q.Space || d.Hash != q.Hash || d.Status != "draft" {
			http.Error(w, "Review again", 409)
			return
		}
		result := a.Send(q.ID, q.Hash)
		enc.Encode(map[string]string{"status": result.Status})
	default:
		http.NotFound(w, r)
	}
}

func main() {
	demo := flag.Bool("demo", false, "use fictional data without opening a profile")
	port := flag.Int("port", 0, "loopback port (default: automatically selected)")
	flag.Parse()
	var a *app.App
	var err error
	if !*demo {
		a, err = app.Open()
		if err != nil {
			log.Fatal(err)
		}
	}
	l, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		log.Fatal(err)
	}
	host := l.Addr().String()
	fmt.Printf("gchat GUI   http://%s/   (Ctrl+C to stop)\n", host)
	server := http.Server{Handler: service{host, a}, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	log.Fatal(server.Serve(l))
}
