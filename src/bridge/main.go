package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
)

type grant struct {
	binding binding
	expires time.Time
}
type stateCache struct {
	result  map[string]bool
	expires time.Time
}
type access struct {
	sites  map[string]*site
	mu     sync.Mutex
	grants map[string]grant
	cache  map[string]stateCache
}

func jsonResponse(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func fail(w http.ResponseWriter, status int, message string) {
	jsonResponse(w, status, map[string]string{"error": message})
}

type channel struct {
	ID   string `json:"videoChannelId"`
	Name string `json:"channelName"`
	Type int    `json:"channelType"`
	URL  string `json:"url"`
}
type pageResult struct {
	Code int `json:"resCode"`
	Data struct {
		Total int       `json:"total"`
		Rows  []channel `json:"rows"`
	} `json:"resData"`
}

// Delegate session validation and channel visibility to the local CosmoEdge engine.
func cameraPage(r *http.Request, page, size int, name string) (pageResult, error) {
	var result pageResult
	token := r.Header.Get("mtk")
	if len(token) == 0 || len(token) > 8192 {
		return result, errors.New("CosmoEdge login required")
	}
	headers := make(http.Header)
	headers.Set("mtk", token)
	err := post(r.Context(), "http://127.0.0.1:8000/gtw/cwai/Camera/Page", headers, map[string]any{"pageNum": page, "pageSize": size, "channelName": name}, &result)
	if err != nil || result.Code != 1 {
		return result, errors.New("CosmoEdge authorization failed")
	}
	return result, nil
}

func (a *access) api(w http.ResponseWriter, r *http.Request) {
	if _, err := cameraPage(r, 1, 1, ""); err != nil {
		fail(w, 401, "请先登录 CosmoEdge 并取得视频通道访问权限")
		return
	}
	query := r.URL.Query()
	switch r.URL.Path {
	case "/vss-access/api/sites":
		options := make([]item, 0, len(a.sites))
		for _, s := range a.sites {
			options = append(options, item{s.ID, s.Name})
		}
		sort.Slice(options, func(i, j int) bool { return options[i].ID < options[j].ID })
		jsonResponse(w, 200, options)
	case "/vss-access/api/sources", "/vss-access/api/devices":
		s := a.sites[query.Get("site")]
		if s == nil {
			fail(w, 400, "VSS 平台不存在")
			return
		}
		if r.URL.Path == "/vss-access/api/sources" {
			options, err := s.sources(r.Context())
			if err != nil {
				fail(w, 502, "读取 VSS 视频源失败，请检查 StdMedia 地址和凭据")
				return
			}
			jsonResponse(w, 200, options)
			return
		}
		source := query.Get("source")
		offset, err := strconv.Atoi(first(query.Get("offset"), "0"))
		if !idPattern.MatchString(source) || err != nil || offset < 0 {
			fail(w, 400, "无效的视频源或分页位置")
			return
		}
		options, total, err := s.devices(r.Context(), source, offset)
		if err != nil {
			fail(w, 502, "读取 VSS 设备失败，请检查 MediaManager 地址和凭据")
			return
		}
		jsonResponse(w, 200, map[string]any{"items": options, "total": total})
	case "/vss-access/api/preview":
		if r.Method != http.MethodPost {
			fail(w, 405, "请使用 POST")
			return
		}
		var req struct {
			ChannelID   string `json:"channelId"`
			ChannelName string `json:"channelName"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil || !idPattern.MatchString(req.ChannelID) {
			fail(w, 400, "无效的视频通道")
			return
		}
		for page := 1; ; page++ {
			data, err := cameraPage(r, page, 100, req.ChannelName)
			if err != nil {
				fail(w, 401, "读取 CosmoEdge 通道失败")
				return
			}
			for _, ch := range data.Data.Rows {
				if ch.ID != req.ChannelID || ch.Type != 8 || !strings.HasPrefix(ch.URL, "vss://") {
					continue
				}
				key, ok := parseBinding(strings.TrimPrefix(ch.URL, "vss://"))
				if !ok || a.sites[key.site] == nil {
					fail(w, 409, "通道关联的 VSS 平台不存在")
					return
				}
				token := randomToken()
				now := time.Now()
				a.mu.Lock()
				for id, g := range a.grants {
					if !g.expires.After(now) {
						delete(a.grants, id)
					}
				}
				a.grants[token] = grant{key, now.Add(20 * time.Second)}
				a.mu.Unlock()
				jsonResponse(w, 200, map[string]any{"ticket": token, "sourceGuid": key.source, "deviceGuid": key.device, "streamHint": key.hint})
				return
			}
			if len(data.Data.Rows) == 0 || page*100 >= data.Data.Total {
				break
			}
		}
		fail(w, 404, "未找到可访问的 VSS 视频通道")
	default:
		http.NotFound(w, r)
	}
}
func (a *access) status(w http.ResponseWriter, r *http.Request) {
	b, ok := parseBinding(strings.TrimPrefix(r.URL.Path, "/internal/status/"))
	if !ok || a.sites[b.site] == nil {
		w.WriteHeader(404)
		return
	}
	k := b.site + "/" + b.source
	a.mu.Lock()
	cached := a.cache[k]
	a.mu.Unlock()
	if time.Now().After(cached.expires) {
		values, err := a.sites[b.site].states(r.Context(), b.source)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		cached = stateCache{values, time.Now().Add(4 * time.Second)}
		a.mu.Lock()
		for key, value := range a.cache {
			if time.Now().After(value.expires) {
				delete(a.cache, key)
			}
		}
		a.cache[k] = cached
		a.mu.Unlock()
	}
	if !cached.result[strings.ToLower(b.device)] {
		w.WriteHeader(404)
		return
	}
	w.WriteHeader(204)
}

var upgrade = websocket.Upgrader{HandshakeTimeout: 5 * time.Second}

func (a *access) socket(w http.ResponseWriter, r *http.Request) {
	path := strings.Split(strings.TrimPrefix(r.URL.Path, "/vss-access/socket/"), "/")
	if len(path) != 2 || !idPattern.MatchString(path[1]) {
		http.NotFound(w, r)
		return
	}
	a.mu.Lock()
	g, ok := a.grants[path[0]]
	delete(a.grants, path[0])
	a.mu.Unlock()
	if !ok || time.Now().After(g.expires) {
		w.WriteHeader(403)
		return
	}
	socket, err := upgrade.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer socket.Close()
	socket.SetReadLimit(8192)
	_ = socket.SetReadDeadline(time.Now().Add(5 * time.Second))
	var start struct {
		Cmd      int               `json:"cmd"`
		Token    string            `json:"token"`
		Session  string            `json:"sessionID"`
		Versions map[string]string `json:"clientVersion"`
	}
	if socket.ReadJSON(&start) != nil || start.Cmd != 1 || start.Session != path[1] || !idPattern.MatchString(start.Token) {
		return
	}
	_ = socket.SetReadDeadline(time.Time{})
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	// The browser may end this read-only preview. Control commands are never forwarded.
	go func() {
		defer cancel()
		for {
			var msg struct {
				Cmd int `json:"cmd"`
			}
			if socket.ReadJSON(&msg) != nil || msg.Cmd == 6 {
				return
			}
		}
	}()
	_ = a.sites[g.binding.site].play(ctx, g.binding, path[1], start.Token, start.Versions, func(kind int, data []byte) error {
		_ = socket.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return socket.WriteMessage(kind, data)
	})
}

func main() {
	path := flag.String("config", "/etc/vss-access/sites.json", "VSS connection configuration")
	flag.Parse()
	sites, err := loadSites(*path)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	relay := newRTSPBridge(ctx, sites, "127.0.0.1:18554")
	if err = relay.server.Start(); err != nil {
		log.Fatal(err)
	}
	defer relay.server.Close()
	go relay.expire()
	app := &access{sites: sites, grants: map[string]grant{}, cache: map[string]stateCache{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /vss-access/api/health", func(w http.ResponseWriter, _ *http.Request) {
		jsonResponse(w, 200, map[string]string{"version": version})
	})
	mux.HandleFunc("/vss-access/api/", app.api)
	mux.HandleFunc("GET /vss-access/socket/", app.socket)
	mux.HandleFunc("HEAD /internal/status/", app.status)
	server := http.Server{Addr: "127.0.0.1:18143", Handler: mux, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}
	go func() { <-ctx.Done(); server.Close() }()
	if err = server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
