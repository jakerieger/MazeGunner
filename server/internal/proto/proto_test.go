package proto

import (
	"bytes"
	"encoding/hex"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
)

func samples() []Message {
	return []Message{
		Join{Version: Version, Name: "alice", Room: "r1", HasSeed: true, Seed: 3649609552, MazeW: 20, MazeH: 14},
		Join{Version: Version, Name: "bob"},
		Input{Cmds: []InputCmd{{Seq: 7, MoveX: 1, MoveY: -1, Aim: 1.5}, {Seq: 8, MoveX: 0, MoveY: 0, Aim: -3.14}}},
		JoinOK{PlayerID: 1, Room: "r1", Seed: 42, MazeW: 20, MazeH: 14, MazeHash: 0x79bbdb8a, TickRate: 60,
			Players: []PlayerInfo{{ID: 0, Name: "alice", X: 48, Y: 80.5}, {ID: 1, Name: "bob", X: 112, Y: 16}}},
		JoinFail{Reason: FailRoomFull},
		PlayerJoined{Player: PlayerInfo{ID: 2, Name: "héllo", X: 1, Y: 2}},
		PlayerLeft{ID: 3},
		Snapshot{Tick: 1000, AckedInput: 7, Players: []PlayerState{{ID: 0, X: 48, Y: 80.5, Aim: 0.25}, {ID: 4, X: 1, Y: 2, Aim: 3}}},
		Snapshot{Tick: 1},
	}
}

func TestRoundTrip(t *testing.T) {
	for _, m := range samples() {
		b := Encode(m)
		got, err := Decode(b)
		if err != nil {
			t.Fatalf("%T: %v", m, err)
		}
		if !reflect.DeepEqual(normalize(got), normalize(m)) {
			t.Fatalf("%T mismatch:\n got %#v\nwant %#v", m, got, m)
		}
		if !bytes.Equal(Encode(got), b) {
			t.Fatalf("%T not canonical", m)
		}
	}
}

// nil vs empty slices should not matter.
func normalize(m Message) Message {
	switch v := m.(type) {
	case JoinOK:
		if len(v.Players) == 0 {
			v.Players = nil
		}
		return v
	case Snapshot:
		if len(v.Players) == 0 {
			v.Players = nil
		}
		return v
	}
	return m
}

// Golden bytes, cross-checked against an independent Python encoder. The
// TypeScript codec must produce and accept exactly these, in this order.
var goldenHex = []string{
	"01010005616c69636502723101509f88d9140e",
	"01010003626f620000000000000000",
	"02020700000001ff0000c03f080000000000c3f548c0",
	"0a010272312a000000140e8adbbb793c020005616c696365000040420000a1420103626f620000e04200008041",
	"0b02",
	"0c020668c3a96c6c6f0000803f00000040",
	"0d03",
	"14e8030000070000000200000040420000a1420000803e040000803f0000004000004040",
	"14010000000000000000",
}

func TestGoldenBytes(t *testing.T) {
	ms := samples()
	if len(ms) != len(goldenHex) {
		t.Fatalf("%d samples but %d golden vectors", len(ms), len(goldenHex))
	}
	for i, m := range ms {
		want, _ := hex.DecodeString(goldenHex[i])
		if got := Encode(m); !bytes.Equal(got, want) {
			t.Errorf("sample %d %T:\n got %x\nwant %x", i, m, got, want)
		}
		if _, err := Decode(want); err != nil {
			t.Errorf("sample %d does not decode: %v", i, err)
		}
	}
}

func TestRejectsMalformed(t *testing.T) {
	ok := Encode(Join{Version: Version, Name: "alice", Room: "r1", HasSeed: true, Seed: 5, MazeW: 20, MazeH: 14})
	cases := map[string]struct {
		b    []byte
		want error
	}{
		"empty":              {nil, ErrTruncated},
		"unknown type":       {[]byte{99}, ErrUnknownType},
		"type zero":          {[]byte{0}, ErrUnknownType},
		"truncated":          {ok[:len(ok)-1], ErrTruncated},
		"trailing":           {append(append([]byte{}, ok...), 0), ErrTrailing},
		"string overruns":    {[]byte{byte(MsgJoin), 1, 0, 200, 'a'}, ErrBadString},
		"name too long":      {append([]byte{byte(MsgJoin), 1, 0, 17}, make([]byte, 40)...), ErrBadString},
		"invalid utf8":       {[]byte{byte(MsgJoin), 1, 0, 1, 0xFF, 0, 0, 0, 0, 0, 0, 0, 0, 0}, ErrBadString},
		"bool is 2":          {[]byte{byte(MsgJoin), 1, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0}, ErrBadValue},
		"input count 0":      {[]byte{byte(MsgInput), 0}, ErrBadCount},
		"input count 17":     {append([]byte{byte(MsgInput), 17}, make([]byte, 170)...), ErrBadCount},
		"move out of range":  {append([]byte{byte(MsgInput), 1, 1, 0, 0, 0, 2, 0}, 0, 0, 0, 0), ErrBadValue},
		"snapshot 6 players": {append([]byte{byte(MsgSnapshot), 0, 0, 0, 0, 0, 0, 0, 0, 6}, make([]byte, 78)...), ErrBadCount},
		"join fail 0":        {[]byte{byte(MsgJoinFail), 0}, ErrBadValue},
		"join fail 9":        {[]byte{byte(MsgJoinFail), 9}, ErrBadValue},
	}
	for name, c := range cases {
		if _, err := Decode(c.b); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
}

func TestRejectsNonFiniteFloats(t *testing.T) {
	for _, bad := range []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		b := Encode(Input{Cmds: []InputCmd{{Seq: 1, Aim: bad}}})
		if _, err := Decode(b); !errors.Is(err, ErrBadFloat) {
			t.Errorf("aim=%v: got %v", bad, err)
		}
	}
}

func TestEncodeTruncatesOnRuneBoundary(t *testing.T) {
	// 17 two-byte runes = 34 bytes; limit 16 bytes -> 8 runes, still valid.
	name := strings.Repeat("é", 17)
	b := Encode(joinedWithName(name))
	if _, err := Decode(b); err != nil {
		t.Fatalf("truncated name should still decode: %v", err)
	}
}

// helper: a PlayerJoined carrying an over-long name.
func joinedWithName(name string) Message {
	return PlayerJoined{Player: PlayerInfo{ID: 1, Name: name}}
}

func FuzzDecode(f *testing.F) {
	for _, m := range samples() {
		f.Add(Encode(m))
	}
	f.Add([]byte{})
	f.Add([]byte{0xFF, 0xFF, 0xFF})
	f.Fuzz(func(t *testing.T, data []byte) {
		m, err := Decode(data) // must never panic
		if err != nil {
			return
		}
		// Anything that decodes must re-encode to the identical bytes.
		if !bytes.Equal(Encode(m), data) {
			t.Fatalf("non-canonical: %x -> %#v -> %x", data, m, Encode(m))
		}
	})
}
