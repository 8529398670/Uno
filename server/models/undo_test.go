package models

import (
	json "encoding/json"
	errors "errors"
	testing "testing"

	db "uno/server/db"
	engine "uno/server/engine"
)

// cardsOf is a game's state without what every version changes, so two
// versions with the same cards compare equal.
func cardsOf( t *testing.T , game *Game ) ( result string ) {
	t.Helper()
	state , err := game.Engine()
	if err != nil { t.Fatal( err ) }
	state.Version , state.LogSeq , state.Log = 0 , 0 , nil
	raw , _ := json.Marshal( state )
	result = string( raw )
	return
}

// playOne makes the game's next move, a person's as a bot would play it.
func playOne( t *testing.T , store *db.Store , game_id string ) ( game *Game ) {
	t.Helper()
	game , err := GetGame( store , game_id )
	if err != nil { t.Fatal( err ) }
	state , _ := game.Engine()
	everyone := make( []bool , len( state.Players ) )
	for seat := range everyone { everyone[ seat ] = true }
	seat , action , ok := engine.BotNext( state , everyone )
	if !ok { t.Fatal( "no move" ) }
	if state.Players[ seat ].Bot {
		if _ , moved , step_err := BotStep( store , game_id ); step_err != nil || !moved { t.Fatalf( "bot step: %v %v" , moved , step_err ) }
	} else if _ , _ , err = PlayGame( store , game_id , state.Players[ seat ].UserID , action ); err != nil {
		if _ , _ , err = PlayGame( store , game_id , state.Players[ seat ].UserID , engine.BotFallback( state , seat ) ); err != nil { t.Fatal( err ) }
	}
	game , _ = GetGame( store , game_id )
	return
}

// undoTable is a game of two people, 1 the host, and bots, just dealt.
func undoTable( t *testing.T , store *db.Store , bots int ) ( game *Game ) {
	t.Helper()
	game , err := CreateGame( store , "Table" , 4 , engine.DefaultOptions() , 0 , 1 , "Ana" )
	if err != nil { t.Fatal( err ) }
	if _ , err = JoinGame( store , game.ID , 2 , "Ben" ); err != nil { t.Fatal( err ) }
	for range bots {
		if _ , err = AddBot( store , game.ID , 1 , engine.LevelNormal ); err != nil { t.Fatal( err ) }
	}
	if game , err = StartGame( store , game.ID , 1 ); err != nil { t.Fatal( err ) }
	return
}

func TestUndoAndRedoWalkTheMoves( t *testing.T ) {
	store := testStore( t )
	game := undoTable( t , store , 2 )
	if _ , err := UndoMove( store , game.ID , 1 , "Ana" ); !errors.Is( err , ErrNothingToUndo ) { t.Errorf( "undo at the deal: %v" , err ) }
	seen := []string{ cardsOf( t , game ) }
	for range 12 {
		game = playOne( t , store , game.ID )
		seen = append( seen , cardsOf( t , game ) )
	}
	var err error
	for back := 1; back <= 12; back++ {
		if game , err = UndoMove( store , game.ID , 1 , "Ana" ); err != nil { t.Fatal( err ) }
		if cardsOf( t , game ) != seen[ 12 - back ] { t.Fatalf( "undo %d is not where the game was" , back ) }
		if !game.Undo.Held || !game.CanRedo() || game.BotDue() { t.Fatalf( "after undo %d: %+v" , back , game.Undo ) }
	}
	if game.CanUndo() { t.Error( "the deal itself can be undone" ) }
	if _ , moved , _ := BotStep( store , game.ID ); moved { t.Error( "a bot moved while held" ) }
	state , _ := game.Engine()
	if last := state.Log[ len( state.Log ) - 1 ]; last.Kind != "undo" || last.Args[ "by" ] != "Ana" { t.Errorf( "log %+v" , last ) }
	for again := 1; again <= 5; again++ {
		if game , err = RedoMove( store , game.ID , 1 , "Ana" ); err != nil { t.Fatal( err ) }
		if cardsOf( t , game ) != seen[ again ] { t.Fatalf( "redo %d is not the move undone" , again ) }
	}
	if game , err = ResumeBots( store , game.ID , 2 ); err != nil || game.Undo.Held { t.Fatalf( "resume: %v" , err ) }
	game = playOne( t , store , game.ID )
	if game.CanRedo() { t.Error( "redo is left after a new move" ) }
	if _ , err = RedoMove( store , game.ID , 1 , "Ana" ); !errors.Is( err , ErrNothingToRedo ) { t.Errorf( "redo after a move: %v" , err ) }
	if game , err = UndoMove( store , game.ID , 1 , "Ana" ); err != nil || cardsOf( t , game ) != seen[ 5 ] { t.Errorf( "undoing the new move: %v" , err ) }
}

