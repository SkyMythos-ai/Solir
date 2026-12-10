package bus

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

// FrameKind identifies the Clef binary wire frame type: [u8 kind][u32 big-endian len][payload].
type FrameKind uint8

const (
	FrameKindHeartbeat    FrameKind = 0x05
	FrameKindRPCReq       FrameKind = 0x10
	FrameKindRPCRes       FrameKind = 0x11
	FrameKindSyncHello    FrameKind = 0x20
	FrameKindSyncDelta    FrameKind = 0x21
	FrameKindSyncSnapshot FrameKind = 0x22
	FrameKindBlobChunk    FrameKind = 0x30
	FrameKindPTYChunk     FrameKind = 0x31

	// Legacy internal aliases mapped cleanly onto Clef SyncDelta.
	FrameKindEvent      = FrameKindSyncDelta
	FrameKindTokenDelta = FrameKindSyncDelta
	FrameKindApproval   = FrameKindSyncDelta

	// MaxFrameBytes bounds single wire frame allocation to prevent OOM DoS.
	MaxFrameBytes = 16 * 1024 * 1024
)

// EncodeFrame writes a Clef binary frame: [u8 kind][u32 big-endian len][payload].
func EncodeFrame(w io.Writer, kind FrameKind, payload []byte) error {
	if len(payload) > MaxFrameBytes {
		return fmt.Errorf("frame payload %d exceeds max %d bytes", len(payload), MaxFrameBytes)
	}
	u32Len, err := safeUint32(len(payload))
	if err != nil {
		return err
	}
	var header [5]byte
	header[0] = byte(kind)
	binary.BigEndian.PutUint32(header[1:5], u32Len)
	if _, err := w.Write(header[:]); err != nil {
		return err
	}
	if len(payload) == 0 {
		return nil
	}
	_, err = w.Write(payload)
	return err
}

// DecodeFrame reads one Clef binary frame: [u8 kind][u32 big-endian len][payload].
// Frames larger than 32 KiB are read incrementally via LimitReader to prevent
// upfront multi-megabyte allocation from spoofed headers on truncated streams.
func DecodeFrame(r io.Reader) (FrameKind, []byte, error) {
	var header [5]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return 0, nil, err
	}
	kind := FrameKind(header[0])
	length := binary.BigEndian.Uint32(header[1:5])
	if length > MaxFrameBytes {
		return 0, nil, errors.New("frame exceeds MaxFrameBytes")
	}
	if length == 0 {
		return kind, nil, nil
	}
	const fastAllocLimit = 32 * 1024
	if length <= fastAllocLimit {
		payload := make([]byte, length)
		if _, err := io.ReadFull(r, payload); err != nil {
			return 0, nil, err
		}
		return kind, payload, nil
	}
	payload, err := io.ReadAll(io.LimitReader(r, int64(length)))
	if err != nil {
		return 0, nil, err
	}
	if uint64(len(payload)) != uint64(length) {
		return 0, nil, io.ErrUnexpectedEOF
	}
	return kind, payload, nil
}

// EncodeBinaryChunk encodes a zero-JSON binary chunk: [u16 idLen][idUtf8][rawBytes].
func EncodeBinaryChunk(id string, raw []byte) ([]byte, error) {
	idBytes := []byte(id)
	u16Len, err := safeUint16(len(idBytes))
	if err != nil {
		return nil, errors.New("binary chunk id exceeds 65535 bytes")
	}
	out := make([]byte, 2+len(idBytes)+len(raw))
	binary.BigEndian.PutUint16(out[0:2], u16Len)
	copy(out[2:2+len(idBytes)], idBytes)
	copy(out[2+len(idBytes):], raw)
	return out, nil
}

func safeUint32(n int) (uint32, error) {
	if n < 0 || int64(n) > int64(MaxFrameBytes) {
		return 0, fmt.Errorf("length %d out of uint32 frame range", n)
	}
	return uint32(n), nil
}

func safeUint16(n int) (uint16, error) {
	if n < 0 || n > 0xffff {
		return 0, fmt.Errorf("length %d out of uint16 range", n)
	}
	return uint16(n), nil
}

// DecodeBinaryChunk decodes a zero-JSON binary chunk: [u16 idLen][idUtf8][rawBytes].
func DecodeBinaryChunk(payload []byte) (string, []byte, error) {
	if len(payload) < 2 {
		return "", nil, errors.New("binary chunk truncated before id length")
	}
	idLen := int(binary.BigEndian.Uint16(payload[0:2]))
	if len(payload) < 2+idLen {
		return "", nil, errors.New("binary chunk truncated inside id")
	}
	id := string(payload[2 : 2+idLen])
	data := make([]byte, len(payload)-(2+idLen))
	copy(data, payload[2+idLen:])
	return id, data, nil
}

