package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

const version = "0.1.1"

var idPattern = regexp.MustCompile("^[A-Za-z0-9_-]{1,80}$")

type site struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	StdMedia     string `json:"stdMedia"`
	MediaManager string `json:"mediaManager"`
	WebSocket    string `json:"webSocket"`
	AuthHeader   string `json:"authHeader"`
	Credential   string `json:"credential"`
}

type binding struct {
	site, source, device string
	hint                 int
}

func parseBinding(path string) (binding, bool) {
	parts := strings.Split(path, "/")
	if len(parts) != 4 || len(parts[0]) > 64 || !idPattern.MatchString(parts[0]) ||
		!idPattern.MatchString(parts[1]) || !idPattern.MatchString(parts[2]) || (parts[3] != "1" && parts[3] != "2") {
		return binding{}, false
	}
	hint, _ := strconv.Atoi(parts[3])
	return binding{parts[0], parts[1], parts[2], hint}, true
}

func loadSites(path string) (map[string]*site, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var config struct {
		Sites []*site `json:"sites"`
	}
	if err = json.Unmarshal(data, &config); err != nil {
		return nil, errors.New("invalid sites configuration")
	}
	sites := make(map[string]*site)
	for _, s := range config.Sites {
		if s == nil || !idPattern.MatchString(s.ID) || len(s.ID) > 64 || s.Name == "" || sites[s.ID] != nil ||
			(s.AuthHeader != "bv-api-key" && s.AuthHeader != "Authorization") || s.Credential == "" || strings.ContainsAny(s.Credential, "\r\n") {
			return nil, errors.New("check VSS instance identity and credential settings")
		}
		for _, value := range []string{s.StdMedia, s.MediaManager} {
			u, e := url.Parse(value)
			if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
				return nil, errors.New("invalid VSS service address")
			}
		}
		if s.WebSocket != "" {
			u, e := url.Parse(s.WebSocket)
			if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "ws" && u.Scheme != "wss") {
				return nil, errors.New("invalid VSS WebSocket address")
			}
		}
		sites[s.ID] = s
	}
	if len(sites) == 0 {
		return nil, errors.New("configure at least one VSS instance")
	}
	return sites, nil
}

