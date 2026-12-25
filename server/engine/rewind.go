package engine

// Rewind puts the cards, the turn and the scores back as earlier had them.
// The version and the log go on from here, so the history has it as one more
// step, and who plays each seat stays as it is now. kind is "undo" or "redo".
func Rewind( state *State , earlier *State , kind string , by string ) {
	now := *state
	*state = *earlier
	state.Version , state.LogSeq , state.Log = now.Version , now.LogSeq , now.Log
	for seat := range state.Players {
		was , is := &state.Players[ seat ] , now.Players[ seat ]
		was.UserID , was.Name , was.Color , was.Bot , was.Auto , was.Level = is.UserID , is.Name , is.Color , is.Bot , is.Auto , is.Level
	}
	state.log( NoSeat , kind , map[string]any{ "by": by } )
	state.Version++
}
