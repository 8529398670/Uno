package engine

// endRound scores the cards left in the other hands to the seat that went
// out, and ends the game when that reaches the target.
func ( state *State ) endRound( winner int ) {
	points := 0
	for index , player := range state.Players {
		if index != winner { points += HandPoints( player.Hand ) }
	}
	state.clearPending()
	state.Players[ winner ].Score += points
	state.RoundWinner , state.RoundPoints , state.Exposed , state.Drawn = winner , points , NoSeat , ""
	state.Phase = PhaseRoundOver
	state.log( winner , "round_won" , map[string]any{ "points": points } )
	if state.Players[ winner ].Score >= state.Options.Target {
		state.Phase , state.Winner = PhaseFinished , winner
		state.log( winner , "won" , map[string]any{ "score": state.Players[ winner ].Score } )
	}
}

// endBlocked ends a round nobody can go on with: every card is in a hand and
// nobody plays. The hand worth least wins it, the first in seat order when
// two are level.
func ( state *State ) endBlocked() {
	least := 0
	for index := range state.Players {
		if HandPoints( state.Players[ index ].Hand ) < HandPoints( state.Players[ least ].Hand ) { least = index }
	}
	state.log( NoSeat , "blocked" , nil )
	state.endRound( least )
}
