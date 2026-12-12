package rtmp

import (
	"errors"
	"strings"
	"testing"

	"github.com/datarhei/joy4/av"
)

type relayTestCodec struct {
	codec av.CodecType
}

func (c relayTestCodec) Type() av.CodecType { return c.codec }

func TestSelectRelayTracksMultitrackKeepsAllStreams(t *testing.T) {
	streams := []av.CodecData{
		relayTestCodec{codec: av.H264},
		relayTestCodec{codec: av.AAC},
		relayTestCodec{codec: av.H264},
		relayTestCodec{codec: av.AAC},
	}
	selected, err := selectRelayTracks(streams, true, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(selected.selected) != len(streams) {
		t.Fatalf("selected %d streams, want %d", len(selected.selected), len(streams))
	}
	for i := range streams {
		if selected.indexMap[int8(i)] != int8(i) {
			t.Errorf("source stream %d mapped to %d", i, selected.indexMap[int8(i)])
		}
	}
	if selected.primaryVideo != 0 {
		t.Fatalf("primary video index = %d, want 0", selected.primaryVideo)
	}
}

func TestSelectRelayTracksSingleVideoAndDefaultAudio(t *testing.T) {
	streams := []av.CodecData{
		relayTestCodec{codec: av.H264},
		relayTestCodec{codec: av.AAC},
		relayTestCodec{codec: av.H264},
		relayTestCodec{codec: av.AAC},
	}
	selected, err := selectRelayTracks(streams, false, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(selected.selected) != 2 {
		t.Fatalf("selected %d streams, want video + audio", len(selected.selected))
	}
	if selected.indexMap[2] != 0 || selected.indexMap[1] != 1 {
		t.Fatalf("unexpected stream mapping: %#v", selected.indexMap)
	}
	if _, ok := selected.indexMap[0]; ok {
		t.Fatal("default video should not be selected when video track 1 was requested")
	}
	if _, ok := selected.indexMap[3]; ok {
		t.Fatal("additional audio track should not be selected in single-track mode")
	}
}

func TestSelectRelayTracksRejectsMissingVideoTrack(t *testing.T) {
	streams := []av.CodecData{
		relayTestCodec{codec: av.H264},
		relayTestCodec{codec: av.AAC},
	}
	if _, err := selectRelayTracks(streams, false, 1); err == nil {
		t.Fatal("expected an error for a missing video track")
	}
}

func TestRelayPacketFanoutDetachesSlowSubscriber(t *testing.T) {
	ch := &channel{relaySubscribers: make(map[string]chan av.Packet)}
	slow := make(chan av.Packet, 1)
	ch.relaySubscribers["slow"] = slow

	ch.broadcastRelayPacket(av.Packet{Idx: 0, Data: []byte{1}})
	ch.broadcastRelayPacket(av.Packet{Idx: 0, Data: []byte{2}})

	if _, ok := ch.relaySubscribers["slow"]; ok {
		t.Fatal("slow subscriber should be detached when its bounded buffer is full")
	}
	if _, ok := <-slow; !ok {
		t.Fatal("queued packet should remain readable before the subscriber channel closes")
	}
	if _, ok := <-slow; ok {
		t.Fatal("slow subscriber channel should be closed")
	}
}

func TestSafeRelayErrorRedactsStreamKey(t *testing.T) {
	err := errors.New("publish failed for /live/private-stream-key")
	got := safeRelayError(err, "rtmps://ingest.example.test/live/private-stream-key")
	if strings.Contains(got, "private-stream-key") {
		t.Fatalf("relay error leaked stream key: %q", got)
	}
}
