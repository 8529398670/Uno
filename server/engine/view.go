package engine

import (
	slices "slices"
)

// What one seat may see. A hand that is not theirs leaves the server only as
// a count until the round is over.

// RecentKeep is how many of the last discards a view carries.
const RecentKeep = 6

// PlayerView is a seat as everybody sees it. Hand is there only once a round
// is over.
type PlayerView struct {
	UserID uint64   `json:"user_id"`
	Name   string   `json:"name"`
	Color  int      `json:"color"`
	Bot    bool     `json:"bot"`
	Auto   bool     `json:"auto"`
	Level  string   `json:"level,omitempty"`
	Cards  int      `json:"cards"`
	Score  int      `json:"score"`
	Called bool     `json:"called" jsonschema_description:"Whether they have called UNO for the one card they hold."`
	Hand   []string `json:"hand,omitempty" jsonschema_description:"Their cards, shown once the round is over."`
}

// Legal is what a seat may do now.
type Legal struct {
	Cards     []string `json:"cards" jsonschema_description:"The cards you may play. A Wild +4 is always here; see bluff."`
	JumpIn    bool     `json:"jump_in" jsonschema_description:"Whether cards are ones you may play out of turn."`
	Bluff     bool     `json:"bluff" jsonschema_description:"Whether playing a Wild +4 now would be a bluff: you hold the color it replaces."`
	Draw      bool     `json:"draw"`
	Pass      bool     `json:"pass" jsonschema_description:"Whether you may keep the card you drew."`
	Accept    bool     `json:"accept" jsonschema_description:"Whether you may take the draw cards aimed at you."`
	Challenge bool     `json:"challenge" jsonschema_description:"Whether you may challenge the Wild +4 aimed at you."`
	Color     bool     `json:"color" jsonschema_description:"Whether you must name a color for the wild turned up."`
	CallUno   bool     `json:"call_uno" jsonschema_description:"Whether the next card you play leaves you with one: send uno true with it."`
	Uno       bool     `json:"uno" jsonschema_description:"Whether you may still call UNO for the card you have left."`
	Catch     bool     `json:"catch" jsonschema_description:"Whether you may catch the seat in exposed."`
	Swap      []int    `json:"swap" jsonschema_description:"The seats a 7 may swap hands with (target); empty when a 7 is an ordinary card."`
	NextRound bool     `json:"next_round"`
}

// View is the game as one seat sees it, or a spectator (You is -1).
type View struct {
	You          int          `json:"you" jsonschema_description:"Your seat, or -1 when you are watching."`
	Options      Options      `json:"options"`
	Players      []PlayerView `json:"players"`
	Hand         []string     `json:"hand" jsonschema_description:"Your cards, sorted. A card is its color (R, Y, G, B), its face (0-9, S skip, V reverse, D +2) and a or b; a wild is W, or F for a Wild +4, and a to d."`
	Top          string       `json:"top" jsonschema_description:"The card on top of the pile."`
	Recent       []string     `json:"recent" jsonschema_description:"The last few discards, the top one last."`
	Color        string       `json:"color" jsonschema_description:"The color to follow; empty while one is being named."`
	DeckCount    int          `json:"deck_count"`
	DiscardCount int          `json:"discard_count"`
	Phase        string       `json:"phase" jsonschema:"enum=color,enum=play,enum=drawn,enum=answer,enum=round_over,enum=finished"`
	Turn         int          `json:"turn"`
	Dir          int          `json:"dir" jsonschema_description:"1 when play goes up through the seats, -1 when down."`
	Dealer       int          `json:"dealer"`
	Round        int          `json:"round"`
	Drawn        string       `json:"drawn" jsonschema_description:"The card you just drew and may play."`
	Pending      int          `json:"pending" jsonschema_description:"How many cards the seat on turn must take or answer."`
	PendingBy    int          `json:"pending_by"`
	Exposed      int          `json:"exposed" jsonschema_description:"The seat with one card that has not called UNO, or -1."`
	RoundWinner  int          `json:"round_winner"`
	RoundPoints  int          `json:"round_points"`
	Winner       int          `json:"winner"`
	Version      int          `json:"version"`
	Log          []LogEntry   `json:"log"`
	Legal        *Legal       `json:"legal" jsonschema:"nullable" jsonschema_description:"What you may do now; null when you are watching."`
}

