package proto

const (
	Version     = 1 // bump on any wire-format or maze-gen changes
	MaxPlayers  = 5
	MaxNameLen  = 16 // bytes
	MaxRoomLen  = 24 // bytes
	MaxInputs   = 16 // commands per Input packet
	DefaultPort = 8080
)

type MsgType uint8

const (
	// Client -> Server
	MsgJoin  MsgType = 1
	MsgInput MsgType = 2
	// Server -> Client
	MsgJoinOK       MsgType = 10
	MsgJoinFail     MsgType = 11
	MsgPlayerJoined MsgType = 12
	MsgPlayerLeft   MsgType = 13
	MsgSnapshot     MsgType = 20
)

type FailReason uint8

const (
	FailBadVersion FailReason = 1
	FailRoomFull   FailReason = 2
	FailBadRequest FailReason = 3
)

// Message is implemented by evert packet type below.
type Message interface {
	Type() MsgType
	encode(w *writer)
}

// Encode serializes m, including the leading type byte.
func Encode(m Message) []byte {
	w := &writer{b: make([]byte, 0, 64)}
	w.u8(uint8(m.Type()))
	m.encode(w)
	return w.b
}

// Decode parses one packet. It is strict: unknown types, truncation, trailing
// bytes, bad enums, non-finite floats and invalid UTF-8 are all errors, so a
// successful Decode always round-trips byte-for-byte through Encode.
func Decode(b []byte) (Message, error) {
	r := &reader{b: b}
	t := MsgType(r.u8())
	if r.err != nil {
		return nil, r.err
	}
	var m Message
	switch t {
	case MsgJoin:
		m = decodeJoin(r)
	case MsgInput:
		m = decodeInput(r)
	case MsgJoinOK:
		m = decodeJoinOK(r)
	case MsgJoinFail:
		m = decodeJoinFail(r)
	case MsgPlayerJoined:
		m = PlayerJoined{Player: decodePlayerInfo(r)}
	case MsgPlayerLeft:
		m = PlayerLeft{ID: r.u8()}
	case MsgSnapshot:
		m = decodeSnapshot(r)
	default:
		return nil, ErrUnknownType
	}
	if r.err != nil {
		return nil, r.err
	}
	if len(r.b) != 0 {
		return nil, ErrTrailing
	}
	return m, nil
}

// ======================================================================
// Client -> Server
// ======================================================================

type Join struct {
	Version      uint16
	Name, Room   string
	HasSeed      bool
	Seed         uint32
	MazeW, MazeH uint8
}

func (Join) Type() MsgType { return MsgJoin }
func (m Join) encode(w *writer) {
	w.u16(m.Version)
	w.str(m.Name, MaxNameLen)
	w.str(m.Room, MaxRoomLen)
	w.bool(m.HasSeed)
	w.u32(m.Seed)
	w.u8(m.MazeW)
	w.u8(m.MazeH)
}
func decodeJoin(r *reader) Join {
	return Join{
		Version: r.u16(),
		Name:    r.str(MaxNameLen),
		Room:    r.str(MaxRoomLen),
		HasSeed: r.bool(),
		Seed:    r.u32(),
		MazeW:   r.u8(),
		MazeH:   r.u8(),
	}
}

// InputCmd is one tick's worth of player input.
// Wire: u32 seq | i8 moveX | i8 moveY | f32 aim   (10 bytes)
type InputCmd struct {
	Seq          uint32
	MoveX, MoveY int8 // each -1, 0 or 1
	Aim          float32
}

// Input: u8 count (1..MaxInputs) | count * InputCmd.
// Clients resend the last few commands every packet (redundancy) so a lost or
// late packet doesn't drop input; the server discards seqs it already has.
type Input struct{ Cmds []InputCmd }

func (Input) Type() MsgType { return MsgInput }
func (m Input) encode(w *writer) {
	w.u8(uint8(len(m.Cmds)))
	for _, c := range m.Cmds {
		w.u32(c.Seq)
		w.i8(c.MoveX)
		w.i8(c.MoveY)
		w.f32(c.Aim)
	}
}
func decodeInput(r *reader) Input {
	n := int(r.u8())
	if n < 1 || n > MaxInputs {
		r.fail(ErrBadCount)
		return Input{}
	}
	cmds := make([]InputCmd, 0, n)
	for i := 0; i < n; i++ {
		c := InputCmd{Seq: r.u32(), MoveX: r.i8(), MoveY: r.i8(), Aim: r.f32()}
		if c.MoveX < -1 || c.MoveX > 1 || c.MoveY < -1 || c.MoveY > 1 {
			r.fail(ErrBadValue)
		}
		cmds = append(cmds, c)
	}
	return Input{Cmds: cmds}
}

