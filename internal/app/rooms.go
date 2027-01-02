package app

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/justn-hyeok/gchat/internal/filter"
	"github.com/justn-hyeok/gchat/internal/store"
)

func (a *App) registry() (Object, []string) { return store.Ordered(a.path("targets.json")) }

func (a *App) room(alias string) string {
	reg, _ := a.registry()
	sp := str(reg, alias)
	if !spaceID.MatchString(sp) {
		die("등록되지 않은 방: %s (gchat target list)", alias)
	}
	return sp
}

func (a *App) resolve(alias string) string {
	if spaceID.MatchString(alias) {
		return alias
	}
	return a.room(alias)
}

func (a *App) selfSpace(x Args) {
	p := a.path("targets.json")
	t := store.Load(p)
	metaPath := a.path("self-spaces.json")
	meta := store.Load(metaPath)
	// Migrate the original single-slot alias once, preserving its exact space ID.
	if sp := str(t, a.SelfRoom); spaceID.MatchString(sp) && !has(t, "self-1") {
		store.Update(p, func(m Object, _ []string) { m["self-1"] = sp; delete(m, a.SelfRoom) })
		store.Update(metaPath, func(m Object, _ []string) { m["self-1"] = Object{"space": sp, "displayName": "gchat self"} })
		t = store.Load(p)
	}
	action := x.pos(0)
	if action == "list" {
		for i := 1; ; i++ {
			name := fmt.Sprintf("self-%d", i)
			sp := str(t, name)
			if sp == "" {
				if i > 1 {
					break
				}
				continue
			}
			info := obj(meta, name)
			display := first(str(info, "displayName"), "(unnamed)")
			fmt.Printf("%s\t%s\t%s\n", name, display, sp)
		}
		return
	}
	if action == "create" {
		name := x.val("name")
		display := strings.TrimSpace(x.val("display-name"))
		if display == "" {
			display = "gchat " + name
		}
		if len(display) > 128 || strings.ContainsAny(display, "\n\r") {
			die("display-name is invalid")
		}
		if name == "" {
			for i := 1; ; i++ {
				name = fmt.Sprintf("self-%d", i)
				if !has(t, name) {
					break
				}
			}
		}
		if !strings.HasPrefix(name, "self-") || len(name) > 64 || strings.ContainsAny(name, "/\n\t\r") || has(t, name) {
			die("self-space name is unavailable: %s", name)
		}
		if !x.has("go") {
			fmt.Println("Preview: create a private self space as", name)
			return
		}
		a.confirm("Create", name, "Create a Google Chat self space", nil)
		r := a.Client.API("POST", "spaces", Object{"spaceType": "SPACE", "displayName": display}, nil)
		sp := str(r, "name")
		if !spaceID.MatchString(sp) {
			die("invalid space response")
		}
		store.Update(p, func(m Object, _ []string) {
			if has(m, name) {
				die("self alias changed")
			}
			m[name] = sp
		})
		fmt.Printf("created %s: %s\n", name, sp)
		return
	}
	if action == "delete" {
		name := x.val("name")
		display := strings.TrimSpace(x.val("display-name"))
		if display == "" {
			display = "gchat " + name
		}
		if len(display) > 128 || strings.ContainsAny(display, "\n\r") {
			die("display-name is invalid")
		}
		if name == "" {
			name = x.pos(1)
		}
		if name == "" {
			die("self-space delete requires --name self-N")
		}
		if !strings.HasPrefix(name, "self-") || !spaceID.MatchString(str(t, name)) {
			die("no registered self space: %s", name)
		}
		sp := str(t, name)
		if !x.has("go") {
			fmt.Printf("Preview: delete %s (%s)\n", name, sp)
			return
		}
		a.confirm("Delete", name, "Delete the registered self space "+sp, nil)
		a.Client.API("DELETE", sp, nil, nil)
		store.Update(p, func(m Object, _ []string) { delete(m, name) })
		store.Update(metaPath, func(m Object, _ []string) { delete(m, name) })
		fmt.Printf("deleted %s: %s\n", name, sp)
		return
	}
	usage("self-space")
}

