package engine

import (
	rand "math/rand/v2"
	slices "slices"
)

// Drawing cards: a turn's own draw, and the +2 and +4 cards aimed at the next
// player, with stacking and the challenge.

// lift takes one card off the deck into seat's hand, turning the discards
// under the top card into a new deck when it is empty. "" when there is no
// card anywhere to draw.
func ( state *State ) lift( rng *rand.Rand , seat int ) ( card string ) {
	if len( state.Deck ) == 0 {
		last := len( state.Discard ) - 1
		if last == 0 { return }
		top := state.Discard[ last ]
		state.Deck , state.Discard = append( []string{} , state.Discard[ :last ]... ) , []string{ top }
		shuffle( rng , state.Deck )
		state.log( NoSeat , "reshuffled" , nil )
	}
	last := len( state.Deck ) - 1
	card = state.Deck[ last ]
	state.Deck = state.Deck[ :last ]
	player := &state.Players[ seat ]
	player.Hand , player.Called = append( player.Hand , card ) , false
	SortHand( player.Hand )
	return
}

// take gives seat up to count cards and logs how many there were. Only seat
// sees which.
func ( state *State ) take( rng *rand.Rand , seat int , count int , kind string ) ( cards []string ) {
	cards = []string{}
	for len( cards ) < count {
		card := state.lift( rng , seat )
		if card == "" { break }
		cards = append( cards , card )
	}
	state.logDraw( seat , kind , cards )
	return
}

func ( state *State ) logDraw( seat int , kind string , cards []string ) {
	entry := state.log( seat , kind , map[string]any{ "count": len( cards ) } )
	entry.Private , entry.Only = map[string]any{ "cards": cards } , []int{ seat }
}

// draw is a turn's own draw: one card, or with DrawUntil as many as it takes
// to get one that can be played. One that can be played may be, now.
func ( state *State ) draw( rng *rand.Rand , seat int ) ( err error ) {
	if err = state.turnCheck( seat , PhasePlay ); err != nil { return }
	state.Exposed = NoSeat
	cards , fits := []string{} , false
	for {
		card := state.lift( rng , seat )
		if card == "" { break }
		cards = append( cards , card )
		fits = state.Fits( card )
		if fits || !state.Options.DrawUntil { break }
	}
	state.logDraw( seat , "drew" , cards )
	if fits {
		state.Phase , state.Drawn , state.Blocked = PhaseDrawn , cards[ len( cards ) - 1 ] , 0
		return
	}
	if len( cards ) > 0 {
		state.Blocked = 0
	} else {
		state.Blocked++
		// Twice round the table with no card drawn or played: nobody will.
		if state.Blocked >= 2 * len( state.Players ) {
			state.endBlocked()
			return
		}
	}
	state.Turn = state.after( seat , 1 )
	return
}

// pass keeps the card just drawn.
func ( state *State ) pass( seat int ) ( err error ) {
	if err = state.turnCheck( seat , PhaseDrawn ); err != nil { return }
	state.Phase , state.Drawn , state.Turn , state.Exposed = PhasePlay , "" , state.after( seat , 1 ) , NoSeat
	state.log( seat , "kept" , nil )
	return
}

// aim points a +2 or +4 just played by seat at the next player. followed is
// the color there was to follow before it.
func ( state *State ) aim( rng *rand.Rand , seat int , face byte , followed string ) {
	next := state.after( seat , 1 )
	out := len( state.Players[ seat ].Hand ) == 0
	state.PendingBy , state.Turn = seat , next
	if face == FaceDraw4 {
		state.Pending += 4
		state.Bluff = slices.ContainsFunc( state.Players[ seat ].Hand , func( card string ) bool { return ColorOf( card ) == followed } )
		// There is always an answer to give: whether to challenge it.
		if out { state.Bluff = false }
		if !out {
			state.Phase = PhaseAnswer
			return
		}
	} else {
		state.Pending += 2
		state.Bluff = false
		// Only someone who can stack has anything to decide.
		if !out && slices.ContainsFunc( state.Players[ next ].Hand , state.stacks ) {
			state.Phase = PhaseAnswer
			return
		}
	}
	state.takePending( rng , next )
}

// takePending has seat draw the pile aimed at them, which costs their turn.
// Whoever played it may have gone out with it.
func ( state *State ) takePending( rng *rand.Rand , seat int ) {
	by := state.PendingBy
	state.take( rng , seat , state.Pending , "took" )
	state.clearPending()
	state.Phase , state.Turn = PhasePlay , state.after( seat , 1 )
	if len( state.Players[ by ].Hand ) == 0 { state.endRound( by ) }
}

func ( state *State ) clearPending() { state.Pending , state.PendingBy , state.Bluff = 0 , NoSeat , false }

func ( state *State ) accept( rng *rand.Rand , seat int ) ( err error ) {
	if err = state.turnCheck( seat , PhaseAnswer ); err != nil { return }
	state.Exposed = NoSeat
	state.takePending( rng , seat )
	return
}

// challenge says the last +4 was a bluff. If it was, whoever played it takes
// the pile and the challenger has a normal turn; if not, the challenger takes
// the pile and two more, and loses the turn.
func ( state *State ) challenge( rng *rand.Rand , seat int ) ( err error ) {
	if err = state.turnCheck( seat , PhaseAnswer ); err != nil { return }
	if Face( state.Top() ) != FaceDraw4 {
		err = refuse( "only a Wild +4 can be challenged" )
		return
	}
	by := state.PendingBy
	state.Exposed = NoSeat
	state.log( seat , "challenged" , map[string]any{ "seat": by , "bluff": state.Bluff } )
	if state.Bluff {
		state.take( rng , by , state.Pending , "took" )
		state.clearPending()
		state.Phase = PhasePlay
		return
	}
	state.Pending += 2
	state.takePending( rng , seat )
	return
}
