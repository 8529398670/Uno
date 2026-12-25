package engine

import (
	errors "errors"
	rand "math/rand/v2"
	slices "slices"
)

// RuleError is an action the rules do not allow. Its text is shown to the
// player as it is.
type RuleError struct{ Message string }

func ( e *RuleError ) Error() ( text string ) { text = e.Message; return }

func refuse( message string ) ( err error ) {
	err = &RuleError{ Message: message }
	return
}

// IsRule reports whether err is a refused action rather than a fault.
func IsRule( err error ) ( result bool ) {
	var rule *RuleError
	result = errors.As( err , &rule )
	return
}

// Action types.
const (
	ActPlay      = "play"
	ActDraw      = "draw"
	ActPass      = "pass"
	ActAccept    = "accept"
	ActChallenge = "challenge"
	ActColor     = "color"
	ActUno       = "uno"
	ActCatch     = "catch"
	ActNextRound = "next_round"
)

// Action is one move. Card and Color go with a card played, Target with a 7
// that swaps hands, and Uno calls UNO along with the second to last card.
type Action struct {
	Type   string
	Card   string
	Color  string
	Target *int
	Uno    bool
}

// Apply makes one move for seat, or refuses it with a *RuleError and leaves
// the state as it was.
func Apply( state *State , rng *rand.Rand , seat int , action Action ) ( err error ) {
	switch action.Type {
	case ActPlay: err = state.play( rng , seat , action )
	case ActDraw: err = state.draw( rng , seat )
	case ActPass: err = state.pass( seat )
	case ActAccept: err = state.accept( rng , seat )
	case ActChallenge: err = state.challenge( rng , seat )
	case ActColor: err = state.nameColor( seat , action.Color )
	case ActUno: err = state.callUno( seat )
	case ActCatch: err = state.catch( rng , seat )
	case ActNextRound: err = state.nextRound( rng )
	default: err = refuse( "unknown move" )
	}
	if err == nil { state.Version++ }
	return
}

// turnCheck refuses a move by anyone but the seat whose turn it is, or in a
// phase that does not take it.
func ( state *State ) turnCheck( seat int , phases ...string ) ( err error ) {
	switch {
	case state.Phase == PhaseFinished: err = refuse( "the game is over" )
	case state.Phase == PhaseRoundOver: err = refuse( "the round is over" )
	case seat != state.Turn: err = refuse( "it is not your turn" )
	case !slices.Contains( phases , state.Phase ): err = refuse( "you cannot do that now" )
	}
	return
}

// Fits is whether card may be put on the pile in a normal turn. A +4 always
// may: played while holding the color to follow it is a bluff.
func ( state *State ) Fits( card string ) ( fits bool ) {
	fits = IsWild( card ) || ColorOf( card ) == state.Color || ( !IsWild( state.Top() ) && Face( card ) == Face( state.Top() ) )
	return
}

// stacks is whether card may be put on the draw cards waiting for an answer.
func ( state *State ) stacks( card string ) ( result bool ) {
	result = state.Options.Stacking && Face( card ) == Face( state.Top() ) && len( state.Players[ state.PendingBy ].Hand ) > 0
	return
}

// jumps is whether card may be played out of turn.
func ( state *State ) jumps( card string ) ( result bool ) {
	top := state.Top()
	result = state.Options.JumpIn && state.Phase == PhasePlay && !IsWild( card ) && !IsWild( top ) && card[ :2 ] == top[ :2 ]
	return
}

// mayPlay refuses a card seat may not play now.
func ( state *State ) mayPlay( seat int , card string ) ( err error ) {
	switch {
	case state.Phase == PhaseFinished: err = refuse( "the game is over" )
	case state.Phase == PhaseRoundOver: err = refuse( "the round is over" )
	case !slices.Contains( state.Players[ seat ].Hand , card ): err = refuse( "you do not have that card" )
	case seat != state.Turn:
		if !state.jumps( card ) { err = refuse( "it is not your turn" ) }
	case state.Phase == PhaseColor: err = refuse( "name a color first" )
	case state.Phase == PhaseDrawn:
		if card != state.Drawn { err = refuse( "you may only play the card you drew, or keep it" ) }
	case state.Phase == PhaseAnswer:
		if !state.stacks( card ) { err = refuse( "answer the draw cards first" ) }
	case !state.Fits( card ): err = refuse( "that card does not match the color or the number on top" )
	}
	return
}