var httpClient = &http.Client{
	Timeout: 7 * time.Second,
	// Native StdMedia servers can close the control connection immediately after a reply.
	Transport:     &http.Transport{DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func post(ctx context.Context, endpoint string, header http.Header, payload, result any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header = header.Clone()
	req.Header.Set("Content-Type", "application/json")
	response, err := httpClient.Do(req)
	if err != nil {
		return errors.New("service connection failed")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return fmt.Errorf("service HTTP %d", response.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(response.Body, 16<<20)).Decode(result)
}

func (s *site) call(ctx context.Context, base, method string, body, dest any) error {
	var reply struct {
		Code  *int            `json:"ResultCode"`
		Value json.RawMessage `json:"ReturnValue"`
	}
	h := make(http.Header)
	h.Set(s.AuthHeader, s.Credential)
	if err := post(ctx, strings.TrimRight(base, "/")+"/scriptFunction/"+method, h, body, &reply); err != nil {
		return err
	}
	if reply.Code == nil || *reply.Code != 0 {
		return errors.New("VSS refused the request")
	}
	if dest != nil {
		return json.Unmarshal(reply.Value, dest)
	}
	return nil
}

type mediaSession struct {
	site       *site
	id, wsBase string
}

func (s *site) open(ctx context.Context) (*mediaSession, error) {
	id := uuid.NewString()
	var result struct {
		ID     string `json:"sessionID"`
		Server struct {
			Protocols  []string `json:"protocols"`
			Address    string   `json:"address"`
			Port       int      `json:"streamPort"`
			ListenPort int      `json:"listenPort"`
		} `json:"streamServer"`
	}
	err := s.call(ctx, s.StdMedia, "StdMedia/createSession", map[string]any{"sessionID": id, "sessionTimeout": "30s"}, &result)
	if err != nil {
		return nil, err
	}
	if result.ID != "" {
		id = result.ID
	}
	session := &mediaSession{site: s, id: id}
	if !idPattern.MatchString(id) {
		session.close()
		return nil, errors.New("invalid VSS session")
	}
	session.wsBase = strings.TrimRight(s.WebSocket, "/")
	if session.wsBase == "" {
		server := result.Server
		control, _ := url.Parse(s.StdMedia)
		host := server.Address
		port := server.Port
		if host == "" {
			host = control.Hostname()
			port = server.ListenPort
		}
		if len(server.Protocols) == 0 || (server.Protocols[0] != "ws" && server.Protocols[0] != "wss") || port < 1 || port > 65535 {
			session.close()
			return nil, errors.New("VSS returned no WebSocket endpoint")
		}
		session.wsBase = (&url.URL{Scheme: server.Protocols[0], Host: net.JoinHostPort(strings.Trim(host, "[]"), strconv.Itoa(port))}).String()
	}
	return session, nil
}
func (s *mediaSession) close() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = s.site.call(ctx, s.site.StdMedia, "StdMedia/destroySession", map[string]string{"sessionID": s.id}, nil)
}
func (s *mediaSession) request(ctx context.Context, method string, body map[string]string, dest any) error {
	body["sessionID"] = s.id
	return s.site.call(ctx, s.site.StdMedia, "StdMedia/"+method, body, dest)
}

type item struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *site) sources(ctx context.Context) ([]item, error) {
	session, err := s.open(ctx)
	if err != nil {
		return nil, err
	}
	defer session.close()
	var data struct {
		Rows []struct {
			ID       string `json:"mediaSourceGuid"`
			Name     string `json:"mediaSourceName"`
			ViewName string `json:"mediaSourceViewName"`
		} `json:"mediaSourceList"`
	}
	if err = session.request(ctx, "getMediaSourceList", map[string]string{}, &data); err != nil {
		return nil, err
	}
	items := []item{}
	for _, r := range data.Rows {
		if idPattern.MatchString(r.ID) {
			items = append(items, item{r.ID, first(r.ViewName, r.Name, r.ID)})
		}
	}
	return items, nil
}
func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
func (s *site) devices(ctx context.Context, source string, offset int) ([]item, int, error) {
	var page struct {
		Total int `json:"totalSize"`
		Rows  []struct {
			ID       string `json:"guid"`
			Name     string `json:"name"`
			ViewName string `json:"viewName"`
		} `json:"mediaDeviceBriefs"`
	}
	err := s.call(ctx, s.MediaManager, "MediaSource/getMediaDeviceList", []any{source, map[string]int{"index": offset, "pageSize": 200}}, &page)
	if err != nil {
		return nil, 0, err
	}
	items := []item{}
	for _, r := range page.Rows {
		if !idPattern.MatchString(r.ID) {
			return nil, 0, errors.New("invalid device ID")
		}
		items = append(items, item{r.ID, first(r.ViewName, r.Name, r.ID)})
	}
	if len(items) == 0 && offset < page.Total {
		return nil, 0, errors.New("incomplete VSS device page")
	}
	return items, page.Total, nil
}
func (s *site) states(ctx context.Context, source string) (map[string]bool, error) {
	session, err := s.open(ctx)
	if err != nil {
		return nil, err
	}
	defer session.close()
	var rows []struct {
		ID    string `json:"deviceGuid"`
		Hints int    `json:"stateHints"`
	}
	if err = session.request(ctx, "querySourceDeviceStates", map[string]string{"sourceGuid": source}, &rows); err != nil {
		return nil, err
	}
	result := make(map[string]bool, len(rows))
	for _, r := range rows {
		result[strings.ToLower(r.ID)] = r.Hints&1 != 0
	}
	return result, nil
}

// One management session and one player WebSocket are owned by this call. A browser
// closing its window or an RTSP reader going away cancels both, including blocked reads.
func (s *site) play(ctx context.Context, b binding, playerID, token string, clientVersion map[string]string, consume func(int, []byte) error) error {
	session, err := s.open(ctx)
	if err != nil {
		return err
	}
	defer session.close()
	u, err := url.Parse(session.wsBase + "/" + url.PathEscape(session.id) + "/" + url.PathEscape(playerID))
	if err != nil {
		return err
	}
	q := u.Query()
	for _, k := range []string{"jsVersion", "wasmVersion"} {
		if v := clientVersion[k]; v != "" && len(v) <= 128 {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()
	dialer := websocket.Dialer{HandshakeTimeout: 7 * time.Second}
	conn, _, err := dialer.DialContext(ctx, u.String(), nil)
	if err != nil {
		return errors.New("VSS media connection failed")
	}
	defer conn.Close()
	conn.SetReadLimit(16 << 20)
	start := map[string]any{"cmd": 1, "token": token, "sessionID": playerID, "sourceGuid": b.source, "deviceGuid": b.device, "streamHint": b.hint, "playType": 1, "timeout": 15000}
	if len(clientVersion) > 0 {
		start["clientVersion"] = clientVersion
	}
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if err = conn.WriteJSON(start); err != nil {
		return err
	}
	running, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		failures := 0
		for {
			select {
			case <-running.Done():
				conn.Close()
				return
			case <-ticker.C:
				if session.request(running, "notifyAlive", map[string]string{}, nil) != nil {
					failures++
				} else {
					failures = 0
				}
				if failures >= 3 {
					conn.Close()
					return
				}
			}
		}
	}()
	for {
		_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
		kind, data, e := conn.ReadMessage()
		if e != nil {
			return e
		}
		if kind == websocket.BinaryMessage || kind == websocket.TextMessage {
			if e = consume(kind, data); e != nil {
				return e
			}
		}
	}
}

func randomToken() string { var b [24]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
