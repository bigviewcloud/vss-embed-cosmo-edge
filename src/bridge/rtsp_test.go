package main

import (
	"bytes"
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/bluenviron/gortsplib/v4"
	"github.com/bluenviron/gortsplib/v4/pkg/base"
	"github.com/bluenviron/gortsplib/v4/pkg/description"
	"github.com/bluenviron/gortsplib/v4/pkg/format"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h265"
	"github.com/pion/rtp"
)

// Stall only the interleaved RTP writer while the entire keyframe is enqueued.
// The RTSP handshake and the client remain on a real TCP connection.
type pausedRTPConn struct {
	net.Conn
	resume <-chan struct{}
}

func (c *pausedRTPConn) Write(p []byte) (int, error) {
	if len(p) > 0 && p[0] == '$' {
		<-c.resume
	}
	return c.Conn.Write(p)
}

type pausedRTPListener struct {
	net.Listener
	resume <-chan struct{}
}

func (l pausedRTPListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &pausedRTPConn{Conn: c, resume: l.resume}, nil
}

func TestRTSPForwardsLargeKeyframe(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	resume := make(chan struct{})
	resumeWriter := sync.OnceFunc(func() { close(resume) })
	const path = "/vss/test/source/camera/1"
	bridge := newRTSPBridge(context.Background(), map[string]*site{"test": {}}, listener.Addr().String())
	bridge.server.Listen = func(_, _ string) (net.Listener, error) {
		return pausedRTPListener{Listener: listener, resume: resume}, nil
	}
	codec := &format.H265{PayloadTyp: 96}
	media := &description.Media{Type: description.MediaTypeVideo, Formats: []format.Format{codec}}
	stream := &gortsplib.ServerStream{Server: bridge.server, Desc: &description.Session{Medias: []*description.Media{media}}}
	ready := make(chan struct{})
	close(ready)
	bridge.feeds[path[1:]] = &feed{ready: ready, stream: stream}
	if err := bridge.server.Start(); err != nil {
		t.Fatal(err)
	}
	defer bridge.server.Close()
	if err := stream.Initialize(); err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	url, err := base.ParseURL("rtsp://" + listener.Addr().String() + path)
	if err != nil {
		t.Fatal(err)
	}
	tcp := gortsplib.TransportTCP
	client := &gortsplib.Client{Transport: &tcp}
	if err := client.Start(url.Scheme, url.Host); err != nil {
		t.Fatal(err)
	}
	defer func() {
		resumeWriter()
		client.Close()
	}()
	session, _, err := client.Describe(url)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.SetupAll(session.BaseURL, session.Medias); err != nil {
		t.Fatal(err)
	}
	remoteMedia := session.Medias[0]
	remoteCodec := remoteMedia.Formats[0].(*format.H265)
	decoder, err := remoteCodec.CreateDecoder()
	if err != nil {
		t.Fatal(err)
	}
	received := make(chan [][]byte, 1)
	client.OnPacketRTP(remoteMedia, remoteCodec, func(packet *rtp.Packet) {
		if au, err := decoder.Decode(packet); err == nil {
			received <- au
		}
	})
	if _, err := client.Play(nil); err != nil {
		t.Fatal(err)
	}
	nalu := bytes.Repeat([]byte{0x55}, h265.MaxAccessUnitSize-4)
	nalu[0], nalu[1] = 19<<1, 1 // IDR_W_RADL, temporal ID plus one
	enc, err := packetizer(codec)
	if err != nil {
		t.Fatal(err)
	}
	packets, err := enc.Encode([][]byte{nalu})
	if err != nil {
		t.Fatal(err)
	}
	for _, packet := range packets {
		if err := stream.WritePacketRTP(media, packet); err != nil {
			t.Fatal(err)
		}
	}
	resumeWriter()
	select {
	case au := <-received:
		if len(au) != 1 || !bytes.Equal(au[0], nalu) {
			t.Fatal("keyframe changed across the RTSP bridge")
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("RTSP reader did not receive the complete %d-packet keyframe", len(packets))
	}
}