func ( state *State ) play( rng *rand.Rand , seat int , action Action ) ( err error ) {
	if err = state.mayPlay( seat , action.Card ); err != nil { return }
	card , player := action.Card , &state.Players[ seat ]
	face , left := Face( card ) , len( player.Hand ) - 1
	if IsWild( card ) && !ValidColor( action.Color ) {
		err = refuse( "name a color: R, Y, G or B" )
		return
	}
	target := NoSeat
	if state.Options.SevenZero && face == '7' && left > 0 {
		if len( state.Players ) == 2 {
			target = 1 - seat
		} else if action.Target != nil {
			target = *action.Target
		}
		if target < 0 || target >= len( state.Players ) || target == seat {
			err = refuse( "name another player to swap hands with" )
			return
		}
	}

	args := map[string]any{ "card": card }
	if seat != state.Turn { args[ "jump" ] = true }
	state.Turn , state.Drawn , state.Blocked , state.Exposed = seat , "" , 0 , NoSeat
	at := slices.Index( player.Hand , card )
	player.Hand = slices.Delete( player.Hand , at , at + 1 )
	followed := state.Color
	state.Discard = append( state.Discard , card )
	state.Color = ColorOf( card )
	if IsWild( card ) {
		state.Color = action.Color
		args[ "color" ] = action.Color
	}
	player.Called = false
	if left == 1 && target == NoSeat && !( state.Options.SevenZero && face == '0' ) {
		if action.Uno || state.Options.AutoUno {
			player.Called = true
			args[ "uno" ] = true
		} else {
			state.Exposed = seat
		}
	}
	state.log( seat , "played" , args )

	switch face {
	case FaceDraw2 , FaceDraw4:
		state.aim( rng , seat , face , followed )
		return
	case FaceSkip:
		if left > 0 { state.log( state.after( seat , 1 ) , "skipped" , nil ) }
		state.Turn = state.after( seat , 2 )
	case FaceReverse:
		state.Dir = -state.Dir
		state.Turn = state.after( seat , 1 )
		// With two players it is a skip.
		if len( state.Players ) == 2 { state.Turn = seat }
	default:
		if state.Options.SevenZero && left > 0 {
			if face == '7' { state.swap( seat , target ) }
			if face == '0' { state.passHands( seat ) }
		}
		state.Turn = state.after( seat , 1 )
	}
	state.Phase = PhasePlay
	if left == 0 { state.endRound( seat ) }
	return
}

// swap trades two hands after a 7.
func ( state *State ) swap( seat int , target int ) {
	mine , theirs := &state.Players[ seat ] , &state.Players[ target ]
	mine.Hand , theirs.Hand = theirs.Hand , mine.Hand
	mine.Called , theirs.Called = len( mine.Hand ) == 1 , len( theirs.Hand ) == 1
	state.log( seat , "swapped" , map[string]any{ "with": target } )
}

// passHands gives every hand to the next player after a 0.
func ( state *State ) passHands( seat int ) {
	hands := make( [][]string , len( state.Players ) )
	for index := range state.Players { hands[ state.after( index , 1 ) ] = state.Players[ index ].Hand }
	for index := range state.Players {
		state.Players[ index ].Hand = hands[ index ]
		state.Players[ index ].Called = len( hands[ index ] ) == 1
	}
	state.log( seat , "passed_hands" , nil )
}

func ( state *State ) nameColor( seat int , color string ) ( err error ) {
	if err = state.turnCheck( seat , PhaseColor ); err != nil { return }
	if !ValidColor( color ) {
		err = refuse( "name a color: R, Y, G or B" )
		return
	}
	state.Color , state.Phase = color , PhasePlay
	state.log( seat , "named" , map[string]any{ "color": color } )
	return
}

func ( state *State ) nextRound( rng *rand.Rand ) ( err error ) {
	if state.Phase != PhaseRoundOver {
		err = refuse( "the round is not over" )
		return
	}
	state.Dir = 1
	state.Dealer = state.after( state.Dealer , 1 )
	state.deal( rng )
	return
}
