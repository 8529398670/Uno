package engine

import (
	rand "math/rand/v2"
)

// Calling UNO. It is said along with the second to last card (Action.Uno), or
// just after. Until the next move, anyone may catch a player who has not.

// CatchPenalty is how many cards being caught costs.
const CatchPenalty = 2

func ( state *State ) callUno( seat int ) ( err error ) {
	if state.Exposed != seat {
		err = refuse( "you have nothing to call UNO for" )
		return
	}
	state.Exposed , state.Players[ seat ].Called = NoSeat , true
	state.log( seat , "uno" , nil )
	return
}

func ( state *State ) catch( rng *rand.Rand , seat int ) ( err error ) {
	caught := state.Exposed
	switch caught {
	case NoSeat: err = refuse( "there is nobody to catch" )
	case seat: err = refuse( "you cannot catch yourself" )
	}
	if err != nil { return }
	state.Exposed = NoSeat
	state.log( seat , "caught" , map[string]any{ "seat": caught } )
	state.take( rng , caught , CatchPenalty , "took" )
	return
}
