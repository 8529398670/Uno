package models

import (
	json "encoding/json"
	errors "errors"

	db "uno/server/db"
	engine "uno/server/engine"
)

// Undo and redo of a game's moves.
//
// Each one puts the cards back as an earlier version had them (history.go),
// as one more version, so the history keeps everything. Every move counts,
// a bot's too, and they are undone one at a time.
//
// Who may: the host. While the host has let everyone (Game.UndoAll), anyone
// seated as well.

// GameUndo is what a game remembers for it. Line is the versions the game as
// it stands is made of, one for each move, oldest first; the last holds the
// cards as they are now. Redo is the versions undone, newest last; any move
// clears it. Held stops the bots after an undo or a redo, or they would make
// the same move again at once: a person's move, or ResumeBots, lets them go on.
type GameUndo struct {
	Line []int `json:"line,omitempty"`
	Redo []int `json:"redo,omitempty"`
	Held bool  `json:"held,omitempty"`
}

// undoMax is how many moves back a game can go.
const undoMax = 1000

var (
	ErrUndoNotAllowed = errors.New( "only the host can undo and redo at this table" )
	ErrNotHostUndo    = errors.New( "only the host can choose who may undo" )
	ErrNothingToUndo  = errors.New( "there is no move to undo" )
	ErrNothingToRedo  = errors.New( "there is no move to redo" )
)

// moved notes that a move took the game from version before to version after.
func ( game *Game ) moved( before int , after int ) {
	undo := &game.Undo
	// A game from before undo was kept can go back one move from here.
	if len( undo.Line ) == 0 && before > 0 { undo.Line = []int{ before } }
	undo.Line = append( undo.Line , after )
	if len( undo.Line ) > undoMax { undo.Line = append( []int{} , undo.Line[ len( undo.Line ) - undoMax: ]... ) }
	undo.Redo , undo.Held = nil , false
}

// MayUndo is whether user_id may undo and redo here.
func ( game *Game ) MayUndo( user_id uint64 ) ( may bool ) {
	may = game.HostID == user_id || ( game.UndoAll && game.SeatOf( user_id ) >= 0 )
	return
}

func ( game *Game ) CanUndo() ( can bool ) { can = len( game.Undo.Line ) > 1; return }

func ( game *Game ) CanRedo() ( can bool ) { can = len( game.Undo.Redo ) > 0; return }

// BotWaiting is whether a bot would move now if an undo did not hold it.
func ( game *Game ) BotWaiting() ( waiting bool ) {
	waiting = game.Undo.Held && game.botHasMove()
	return
}

// UndoMove takes back the latest move of a game, whoever made it. by is the
// name the log gives.
func UndoMove( store *db.Store , game_id string , user_id uint64 , by string ) ( game *Game , err error ) {
	game , err = changeGame( store , game_id , func( tx *db.Tx , found *Game ) ( undo_err error ) {
		undo := &found.Undo
		switch {
		case !found.MayUndo( user_id ):
			undo_err = ErrUndoNotAllowed
		case !found.CanUndo():
			undo_err = ErrNothingToUndo
		}
		if undo_err != nil { return }
		last := len( undo.Line ) - 1
		if undo_err = found.goTo( tx , undo.Line[ last - 1 ] , "undo" , by ); undo_err != nil { return }
		undo.Redo = append( undo.Redo , undo.Line[ last ] )
		undo.Line = undo.Line[ :last ]
		return
	} )
	return
}

// RedoMove makes the move the latest undo took back again, just as it was.
func RedoMove( store *db.Store , game_id string , user_id uint64 , by string ) ( game *Game , err error ) {
	game , err = changeGame( store , game_id , func( tx *db.Tx , found *Game ) ( redo_err error ) {
		undo := &found.Undo
		switch {
		case !found.MayUndo( user_id ):
			redo_err = ErrUndoNotAllowed
		case !found.CanRedo():
			redo_err = ErrNothingToRedo
		}
		if redo_err != nil { return }
		last := len( undo.Redo ) - 1
		if redo_err = found.goTo( tx , undo.Redo[ last ] , "redo" , by ); redo_err != nil { return }
		undo.Line = append( undo.Line , undo.Redo[ last ] )
		undo.Redo = undo.Redo[ :last ]
		return
	} )
	return
}

// goTo puts the cards back as they were at version, and holds the bots.
func ( game *Game ) goTo( tx *db.Tx , version int , kind string , by string ) ( err error ) {
	current , err := game.Engine()
	if err != nil { return }
	record := &GameVersion{}
	if err = tx.Get( db.BucketGameHistory , historyKey( game.ID , version ) , record ); err != nil {
		if errors.Is( err , db.ErrNotFound ) { err = ErrNoSuchVersion }
		return
	}
	earlier , err := unpackState( record.State )
	if err != nil { return }
	engine.Rewind( current , earlier , kind , by )
	if game.State , err = json.Marshal( current ); err != nil { return }
	game.Status = GamePlaying
	if current.Phase == engine.PhaseFinished { game.Status = GameFinished }
	game.Undo.Held = true
	return
}

// ResumeBots lets the bots go on after an undo. Anyone seated may, so a table
// never waits for one person.
func ResumeBots( store *db.Store , game_id string , user_id uint64 ) ( game *Game , err error ) {
	game , err = UpdateGame( store , game_id , func( found *Game ) ( resume_err error ) {
		if found.HostID != user_id && found.SeatOf( user_id ) < 0 {
			resume_err = ErrNotInGame
			return
		}
		found.Undo.Held = false
		return
	} )
	return
}

// SetUndoAll is the host choosing whether everyone seated may undo and redo.
func SetUndoAll( store *db.Store , game_id string , user_id uint64 , everyone bool ) ( game *Game , err error ) {
	game , err = UpdateGame( store , game_id , func( found *Game ) ( set_err error ) {
		if found.HostID != user_id {
			set_err = ErrNotHostUndo
			return
		}
		found.UndoAll = everyone
		return
	} )
	return
}