// BusEvent represents a causal event published on the Clef real-time event bus.
type BusEvent struct {
	Epoch     int64           `json:"epoch"`
	Seq       int64           `json:"seq"`
	Topic     int32           `json:"topic,omitempty"`
	DeltaOp   int32           `json:"deltaOp,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
	RunID     string          `json:"runId,omitempty"`
	Kind      FrameKind       `json:"kind"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload,omitempty"`
	RawProto  []byte          `json:"-"`
	Timestamp time.Time       `json:"timestamp"`
}

// EventBus provides monotonic {epoch, seq} fan-out with bounded ring replay.
type EventBus struct {
	mu      sync.RWMutex
	epoch   int64
	seq     int64
	ringCap int
	ring    []BusEvent
	subs    map[chan BusEvent]struct{}
}

// NewEventBus creates a monotonic causal event bus with replay capacity.
func NewEventBus(ringCap int) *EventBus {
	if ringCap <= 0 {
		ringCap = 512
	}
	return &EventBus{
		epoch:   time.Now().UTC().Unix(),
		ringCap: ringCap,
		ring:    make([]BusEvent, 0, ringCap),
		subs:    make(map[chan BusEvent]struct{}),
	}
}

// PublicationEpoch returns the daemon boot publication epoch.
func (b *EventBus) PublicationEpoch() int64 {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.epoch
}

// LatestSeq returns the highest sequence number published so far.
func (b *EventBus) LatestSeq() int64 {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.seq
}

// Publish assigns the next monotonic seq, records in ring buffer, and fans out non-blockingly.
func (b *EventBus) Publish(kind FrameKind, sessionID, runID, eventType string, payload any) BusEvent {
	raw, _ := json.Marshal(payload)
	return b.appendAndFanout(BusEvent{
		SessionID: sessionID,
		RunID:     runID,
		Kind:      kind,
		Type:      eventType,
		Payload:   raw,
	})
}

// PublishProtoSync publishes a Protobuf SyncDelta payload onto the causal bus.
func (b *EventBus) PublishProtoSync(topic, deltaOp int32, sessionID string, rawProto []byte) BusEvent {
	copied := make([]byte, len(rawProto))
	copy(copied, rawProto)
	return b.appendAndFanout(BusEvent{
		Topic:     topic,
		DeltaOp:   deltaOp,
		SessionID: sessionID,
		Kind:      FrameKindSyncDelta,
		Type:      "clef.sync.delta",
		RawProto:  copied,
	})
}

func (b *EventBus) appendAndFanout(ev BusEvent) BusEvent {
	b.mu.Lock()
	b.seq++
	ev.Epoch = b.epoch
	ev.Seq = b.seq
	ev.Timestamp = time.Now().UTC()
	if len(b.ring) >= b.ringCap {
		b.ring = append(b.ring[1:], ev)
	} else {
		b.ring = append(b.ring, ev)
	}
	for ch := range b.subs {
		select {
		case ch <- ev:
		default:
		}
	}
	b.mu.Unlock()
	return ev
}

// ReplaySince returns buffered events strictly after lastSeq (optionally filtered by sessionID).
func (b *EventBus) ReplaySince(lastSeq int64, sessionID string) []BusEvent {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := make([]BusEvent, 0)
	for _, ev := range b.ring {
		if ev.Seq <= lastSeq {
			continue
		}
		if sessionID != "" && ev.SessionID != sessionID {
			continue
		}
		out = append(out, ev)
	}
	return out
}

// ReplayTopicSince checks whether lastSeq is within ring history and returns missing topic deltas.
func (b *EventBus) ReplayTopicSince(topic int32, clientEpoch, lastSeq int64) ([]BusEvent, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if clientEpoch != b.epoch {
		return nil, false
	}
	if len(b.ring) > 0 && lastSeq < b.ring[0].Seq-1 {
		return nil, false
	}
	out := make([]BusEvent, 0)
	for _, ev := range b.ring {
		if ev.Seq <= lastSeq {
			continue
		}
		if topic != 0 && ev.Topic != topic {
			continue
		}
		out = append(out, ev)
	}
	return out, true
}

// Subscribe registers a live consumer channel and returns an unsubscribe function.
func (b *EventBus) Subscribe() (<-chan BusEvent, func()) {
	ch := make(chan BusEvent, 128)
	b.mu.Lock()
	b.subs[ch] = struct{}{}
	b.mu.Unlock()
	return ch, func() {
		b.mu.Lock()
		delete(b.subs, ch)
		b.mu.Unlock()
	}
}