func TestWhoMayUndo( t *testing.T ) {
	store := testStore( t )
	game := undoTable( t , store , 0 )
	playOne( t , store , game.ID )
	playOne( t , store , game.ID )
	if _ , err := UndoMove( store , game.ID , 2 , "Ben" ); !errors.Is( err , ErrUndoNotAllowed ) { t.Errorf( "a player who is not the host: %v" , err ) }
	if _ , err := SetUndoAll( store , game.ID , 2 , true ); !errors.Is( err , ErrNotHostUndo ) { t.Errorf( "a player letting everyone: %v" , err ) }
	if _ , err := SetUndoAll( store , game.ID , 1 , true ); err != nil { t.Fatal( err ) }
	if _ , err := UndoMove( store , game.ID , 2 , "Ben" ); err != nil { t.Errorf( "a player once everyone may: %v" , err ) }
	if _ , err := UndoMove( store , game.ID , 3 , "Cat" ); !errors.Is( err , ErrUndoNotAllowed ) { t.Errorf( "a spectator: %v" , err ) }
	if _ , err := ResumeBots( store , game.ID , 3 ); !errors.Is( err , ErrNotInGame ) { t.Errorf( "a spectator resuming: %v" , err ) }
	if _ , err := SetUndoAll( store , game.ID , 1 , false ); err != nil { t.Fatal( err ) }
	if _ , err := RedoMove( store , game.ID , 2 , "Ben" ); !errors.Is( err , ErrUndoNotAllowed ) { t.Errorf( "a player after it is switched off: %v" , err ) }
}

// A seat handed to a bot, and autoplay, are not moves: undo leaves them be.
func TestUndoKeepsWhoPlays( t *testing.T ) {
	store := testStore( t )
	game := undoTable( t , store , 0 )
	before := cardsOf( t , game )
	playOne( t , store , game.ID )
	seat := game.SeatOf( 2 )
	if _ , err := AdminSeatBot( store , game.ID , seat , true , "Ana" ); err != nil { t.Fatal( err ) }
	game , err := UndoMove( store , game.ID , 1 , "Ana" )
	if err != nil { t.Fatal( err ) }
	state , _ := game.Engine()
	if !state.Players[ seat ].Bot || state.Players[ seat ].UserID != game.Seats[ seat ].UserID { t.Fatalf( "seat %+v" , state.Players[ seat ] ) }
	if game , err = AdminSeatBot( store , game.ID , seat , false , "Ana" ); err != nil { t.Fatal( err ) }
	state , _ = game.Engine()
	state.Players[ seat ].Level = ""
	game.State , _ = json.Marshal( state )
	if cardsOf( t , game ) != before { t.Error( "the cards are not where they were" ) }
}

func TestUndoTheWinningMove( t *testing.T ) {
	store := testStore( t )
	options := engine.DefaultOptions()
	options.Target = engine.TargetRound
	game , _ := CreateGame( store , "Round" , 2 , options , 0 , 1 , "Ana" )
	JoinGame( store , game.ID , 2 , "Ben" )
	StartGame( store , game.ID , 1 )
	for moves := 0; ; moves++ {
		if game = playOne( t , store , game.ID ); game.Status == GameFinished { break }
		if moves > 2000 { t.Fatal( "the round never ends" ) }
	}
	game , err := UndoMove( store , game.ID , 1 , "Ana" )
	if err != nil || game.Status != GamePlaying { t.Fatalf( "undo: %v" , err ) }
	if game , err = RedoMove( store , game.ID , 1 , "Ana" ); err != nil || game.Status != GameFinished { t.Fatalf( "redo: %v" , err ) }
	UndoMove( store , game.ID , 1 , "Ana" )
	if _ , err = EndGame( store , game.ID , 1 ); err != nil { t.Fatal( err ) }
	if _ , err = UndoMove( store , game.ID , 1 , "Ana" ); !errors.Is( err , ErrNothingToUndo ) { t.Errorf( "undoing a game ended by hand: %v" , err ) }
}
