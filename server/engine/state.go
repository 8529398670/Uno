package engine

import (
	fnv "hash/fnv"
	rand "math/rand/v2"
	strconv "strconv"
)

// Phases: what the game waits for.
const (
	// PhaseColor waits for Turn to name a color for the wild turned up at the
	// start of a round.
	PhaseColor     = "color"
	// PhasePlay waits for Turn to play or draw.
	PhasePlay      = "play"
	// PhaseDrawn waits for Turn to play the card just drawn, or keep it.
	PhaseDrawn     = "drawn"
	// PhaseAnswer waits for Turn to answer the draw cards aimed at them:
	// take them, challenge a +4, or stack another.
	PhaseAnswer    = "answer"
	// PhaseRoundOver waits for someone to deal the next round.
	PhaseRoundOver = "round_over"
	PhaseFinished  = "finished"

	MinPlayers = 2
	MaxPlayers = 10
	// LogKeep is how many log entries the state itself carries.
	LogKeep    = 80
	// NoSeat is a seat field that names nobody.
	NoSeat     = -1
)

// SeatInfo is a player at the start of a game.
type SeatInfo struct {
	UserID uint64
	Name   string
	Color  int
	Bot    bool
	Level  string
}

// Player is one seat.
type Player struct {
	UserID uint64   `json:"user_id"`
	Name   string   `json:"name"`
	Color  int      `json:"color"`
	Bot    bool     `json:"bot,omitempty"`
	// Auto is a person's seat the computer plays until they turn it off.
	Auto   bool     `json:"auto,omitempty"`
	Level  string   `json:"level,omitempty"`
	Hand   []string `json:"hand"`
	Score  int      `json:"score"`
	// Called is whether they have said UNO for the one card they hold.
	Called bool     `json:"called,omitempty"`
}

// LogEntry is one line of what happened. Seat is who did it, or NoSeat.
// Private is shown only to the seats in Only.
type LogEntry struct {
	N       int            `json:"n"`
	Seat    int            `json:"seat"`
	Kind    string         `json:"kind"`
	Args    map[string]any `json:"args,omitempty"`
	Private map[string]any `json:"private,omitempty"`
	Only    []int          `json:"only,omitempty"`
	// V is the state version this entry's move produced: the history
	// snapshot to show for it (see models/history.go).
	V       int            `json:"v"`
}

// State is a whole game.
type State struct {
	Options     Options    `json:"options"`
	Players     []Player   `json:"players"`
	// Deck is drawn from its end; the last of Discard is the card on top.
	Deck        []string   `json:"deck"`
	Discard     []string   `json:"discard"`
	// Color is the color to follow: the top card's, or the one named for it.
	Color       string     `json:"color"`
	Phase       string     `json:"phase"`
	Turn        int        `json:"turn"`
	// Dir is 1 when play goes up through the seats, -1 when down.
	Dir         int        `json:"dir"`
	Dealer      int        `json:"dealer"`
	Round       int        `json:"round"`
	// Drawn is the card just drawn, in PhaseDrawn.
	Drawn       string     `json:"drawn,omitempty"`
	// Pending is how many cards the seat answering must take, PendingBy who
	// played the last of the draw cards, and Bluff whether that was a +4
	// played while holding the color it replaced.
	Pending     int        `json:"pending,omitempty"`
	PendingBy   int        `json:"pending_by"`
	Bluff       bool       `json:"bluff,omitempty"`
	// Exposed is the seat that went down to one card without calling UNO,
	// until the next move.
	Exposed     int        `json:"exposed"`
	// Blocked counts turns in a row in which nobody could draw or play.
	Blocked     int        `json:"blocked,omitempty"`
	RoundWinner int        `json:"round_winner"`
	RoundPoints int        `json:"round_points"`
	Winner      int        `json:"winner"`
	// Seed feeds the computer players' chance decisions. It never leaves the
	// server.
	Seed        uint64     `json:"seed"`
	Version     int        `json:"version"`
	LogSeq      int        `json:"log_seq"`
	Log         []LogEntry `json:"log"`
}

// New is a game with its first round dealt. The first dealer is drawn by lot.
func New( rng *rand.Rand , seats []SeatInfo , options Options ) ( state *State ) {
	state = &State{ Options: options.Normalize() , Winner: NoSeat , Seed: rng.Uint64() , Log: []LogEntry{} }
	for _ , seat := range seats {
		state.Players = append( state.Players , Player{ UserID: seat.UserID , Name: seat.Name , Color: seat.Color , Bot: seat.Bot , Level: seat.Level } )
	}
	state.Dealer = rng.IntN( len( seats ) )
	state.log( NoSeat , "started" , nil )
	state.deal( rng )
	state.Version = 1
	return
}