func (a *App) target(x Args) {
	p := a.path("targets.json")
	action, k, v := x.pos(0), x.pos(1), x.pos(2)
	if x.Cmd == "make-test-space" {
		if has(store.Load(p), a.SelfRoom) {
			die("self already registered")
		}
		if !x.has("go") {
			fmt.Println("Preview: create a private test space")
			return
		}
		a.confirm("Create", "self", "Create a Google Chat space", nil)
		r := a.Client.API("POST", "spaces", Object{"spaceType": "SPACE", "displayName": "gchat 시험 (나만)"}, nil)
		sp := str(r, "name")
		if !spaceID.MatchString(sp) {
			die("잘못된 방 응답")
		}
		store.Update(p, func(t Object, _ []string) {
			if has(t, a.SelfRoom) {
				die("alias changed")
			}
			t[a.SelfRoom] = sp
		})
		fmt.Printf("시험 스페이스 %s 만들고 별칭 %s 로 등록\n", sp, a.SelfRoom)
		return
	}
	t, keys := a.registry()
	switch action {
	case "list":
		for _, key := range keys {
			fmt.Printf("%s\t%s\n", key, t[key])
		}
	case "find-dm":
		if k == "" {
			usage("target")
		}
		r := a.get("spaces:findDirectMessage", Query{"name": "users/" + k})
		fmt.Println(r["name"], r["spaceType"])
	case "remove":
		if k == "" {
			usage("target")
		}
		store.Update(p, func(m Object, _ []string) { delete(m, k) })
	case "add":
		if len(x.Pos) != 3 || !spaceID.MatchString(v) || k == "" || len(k) > 128 || strings.ContainsAny(k, "/\n\t\r") {
			die("사용법: gchat target add <별칭> spaces/ID")
		}
		store.Update(p, func(m Object, _ []string) {
			if has(m, k) && m[k] != v && !x.has("force") {
				die("이미 있는 별칭: %s → %s (바꾸려면 --force)", k, m[k])
			}
			block(k)
			m[k] = v
		})
		fmt.Printf("등록: %s → %s\n", k, v)
	case "add-auto":
		for _, key := range keys {
			if t[key] == k {
				fmt.Println(key)
				return
			}
		}
		if !spaceID.MatchString(k) {
			die("spaces/ID 가 필요")
		}
		a.get(k, nil)
		alias := "room-" + strings.ToLower(cut(k[7:], 8))
		store.Update(p, func(m Object, keys []string) {
			for _, key := range keys {
				if m[key] == k {
					alias = key
					return
				}
			}
			for has(m, alias) {
				alias += "x"
			}
			m[alias] = k
		})
		fmt.Println(alias)
	}
}

func (a *App) pages(path, key string, q Query, limit int) []Object {
	if q == nil {
		q = Query{}
	}
	out := []Object{}
	seen := map[string]bool{}
	for {
		r := a.get(path, q)
		out = append(out, rows(r, key)...)
		if limit > 0 && len(out) >= limit {
			return out[:limit]
		}
		tok := str(r, "nextPageToken")
		if tok == "" {
			return out
		}
		if seen[tok] {
			die("반복된 페이지 응답")
		}
		seen[tok] = true
		q["pageToken"] = tok
	}
}

func (a *App) members(space string) []Object {
	out := []Object{}
	for _, m := range a.pages(space+"/members", "memberships", Query{"pageSize": "1000"}, 0) {
		if p := obj(m, "member"); p != nil {
			out = append(out, p)
		}
	}
	return out
}

func (a *App) human(space, except string) []string {
	out := []string{}
	for _, m := range a.members(space) {
		if m["type"] == "HUMAN" && str(m, "name") != except {
			out = append(out, str(m, "name"))
		}
	}
	return out
}

func (a *App) me() string {
	if id := a.Client.Subject(); id != "" {
		return id
	}
	if a.Email != "" && !strings.ContainsAny(a.Email, "/?#") {
		spaces := a.allSpaces()
		if len(spaces) > 0 {
			if id := str(obj(a.get(str(spaces[0], "name")+"/members/"+a.Email, nil), "member"), "name"); id != "" {
				return id
			}
		}
	}
	if str(store.Load(a.path("targets.json")), a.SelfRoom) == "" {
		return ""
	}
	if a.SelfRoom == "" {
		die("내 ID 확인용 시험 방 별칭 설정 필요")
	}
	ms := a.human(a.room(a.SelfRoom), "")
	if len(ms) != 1 {
		die("%s 방 멤버가 %d명이라 내 ID를 정할 수 없음", a.SelfRoom, len(ms))
	}

	return ms[0]
}

func (a *App) peer(sp, email string) string {
	k := "uid:" + sp + ":" + email
	if id := str(a.state(), k); id != "" {
		return id
	}
	if a.get("spaces:findDirectMessage", Query{"name": "users/" + email})["name"] != sp {
		die("%s 는 %s 과의 1:1 방이 아님", sp, email)
	}
	peers := a.human(sp, a.me())
	if len(peers) != 1 {
		die("1:1 방 상대를 정할 수 없음")
	}
	a.patch(Object{k: peers[0]})
	return peers[0]
}