// ViewFor is the game as seat sees it; NoSeat is a spectator.
func ( state *State ) ViewFor( seat int ) ( view View ) {
	view = state.viewFor( seat , state.Phase == PhaseRoundOver || state.Phase == PhaseFinished )
	return
}

// OpenViewFor is ViewFor with every hand shown, for looking back at a game
// that is over.
func ( state *State ) OpenViewFor( seat int ) ( view View ) {
	view = state.viewFor( seat , true )
	return
}

func ( state *State ) viewFor( seat int , open bool ) ( view View ) {
	view = View{
		You: seat , Options: state.Options , Players: make( []PlayerView , 0 , len( state.Players ) ) , Hand: []string{} , Top: state.Top(),
		Recent: append( []string{} , state.Discard[ max( 0 , len( state.Discard ) - RecentKeep ): ]... ),
		Color: state.Color , DeckCount: len( state.Deck ) , DiscardCount: len( state.Discard ) , Phase: state.Phase , Turn: state.Turn , Dir: state.Dir,
		Dealer: state.Dealer , Round: state.Round , Pending: state.Pending , PendingBy: state.PendingBy , Exposed: state.Exposed,
		RoundWinner: state.RoundWinner , RoundPoints: state.RoundPoints , Winner: state.Winner , Version: state.Version , Log: LogFor( state.Log , seat ),
	}
	for _ , player := range state.Players {
		shown := PlayerView{
			UserID: player.UserID , Name: player.Name , Color: player.Color , Bot: player.Bot , Auto: player.Auto , Level: player.Level,
			Cards: len( player.Hand ) , Score: player.Score , Called: player.Called,
		}
		if open { shown.Hand = append( []string{} , player.Hand... ) }
		view.Players = append( view.Players , shown )
	}
	if seat < 0 || seat >= len( state.Players ) {
		view.You = NoSeat
		return
	}
	view.Hand = append( view.Hand , state.Players[ seat ].Hand... )
	if seat == state.Turn { view.Drawn = state.Drawn }
	view.Legal = state.legalFor( seat )
	return
}

func ( state *State ) legalFor( seat int ) ( legal *Legal ) {
	legal = &Legal{ Cards: []string{} , Swap: []int{} }
	hand , mine := state.Players[ seat ].Hand , seat == state.Turn
	for _ , card := range hand {
		if state.mayPlay( seat , card ) == nil { legal.Cards = append( legal.Cards , card ) }
	}
	legal.JumpIn = !mine && len( legal.Cards ) > 0
	legal.Draw = mine && state.Phase == PhasePlay
	legal.Pass = mine && state.Phase == PhaseDrawn
	legal.Accept = mine && state.Phase == PhaseAnswer
	legal.Challenge = legal.Accept && Face( state.Top() ) == FaceDraw4
	legal.Color = mine && state.Phase == PhaseColor
	legal.CallUno = len( hand ) == 2 && len( legal.Cards ) > 0 && !state.Options.AutoUno
	legal.Uno = state.Exposed == seat
	legal.Catch = state.Exposed != NoSeat && state.Exposed != seat
	legal.NextRound = state.Phase == PhaseRoundOver
	if len( legal.Cards ) > 0 {
		legal.Bluff = slices.ContainsFunc( hand , func( card string ) bool { return ColorOf( card ) == state.Color } )
		if state.Options.SevenZero {
			for other := range state.Players {
				if other != seat { legal.Swap = append( legal.Swap , other ) }
			}
		}
	}
	return
}

// LogFor is entries as seat may read them: a private part stays only with
// the seats it is for.
func LogFor( entries []LogEntry , seat int ) ( shown []LogEntry ) {
	shown = make( []LogEntry , 0 , len( entries ) )
	for _ , entry := range entries {
		visible := entry
		visible.Only , visible.Private = nil , nil
		if slices.Contains( entry.Only , seat ) { visible.Private = entry.Private }
		shown = append( shown , visible )
	}
	return
}