// ======================================================================
// Server -> Client
// ======================================================================

// PlayerInfo: u8 id | str name | f32 x | f32 y
type PlayerInfo struct {
	ID   uint8
	Name string
	X, Y float32
}

func (p PlayerInfo) encode(w *writer) {
	w.u8(p.ID)
	w.str(p.Name, MaxNameLen)
	w.f32(p.X)
	w.f32(p.Y)
}
func decodePlayerInfo(r *reader) PlayerInfo {
	return PlayerInfo{ID: r.u8(), Name: r.str(MaxNameLen), X: r.f32(), Y: r.f32()}
}

// JoinOK: u8 yourID | str room | u32 seed | u8 mazeW | u8 mazeH | u32 mazeHash |
//
//	u8 tickRate | u8 n | n * PlayerInfo   (includes you, with your spawn)
type JoinOK struct {
	PlayerID     uint8
	Room         string
	Seed         uint32
	MazeW, MazeH uint8
	MazeHash     uint32
	TickRate     uint8
	Players      []PlayerInfo
}

func (JoinOK) Type() MsgType { return MsgJoinOK }
func (m JoinOK) encode(w *writer) {
	w.u8(m.PlayerID)
	w.str(m.Room, MaxRoomLen)
	w.u32(m.Seed)
	w.u8(m.MazeW)
	w.u8(m.MazeH)
	w.u32(m.MazeHash)
	w.u8(m.TickRate)
	w.u8(uint8(len(m.Players)))
	for _, p := range m.Players {
		p.encode(w)
	}
}
func decodeJoinOK(r *reader) JoinOK {
	m := JoinOK{
		PlayerID: r.u8(),
		Room:     r.str(MaxRoomLen),
		Seed:     r.u32(),
		MazeW:    r.u8(),
		MazeH:    r.u8(),
		MazeHash: r.u32(),
		TickRate: r.u8(),
	}
	n := int(r.u8())
	if n > MaxPlayers {
		r.fail(ErrBadCount)
		return m
	}
	for i := 0; i < n; i++ {
		m.Players = append(m.Players, decodePlayerInfo(r))
	}
	return m
}

// JoinFail: u8 reason
type JoinFail struct{ Reason FailReason }

func (JoinFail) Type() MsgType      { return MsgJoinFail }
func (m JoinFail) encode(w *writer) { w.u8(uint8(m.Reason)) }
func decodeJoinFail(r *reader) JoinFail {
	reason := FailReason(r.u8())
	if reason < FailBadVersion || reason > FailBadRequest {
		r.fail(ErrBadValue)
	}
	return JoinFail{Reason: reason}
}

// PlayerJoined: PlayerInfo
type PlayerJoined struct{ Player PlayerInfo }

func (PlayerJoined) Type() MsgType      { return MsgPlayerJoined }
func (m PlayerJoined) encode(w *writer) { m.Player.encode(w) }

// PlayerLeft: u8 id
type PlayerLeft struct{ ID uint8 }

func (PlayerLeft) Type() MsgType      { return MsgPlayerLeft }
func (m PlayerLeft) encode(w *writer) { w.u8(m.ID) }

// PlayerState: u8 id | f32 x | f32 y | f32 aim   (13 bytes)
type PlayerState struct {
	ID        uint8
	X, Y, Aim float32
}

// Snapshot: u32 tick | u32 ackedInput | u8 n | n * PlayerState
// ackedInput is the last input seq the server applied for *the recipient*, so
// each client gets its own copy; it drives client-side reconciliation.
type Snapshot struct {
	Tick       uint32
	AckedInput uint32
	Players    []PlayerState
}

func (Snapshot) Type() MsgType { return MsgSnapshot }
func (m Snapshot) encode(w *writer) {
	w.u32(m.Tick)
	w.u32(m.AckedInput)
	w.u8(uint8(len(m.Players)))
	for _, p := range m.Players {
		w.u8(p.ID)
		w.f32(p.X)
		w.f32(p.Y)
		w.f32(p.Aim)
	}
}
func decodeSnapshot(r *reader) Snapshot {
	m := Snapshot{Tick: r.u32(), AckedInput: r.u32()}
	n := int(r.u8())
	if n > MaxPlayers {
		r.fail(ErrBadCount)
		return m
	}
	for i := 0; i < n; i++ {
		m.Players = append(m.Players, PlayerState{ID: r.u8(), X: r.f32(), Y: r.f32(), Aim: r.f32()})
	}
	return m
}