// deal starts a round: seven cards each, and one turned up.
func ( state *State ) deal( rng *rand.Rand ) {
	state.Round++
	state.Deck = NewDeck()
	shuffle( rng , state.Deck )
	state.Dir , state.Drawn , state.Pending , state.PendingBy , state.Bluff = 1 , "" , 0 , NoSeat , false
	state.Exposed , state.Blocked , state.RoundWinner , state.RoundPoints = NoSeat , 0 , NoSeat , 0
	for index := range state.Players {
		player := &state.Players[ index ]
		at := len( state.Deck ) - HandSize
		player.Hand , player.Called = append( []string{} , state.Deck[ at: ]... ) , false
		state.Deck = state.Deck[ :at ]
		SortHand( player.Hand )
	}
	// A +4 is never the first card: it goes back in and the deck is shuffled.
	for Face( state.Deck[ len( state.Deck ) - 1 ] ) == FaceDraw4 { shuffle( rng , state.Deck ) }
	last := len( state.Deck ) - 1
	first := state.Deck[ last ]
	state.Deck , state.Discard , state.Color = state.Deck[ :last ] , []string{ first } , ColorOf( first )
	state.log( state.Dealer , "dealt" , map[string]any{ "round": state.Round , "card": first } )
	state.Phase , state.Turn = PhasePlay , state.after( state.Dealer , 1 )
	switch Face( first ) {
	case FaceWild:
		state.Phase = PhaseColor
	case FaceSkip:
		state.log( state.Turn , "skipped" , nil )
		state.Turn = state.after( state.Turn , 1 )
	case FaceReverse:
		state.Dir = -1
		state.Turn = state.Dealer
	case FaceDraw2:
		state.take( rng , state.Turn , 2 , "took" )
		state.Turn = state.after( state.Turn , 1 )
	}
}

// after is the seat steps along from seat in the direction of play.
func ( state *State ) after( seat int , steps int ) ( result int ) {
	count := len( state.Players )
	result = ( ( seat + steps * state.Dir ) % count + count ) % count
	return
}

// SeatOf is user_id's seat, or -1.
func ( state *State ) SeatOf( user_id uint64 ) ( seat int ) {
	seat = NoSeat
	for index , player := range state.Players {
		if player.UserID == user_id { seat = index }
	}
	return
}

// Bots is which seats the computer plays now.
func ( state *State ) Bots() ( bots []bool ) {
	bots = make( []bool , len( state.Players ) )
	for index , player := range state.Players { bots[ index ] = player.Bot || player.Auto }
	return
}

// Top is the card on top of the discard pile.
func ( state *State ) Top() ( card string ) {
	card = state.Discard[ len( state.Discard ) - 1 ]
	return
}

func ( state *State ) log( seat int , kind string , args map[string]any ) ( entry *LogEntry ) {
	state.LogSeq++
	state.Log = append( state.Log , LogEntry{ N: state.LogSeq , Seat: seat , Kind: kind , Args: args , V: state.Version + 1 } )
	if len( state.Log ) > LogKeep { state.Log = append( []LogEntry{} , state.Log[ len( state.Log ) - LogKeep: ]... ) }
	entry = &state.Log[ len( state.Log ) - 1 ]
	return
}

// EndGame stops a game with no winner.
func EndGame( state *State ) {
	if state.Phase == PhaseFinished { return }
	state.Phase , state.Winner , state.Exposed = PhaseFinished , NoSeat , NoSeat
	state.log( NoSeat , "ended" , nil )
	state.Version++
}

// SetSeatBot hands a seat to the computer, or gives it to the person user_id.
// by is who did it, or "".
func SetSeatBot( state *State , seat int , bot bool , user_id uint64 , by string ) ( err error ) {
	if err = state.seatCheck( seat ); err != nil { return }
	player := &state.Players[ seat ]
	if player.Bot == bot {
		err = refuse( "that seat is already played by a person" )
		if bot { err = refuse( "that seat is already played by the computer" ) }
		return
	}
	player.Bot , player.Auto , player.UserID = bot , false , user_id
	kind := "seat_person"
	if bot {
		kind = "seat_bot"
		if player.Level == "" { player.Level = LevelNormal }
	}
	state.log( seat , kind , map[string]any{ "by": by } )
	state.Version++
	return
}

// SetAuto has the computer play a person's seat for them, or stop.
func SetAuto( state *State , seat int , on bool ) ( err error ) {
	if err = state.seatCheck( seat ); err != nil { return }
	player := &state.Players[ seat ]
	if player.Bot {
		err = refuse( "that seat is played by the computer" )
		return
	}
	if player.Auto == on { return }
	player.Auto = on
	kind := "auto_off"
	if on { kind = "auto_on" }
	state.log( seat , kind , nil )
	state.Version++
	return
}

func ( state *State ) seatCheck( seat int ) ( err error ) {
	switch {
	case state.Phase == PhaseFinished: err = refuse( "the game is over" )
	case seat < 0 || seat >= len( state.Players ): err = refuse( "there is no such seat" )
	}
	return
}

// chance is a number from 0 to 1 that is the same whenever it is asked for
// the same seat and question at the same version of the game.
func ( state *State ) chance( seat int , question string ) ( result float64 ) {
	hash := fnv.New64a()
	hash.Write( []byte( question + "/" + strconv.Itoa( seat ) + "/" + strconv.Itoa( state.Version ) ) )
	result = rand.New( rand.NewPCG( state.Seed , hash.Sum64() ) ).Float64()
	return
}