func parseTime(s string) time.Time {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05-0700", "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02"} {
		if t, e := time.ParseInLocation(layout, strings.Replace(s, " ", "T", 1), time.Local); e == nil {
			return t
		}
	}
	die("시각 형식 오류")
	return time.Time{}
}

func (a *App) displayTime(s string) string { return parseTime(s).In(a.Location).Format("01-02 15:04") }

func since(s string) string {
	if s == "" {
		return ""
	}
	if d := map[byte]time.Duration{'m': 60 * time.Second, 'h': time.Hour, 'd': 24 * time.Hour}[s[len(s)-1]]; d != 0 {
		n, e := strconv.Atoi(s[:len(s)-1])
		if e == nil && n >= 0 && n <= int((1<<63-1)/d) {
			return iso(time.Now().Add(-time.Duration(n) * d))
		}
	}
	t := parseTime(s).Local()
	if t.Nanosecond() == 0 {
		return t.Format("2006-01-02T15:04:05-07:00")
	}
	return t.Format(time.RFC3339Nano)
}

func (a *App) messages(sp, after, before string, limit int, all bool) []Object {
	q := Query{"pageSize": strconv.Itoa(limit), "orderBy": "createTime desc"}
	if before != "" {
		q["filter"] = fmt.Sprintf(`createTime < "%s"`, before)
	} else if after != "" {
		q["filter"] = fmt.Sprintf(`createTime > "%s"`, after)
	}
	if all {
		limit = 0
	}
	ms := a.pages(sp+"/messages", "messages", q, limit)
	slices.Reverse(ms)
	seen := map[string]bool{}
	out := []Object{}
	for _, m := range ms {
		id := str(m, "name")
		if !messageID.MatchString(id) || !strings.HasPrefix(id, sp+"/messages/") || str(m, "createTime") == "" {
			die("잘못된 메시지 응답")
		}
		parseTime(str(m, "createTime"))
		if !seen[id] {
			out = append(out, m)
			seen[id] = true
		}
	}
	if all {
		sort.SliceStable(out, func(i, j int) bool {
			return parseTime(str(out[i], "createTime")).Before(parseTime(str(out[j], "createTime")))
		})
	}
	return out
}

func (a *App) allSpaces() []Object { return a.pages("spaces", "spaces", Query{"pageSize": "1000"}, 0) }

func (a *App) spaceName(s Object, me func() string) string {
	if name := str(s, "displayName"); name != "" && s["spaceType"] != "DIRECT_MESSAGE" {
		return name
	}
	self, peers := me(), []string{}
	for _, p := range a.members(str(s, "name")) {
		if p["name"] != self {
			fallback := "?"
			if p["type"] == "BOT" {
				fallback = "앱"
			}
			peers = append(peers, first(str(p, "displayName"), fallback))
		}
	}
	return first(strings.Join(peers, ", "), "나")
}

// RoomName asks Google for the current name. Local aliases can point anywhere, so approvals show this too.
func (a *App) RoomName(space string) string {
	name := ""
	if spaceID.MatchString(space) {
		attempt(func() { name = cut(a.masked(a.spaceName(a.get(space, nil), a.me)), 100) })
	}
	if strings.Trim(name, "?, ") == "" { // Google left out the other person.
		name = first(a.masked(str(store.Load(a.path("names.json")), space)), name)
	}
	if strings.Trim(name, "?, ") == "" {
		return "name unknown, check the space ID"
	}
	return name
}

func (a *App) label(alias, space string) string {
	return alias + " → " + a.RoomName(space) + " (" + space + ")"
}

func (a *App) Spaces() []Object {
	me, names := a.me(), store.Load(a.path("names.json"))
	t, keys := a.registry()
	reg := Query{}
	for _, k := range keys {
		reg[str(t, k)] = k
	}
	spaces := a.allSpaces()
	rooms := make([]Object, len(spaces))
	checkAll(parallel(spaces, func(i int, s Object) {
		sp := str(s, "name")
		typ := str(s, "spaceType")
		typ = first(Query{"DIRECT_MESSAGE": "DM", "GROUP_CHAT": "GROUP"}[typ], typ)
		name := a.spaceName(s, func() string { return me })
		alias := reg[sp]
		rooms[i] = Object{"space": sp, "alias": nullable(a.masked(alias)), "type": typ, "name": a.masked(first(str(names, sp), str(names, alias), name)), "active": first(str(s, "lastActiveTime"), str(s, "createTime"))}
	}))
	sort.SliceStable(rooms, func(i, j int) bool { return str(rooms[i], "active") > str(rooms[j], "active") })

	return rooms
}

