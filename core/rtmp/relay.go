package rtmp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/datarhei/joy4/av"
	"github.com/datarhei/joy4/format/flv/flvio"
	joyrtmp "github.com/datarhei/joy4/format/rtmp"
)

const relaySubscriberBuffer = 1024

// RelayStatus contains operational state for one configured destination.
// It deliberately excludes destination URLs and stream keys.
type RelayStatus struct {
	ID          string    `json:"id"`
	Source      string    `json:"source"`
	State       string    `json:"state"`
	BytesSent   uint64    `json:"bytes_sent"`
	BitrateBPS  uint64    `json:"bitrate_bps"`
	LastError   string    `json:"last_error,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// RelayController is implemented by the RTMP server and consumed by the API.
type RelayController interface {
	StartRelay(id, sourcePath, targetURL string, multitrack bool, videoTrack uint32) error
	StopRelay(id string) error
	RelayStatuses() []RelayStatus
}

type relayPermanentError struct { err error }

func (e relayPermanentError) Error() string { return e.err.Error() }
func (e relayPermanentError) Unwrap() error { return e.err }

type relayEntry struct {
	mu     sync.RWMutex
	cancel context.CancelFunc
	done   chan struct{}
	status RelayStatus
}

func (r *relayEntry) update(fn func(*RelayStatus)) {
	r.mu.Lock()
	fn(&r.status)
	r.status.UpdatedAt = time.Now().UTC()
	r.mu.Unlock()
}

func (r *relayEntry) snapshot() RelayStatus {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.status
}

type relayTrackDemuxer struct {
	streams     []av.CodecData
	selected    []av.CodecData
	indexMap    map[int8]int8
	videoSource map[int8]bool
	primaryVideo int8
	multitrack  bool
}

func selectRelayTracks(streams []av.CodecData, multitrack bool, videoTrack uint32) (*relayTrackDemuxer, error) {
	d := &relayTrackDemuxer{
		streams: streams,
		indexMap: make(map[int8]int8),
		videoSource: make(map[int8]bool),
		primaryVideo: -1,
		multitrack: multitrack,
	}
	selectedIndexes := make([]int, 0, len(streams))
	if multitrack {
		for i, stream := range streams {
			selectedIndexes = append(selectedIndexes, i)
			if stream.Type().IsVideo() {
				d.videoSource[int8(i)] = true
				if d.primaryVideo < 0 {
					d.primaryVideo = int8(i)
				}
			}
		}
	} else {
		videoIndexes := make([]int, 0)
		firstAudio := -1
		for i, stream := range streams {
			if stream.Type().IsVideo() {
				videoIndexes = append(videoIndexes, i)
			} else if stream.Type().IsAudio() && firstAudio < 0 {
				firstAudio = i
			}
		}
		if len(videoIndexes) == 0 {
			return nil, errors.New("source has no video track")
		}
		if videoTrack >= uint32(len(videoIndexes)) {
			return nil, fmt.Errorf("video track %d does not exist (source has %d video tracks)", videoTrack, len(videoIndexes))
		}
		videoIndex := videoIndexes[videoTrack]
		selectedIndexes = append(selectedIndexes, videoIndex)
		d.videoSource[int8(videoIndex)] = true
		d.primaryVideo = int8(videoIndex)
		if firstAudio >= 0 {
			selectedIndexes = append(selectedIndexes, firstAudio)
		}
	}
	for _, sourceIndex := range selectedIndexes {
		d.indexMap[int8(sourceIndex)] = int8(len(d.selected))
		d.selected = append(d.selected, streams[sourceIndex])
	}
	return d, nil
}

func (d *relayTrackDemuxer) mapPacket(pkt av.Packet) (av.Packet, bool) {
	mapped, ok := d.indexMap[pkt.Idx]
	if !ok {
		return pkt, false
	}
	pkt.Idx = mapped
	return pkt, true
}

func (s *server) getChannel(path string) *channel {
	s.lock.RLock()
	defer s.lock.RUnlock()
	return s.channels[path]
}

// StartRelay starts a packet-preserving RTMP/RTMPS relay for an active source.
func (s *server) StartRelay(id, sourcePath, targetURL string, multitrack bool, videoTrack uint32) error {
	if id == "" || sourcePath == "" {
		return errors.New("relay id and source path are required")
	}
	parsed, err := url.Parse(targetURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "rtmp" && parsed.Scheme != "rtmps") || parsed.User != nil {
		return errors.New("target must be a valid RTMP or RTMPS URL without embedded credentials")
	}
	source := s.getChannel(sourcePath)
	if source == nil {
		return fmt.Errorf("source stream %q is not currently publishing", sourcePath)
	}
	if _, err := selectRelayTracks(source.streams, multitrack, videoTrack); err != nil {
		return err
	}

	s.relayMu.Lock()
	defer s.relayMu.Unlock()
	if existing := s.relays[id]; existing != nil {
		state := existing.snapshot().State
		if state != "stopped" && state != "error" {
			return fmt.Errorf("relay %q is already %s", id, state)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	entry := &relayEntry{
		cancel: cancel,
		done: make(chan struct{}),
		status: RelayStatus{ID: id, Source: sourcePath, State: "connecting", UpdatedAt: time.Now().UTC()},
	}
	if s.relays == nil {
		s.relays = make(map[string]*relayEntry)
	}
	s.relays[id] = entry
	go s.runRelay(ctx, entry, targetURL, multitrack, videoTrack)
	return nil
}

// StopRelay stops one relay. Its last status remains queryable.
func (s *server) StopRelay(id string) error {
	s.relayMu.RLock()
	entry := s.relays[id]
	s.relayMu.RUnlock()
	if entry == nil {
		return fmt.Errorf("relay %q not found", id)
	}
	entry.cancel()
	select {
	case <-entry.done:
	case <-time.After(15 * time.Second):
		return fmt.Errorf("timed out stopping relay %q", id)
	}
	return nil
}

// RelayStatuses returns a stable snapshot without credentials.
func (s *server) RelayStatuses() []RelayStatus {
	s.relayMu.RLock()
	entries := make([]*relayEntry, 0, len(s.relays))
	for _, entry := range s.relays {
		entries = append(entries, entry)
	}
	s.relayMu.RUnlock()
	statuses := make([]RelayStatus, 0, len(entries))
	for _, entry := range entries {
		statuses = append(statuses, entry.snapshot())
	}
	return statuses
}

func (s *server) stopRelays() {
	s.relayMu.RLock()
	entries := make([]*relayEntry, 0, len(s.relays))
	for _, entry := range s.relays {
		entries = append(entries, entry)
	}
	s.relayMu.RUnlock()
	for _, entry := range entries {
		entry.cancel()
	}
	deadline := time.NewTimer(15 * time.Second)
	defer deadline.Stop()
	for _, entry := range entries {
		select {
		case <-entry.done:
		case <-deadline.C:
			return
		}
	}
}

func (s *server) runRelay(ctx context.Context, entry *relayEntry, targetURL string, multitrack bool, videoTrack uint32) {
	defer close(entry.done)
	backoff := time.Second
	for {
		if ctx.Err() != nil {
			entry.update(func(status *RelayStatus) { status.State = "stopped" })
			return
		}
		source := s.getChannel(entry.snapshot().Source)
		if source == nil {
			entry.update(func(status *RelayStatus) { status.State = "reconnecting"; status.LastError = "waiting for source stream" })
			if !waitRelay(ctx, backoff) {
				entry.update(func(status *RelayStatus) { status.State = "stopped" })
				return
			}
			continue
		}
		err := s.relayOnce(ctx, entry, source, targetURL, multitrack, videoTrack)
		if entry.snapshot().State == "live" {
			backoff = time.Second
		}
		if ctx.Err() != nil {
			entry.update(func(status *RelayStatus) { status.State = "stopped" })
			return
		}
		var permanent relayPermanentError
		if errors.As(err, &permanent) {
			entry.update(func(status *RelayStatus) { status.State = "error"; status.LastError = safeRelayError(permanent, targetURL) })
			return
		}
		if err != nil && !errors.Is(err, io.EOF) {
			entry.update(func(status *RelayStatus) { status.State = "reconnecting"; status.LastError = safeRelayError(err, targetURL) })
		} else {
			entry.update(func(status *RelayStatus) { status.State = "reconnecting"; status.LastError = "source stream ended; waiting to reconnect" })
		}
		if !waitRelay(ctx, backoff) {
			entry.update(func(status *RelayStatus) { status.State = "stopped" })
			return
		}
		if backoff < 15*time.Second {
			backoff *= 2
		}
	}
}

func waitRelay(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (s *server) relayOnce(ctx context.Context, entry *relayEntry, source *channel, targetURL string, multitrack bool, videoTrack uint32) error {
	streams := append([]av.CodecData(nil), source.streams...)
	demuxer, err := selectRelayTracks(streams, multitrack, videoTrack)
	if err != nil {
		return relayPermanentError{err: err}
	}
	conn, err := joyrtmp.DialTimeout(targetURL, 5*time.Second, joyrtmp.DialOptions{SetupTimeout: 10 * time.Second})
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.Prepare(); err != nil {
		return err
	}
	_ = conn.SetWriteIdleTimeout(10 * time.Second)
	conn.SetMultitrack(multitrack)
	conn.SetMetaData(copyAMFMap(source.metadata))
	if err := conn.WriteHeader(demuxer.selected); err != nil {
		return relayPermanentError{err: err}
	}
	packets, err := source.addRelaySubscriber(entry.snapshot().ID)
	if err != nil {
		return err
	}
	defer source.removeRelaySubscriber(entry.snapshot().ID)

	startedVideo := make(map[int8]bool)
	primaryStarted := false
	var baseTime int64
	baseSet := false
	lastBytes := uint64(0)
	lastSample := time.Now()
	var colorInfoVersion uint64

	for {
		select {
		case <-ctx.Done():
			_ = conn.WriteTrailer()
			return ctx.Err()
		case pkt, ok := <-packets:
			if !ok {
				return io.EOF
			}
			sourceIndex := pkt.Idx
			if _, selected := demuxer.indexMap[sourceIndex]; !selected {
				continue
			}
			isVideo := demuxer.videoSource[sourceIndex]
			if isVideo && !startedVideo[sourceIndex] {
				if !pkt.IsKeyFrame {
					continue
				}
				startedVideo[sourceIndex] = true
			}
			if !primaryStarted {
				if sourceIndex != demuxer.primaryVideo || !isVideo || !pkt.IsKeyFrame {
					continue
				}
				primaryStarted = true
			}
			if !baseSet {
				baseTime = pkt.Time
				baseSet = true
			}
			pkt, _ = demuxer.mapPacket(pkt)
			pkt.Time -= baseTime
			colorInfo, version := source.getColorInfo()
			if version != 0 && version != colorInfoVersion {
				conn.SetColorInfo(colorInfo)
				colorInfoVersion = version
			}
			if err := conn.WritePacket(pkt); err != nil {
				return err
			}
			now := time.Now()
			bytesSent := conn.TxBytes()
			entry.update(func(status *RelayStatus) {
				status.State = "live"
				status.BytesSent = bytesSent
				status.LastError = ""
			})
			if now.Sub(lastSample) >= time.Second {
				delta := bytesSent - lastBytes
				entry.update(func(status *RelayStatus) {
					status.State = "live"
					status.BytesSent = bytesSent
					status.BitrateBPS = uint64(float64(delta) * 8 / now.Sub(lastSample).Seconds())
					status.LastError = ""
				})
				lastBytes, lastSample = bytesSent, now
			}
		}
	}
}

func copyAMFMap(source flvio.AMFMap) flvio.AMFMap {
	if source == nil {
		return nil
	}
	result := make(flvio.AMFMap, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}


func (ch *channel) addRelaySubscriber(id string) (<-chan av.Packet, error) {
	ch.lock.Lock()
	defer ch.lock.Unlock()
	if ch.closed {
		return nil, errors.New("source stream has already closed")
	}
	if ch.relaySubscribers == nil {
		ch.relaySubscribers = make(map[string]chan av.Packet)
	}
	if _, exists := ch.relaySubscribers[id]; exists {
		return nil, fmt.Errorf("relay subscriber %q already exists", id)
	}
	packets := make(chan av.Packet, relaySubscriberBuffer)
	ch.relaySubscribers[id] = packets
	return packets, nil
}

func (ch *channel) removeRelaySubscriber(id string) {
	ch.lock.Lock()
	defer ch.lock.Unlock()
	if packets, exists := ch.relaySubscribers[id]; exists {
		delete(ch.relaySubscribers, id)
		close(packets)
	}
}

// broadcastRelayPacket never blocks the ingest path. A slow destination is
// detached and its relay worker reconnects from a fresh keyframe.
func (ch *channel) broadcastRelayPacket(pkt av.Packet) {
	ch.lock.Lock()
	defer ch.lock.Unlock()
	if len(ch.relaySubscribers) == 0 {
		return
	}
	packet := pkt
	packet.Data = append([]byte(nil), pkt.Data...)
	for id, packets := range ch.relaySubscribers {
		select {
		case packets <- packet:
		default:
			delete(ch.relaySubscribers, id)
			close(packets)
		}
	}
}

func (ch *channel) getColorInfo() (flvio.AMFMap, uint64) {
	ch.lock.RLock()
	defer ch.lock.RUnlock()
	return copyAMFMap(ch.colorInfo), ch.colorInfoVersion
}

func safeRelayError(err error, targetURL string) string {
	message := err.Error()
	parsed, parseErr := url.Parse(targetURL)
	if parseErr != nil {
		return message
	}
	escapedPath := parsed.EscapedPath()
	if escapedPath != "" {
		message = strings.ReplaceAll(message, escapedPath, "/[redacted]")
	}
	if parsed.Path != "" {
		message = strings.ReplaceAll(message, parsed.Path, "/[redacted]")
		key := path.Base(parsed.Path)
		if key != "." && key != "/" {
			message = strings.ReplaceAll(message, key, "[redacted]")
		}
	}
	return message
}
