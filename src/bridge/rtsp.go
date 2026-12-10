package main

import (
	"context"
	"encoding/binary"
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/bluenviron/gortsplib/v4"
	"github.com/bluenviron/gortsplib/v4/pkg/base"
	"github.com/bluenviron/gortsplib/v4/pkg/description"
	"github.com/bluenviron/gortsplib/v4/pkg/format"
	"github.com/bluenviron/gortsplib/v4/pkg/liberrors"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/pion/rtp"
)

type rtspBridge struct {
	server  *gortsplib.Server
	sites   map[string]*site
	ctx     context.Context
	mu      sync.Mutex
	feeds   map[string]*feed
	readers map[*gortsplib.ServerSession]*rtspReader
}

type rtspReader struct {
	feed        *feed
	queueFailed bool
}

type feed struct {
	ready   chan struct{}
	stream  *gortsplib.ServerStream
	cancel  context.CancelFunc
	readers int
	touched time.Time
}

func newRTSPBridge(ctx context.Context, sites map[string]*site, address string) *rtspBridge {
	r := &rtspBridge{
		ctx:     ctx,
		sites:   sites,
		feeds:   make(map[string]*feed),
		readers: make(map[*gortsplib.ServerSession]*rtspReader),
	}
	r.server = &gortsplib.Server{
		RTSPAddress: address,
		// An 8 MiB Annex B access unit can produce about 5,800 RTP fragments
		// in one burst. Leave room for the full frame while TCP drains the queue.
		WriteQueueSize: 8192,
		Handler:        r,
	}
	return r
}

type videoParams struct{ vps, sps265, pps265, sps264, pps264 []byte }

func (p *videoParams) detect(au [][]byte) format.Format {
	for _, n := range au {
		if len(n) < 2 {
			continue
		}
		if n[0]&0x80 != 0 {
			continue
		}
		if n[0]&1 == 0 && n[1]&7 != 0 {
			switch (n[0] >> 1) & 63 {
			case 32:
				p.vps = n
			case 33:
				p.sps265 = n
			case 34:
				p.pps265 = n
			}
		}
		switch n[0] & 31 {
		case 7:
			p.sps264 = n
		case 8:
			p.pps264 = n
		}
	}
	if p.vps != nil && p.sps265 != nil && p.pps265 != nil {
		return &format.H265{PayloadTyp: 96, VPS: p.vps, SPS: p.sps265, PPS: p.pps265}
	}
	if p.sps264 != nil && p.pps264 != nil {
		return &format.H264{PayloadTyp: 96, SPS: p.sps264, PPS: p.pps264, PacketizationMode: 1}
	}
	return nil
}

// StdMedia v2 video records carry a 48-byte little-endian header followed by
// one Annex B access unit. Inspect only the payload for start codes.
func videoPacket(data []byte) (h264.AnnexB, uint64, bool) {
	if len(data) < 52 || binary.LittleEndian.Uint16(data) != 2 || binary.LittleEndian.Uint16(data[2:]) != 1 {
		return nil, 0, false
	}
	var au h264.AnnexB
	if au.Unmarshal(data[48:]) != nil || len(au) == 0 {
		return nil, 0, false
	}
	return au, binary.LittleEndian.Uint64(data[32:40]), true
}

type encoder interface {
	Encode([][]byte) ([]*rtp.Packet, error)
}

func packetizer(f format.Format) (encoder, error) {
	switch typed := f.(type) {
	case *format.H265:
		return typed.CreateEncoder()
	case *format.H264:
		return typed.CreateEncoder()
	default:
		return nil, errors.New("unsupported video codec")
	}
}