func line(s string, n int) string {
	lines := strings.FieldsFunc(strings.TrimSpace(s), func(r rune) bool { return strings.ContainsRune("\n\r\v\f\u0085\u2028\u2029", r) })
	if len(lines) == 0 {
		return ""
	}
	return cut(lines[0], n)
}

func (a *App) preview(m Object) string {
	body := str(m, "text")
	if body == "" && len(list(m, "attachment")) > 0 {
		body = "[첨부]"
	}
	return strings.TrimSpace(line(filter.PII(a.masked(body)), 80))
}

func mine(m Object, me string) bool { return me != "" && obj(m, "sender")["name"] == me }

func (a *App) spaces(x Args) {
	rooms := a.Spaces()
	if !x.has("json") {
		for _, r := range rooms {
			fmt.Printf("%s\t%s\t%s\t%s\n", first(str(r, "alias"), "-"), r["type"], r["name"], r["space"])
		}
		return
	}
	me := a.me()
	checkAll(parallel(rooms, func(_ int, r Object) {
		ms := a.messages(str(r, "space"), "", "", 10, false)
		delete(r, "active")
		r["last"] = nil
		count := 0
		for _, m := range ms {
			_, h := a.Allow.Redact(str(m, "text"))
			count += len(h)
		}
		r["masked"] = count
		if len(ms) > 0 {
			m := ms[len(ms)-1]
			r["last"] = Object{"at": m["createTime"], "mine": mine(m, me), "text": a.preview(m)}
		}
	}))
	jsonOut(rooms)
}

func (a *App) Read(target, after, before string, limit int) []Object {
	if limit < 1 || limit > 1000 || after != "" && before != "" {
		die("Invalid range")
	}
	sp, me := a.resolve(target), a.me()
	ms := a.messages(sp, since(after), since(before), limit, false)
	out := []Object{}
	for _, m := range ms {
		sender := a.masked(first(str(obj(m, "sender"), "displayName"), "unknown"))
		if mine(m, me) {
			sender = "me"
		}
		body, h := a.Allow.Redact(str(m, "text"))
		hits := []Object{}
		for i, v := range h {
			hits = append(hits, Object{"i": i, "rule": v.Rule})
		}
		att := attachments(m)
		for _, f := range att {
			f["name"] = a.masked(str(f, "name"))
			f["contentType"] = a.masked(str(f, "contentType"))
		}
		out = append(out, Object{"id": m["name"], "at": m["createTime"], "mine": mine(m, me), "sender": sender, "text": body, "hits": hits, "attachments": att, "reply": a.reply(m), "reactions": nullable(a.masked(a.reactionText(m, me)))})
	}
	return out
}

func (a *App) read(x Args) {
	out := a.Read(x.pos(0), x.val("since"), x.val("before"), x.num("limit", 20))
	if x.has("json") {
		jsonOut(out)
		return
	}
	for _, m := range out {
		fmt.Printf("%s\t%s\t%s\n  %s", a.displayTime(str(m, "at")), m["sender"], m["id"], m["text"])
		for _, f := range m["attachments"].([]Object) {
			fmt.Printf(" [%s]", f["name"])
		}
		if m["reactions"] != nil {
			fmt.Printf(" [%s]", m["reactions"])
		}
		fmt.Println()
	}
}

func (a *App) newMessages(x Args) {
	defer store.Lock(a.path("new.lock"), false)()
	alias, email := x.pos(0), x.val("from")
	sp := a.room(alias)
	peer := a.peer(sp, email)
	k := "new:" + alias + ":" + email
	last := str(a.state(), k)
	if last == "" {
		a.patch(Object{k: stamp()})
		fmt.Println("0건 (기준 시각 설정)")
		return
	}
	times := []string{}
	for _, m := range a.messages(sp, last, "", 100, true) {
		if mine(m, peer) {
			last = str(m, "createTime")
			times = append(times, " "+a.displayTime(last))
		}
	}
	if len(times) > 0 {
		a.patch(Object{k: last})
	}
	fmt.Printf("%d건%s\n", len(times), strings.Join(times, ""))
}

func optional(p, defaultText string) string {
	b, e := os.ReadFile(p)
	if os.IsNotExist(e) {
		return defaultText
	}
	store.Must(e)
	return string(b)
}