func (r *rtspBridge) run(ctx context.Context, key string, b binding, f *feed) {
	var stream *gortsplib.ServerStream
	var media *description.Media
	var enc encoder
	var params videoParams
	var firstTimestamp uint64
	consume := func(kind int, data []byte) error {
		if kind != websocket.BinaryMessage {
			return nil
		}
		au, timestamp, ok := videoPacket(data)
		if !ok {
			return nil
		}
		if stream == nil {
			codec := params.detect(au)
			if codec == nil {
				return nil
			}
			var err error
			enc, err = packetizer(codec)
			if err != nil {
				return err
			}
			media = &description.Media{Type: description.MediaTypeVideo, Formats: []format.Format{codec}}
			candidate := &gortsplib.ServerStream{Server: r.server, Desc: &description.Session{Medias: []*description.Media{media}}}
			if err = candidate.Initialize(); err != nil {
				return err
			}
			stream = candidate
			firstTimestamp = timestamp
			r.mu.Lock()
			f.stream = stream
			close(f.ready)
			r.mu.Unlock()
		}
		packets, err := enc.Encode(au)
		if err != nil {
			return err
		}
		for _, packet := range packets {
			packet.Timestamp = uint32((timestamp - firstTimestamp) * 90)
			if err = stream.WritePacketRTP(media, packet); err != nil {
				return err
			}
		}
		return nil
	}
	_ = r.sites[b.site].play(ctx, b, uuid.NewString(), uuid.NewString(), nil, consume)
	r.mu.Lock()
	if r.feeds[key] == f {
		delete(r.feeds, key)
	}
	if stream == nil {
		close(f.ready)
	}
	r.mu.Unlock()
	f.cancel()
	if stream != nil {
		stream.Close()
	}
}

func (r *rtspBridge) lookup(path string, session *gortsplib.ServerSession) (*base.Response, *gortsplib.ServerStream, error) {
	key := strings.TrimPrefix(path, "/")
	b, ok := parseBinding(strings.TrimPrefix(key, "vss/"))
	if !strings.HasPrefix(key, "vss/") || !ok || r.sites[b.site] == nil {
		return &base.Response{StatusCode: base.StatusNotFound}, nil, nil
	}
	r.mu.Lock()
	f := r.feeds[key]
	if f == nil {
		ctx, cancel := context.WithCancel(r.ctx)
		f = &feed{ready: make(chan struct{}), cancel: cancel}
		r.feeds[key] = f
		go r.run(ctx, key, b, f)
	}
	f.touched = time.Now()
	r.mu.Unlock()
	select {
	case <-f.ready:
	case <-r.ctx.Done():
		return &base.Response{StatusCode: base.StatusServiceUnavailable}, nil, nil
	case <-time.After(9 * time.Second):
		return &base.Response{StatusCode: base.StatusServiceUnavailable}, nil, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.feeds[key] != f || f.stream == nil {
		return &base.Response{StatusCode: base.StatusServiceUnavailable}, nil, nil
	}
	if session != nil && r.readers[session] == nil {
		r.readers[session] = &rtspReader{feed: f}
		f.readers++
	}
	f.touched = time.Now()
	return &base.Response{StatusCode: base.StatusOK}, f.stream, nil
}
func (r *rtspBridge) OnDescribe(c *gortsplib.ServerHandlerOnDescribeCtx) (*base.Response, *gortsplib.ServerStream, error) {
	return r.lookup(c.Path, nil)
}
func (r *rtspBridge) OnSetup(c *gortsplib.ServerHandlerOnSetupCtx) (*base.Response, *gortsplib.ServerStream, error) {
	return r.lookup(c.Path, c.Session)
}
func (r *rtspBridge) OnPlay(*gortsplib.ServerHandlerOnPlayCtx) (*base.Response, error) {
	return &base.Response{StatusCode: base.StatusOK}, nil
}
func (r *rtspBridge) OnSessionClose(c *gortsplib.ServerHandlerOnSessionCloseCtx) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if reader := r.readers[c.Session]; reader != nil {
		reader.feed.readers--
		reader.feed.touched = time.Now()
		delete(r.readers, c.Session)
	}
}

func (r *rtspBridge) OnStreamWriteError(c *gortsplib.ServerHandlerOnStreamWriteErrorCtx) {
	var full liberrors.ErrServerWriteQueueFull
	if !errors.As(c.Error, &full) {
		log.Printf("VSS RTSP write: %v", c.Error)
		return
	}
	r.mu.Lock()
	reader := r.readers[c.Session]
	if reader == nil || reader.queueFailed {
		r.mu.Unlock()
		return
	}
	reader.queueFailed = true
	r.mu.Unlock()
	// At least one fragment was lost. End this reader so it can reconnect
	// and start decoding on a complete keyframe.
	log.Print("VSS RTSP write queue full; closing slow reader")
	c.Session.Close()
}

func (r *rtspBridge) expire() {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.ctx.Done():
			return
		case now := <-ticker.C:
			r.mu.Lock()
			for key, f := range r.feeds {
				if f.readers == 0 && now.Sub(f.touched) > 12*time.Second {
					delete(r.feeds, key)
					f.cancel()
				}
			}
			r.mu.Unlock()
		}
	}
}
