package routes

import (
	errors "errors"

	fiber "github.com/gofiber/fiber/v3"

	db "uno/server/db"
	logs "uno/server/logs"
	models "uno/server/models"
	security "uno/server/security"
)

// Undo and redo at a table (models/undo.go).

type undoRow struct {
	Everyone   bool `json:"everyone" jsonschema_description:"Whether the host lets everyone seated undo and redo, not only themselves."`
	May        bool `json:"may" jsonschema_description:"Whether you may undo and redo here."`
	CanUndo    bool `json:"can_undo" jsonschema_description:"There is a move to undo."`
	CanRedo    bool `json:"can_redo" jsonschema_description:"A move was undone and can be made again. Any new move ends that."`
	BotWaiting bool `json:"bot_waiting" jsonschema_description:"A bot has a move, but waits after an undo until a person moves or POST /api/games/{game_id}/resume."`
}

func newUndoRow( game *models.Game , me uint64 ) ( row undoRow ) {
	row = undoRow{ Everyone: game.UndoAll , May: game.MayUndo( me ) , CanUndo: game.CanUndo() , CanRedo: game.CanRedo() , BotWaiting: game.BotWaiting() }
	return
}

// @route("POST /api/games/{game_id}/undo", summary="Undo the latest move",
//     tag="Games", errors=(403, 404, 409),
//     description="Puts the game back to before its latest move, whoever made it, a bot included. The host may, and everyone seated "
//         "once the host allows it (POST /api/games/{game_id}/undo-access). Bots then wait until a person moves or "
//         "POST /api/games/{game_id}/resume. Replies with your new view.",
//     mcp="undo_move",
// )
func ( handlers *Handlers ) undoMove( c fiber.Ctx , in *gameIDPath ) ( reply *gameStateReply , err error ) {
	reply , err = handlers.stepMoves( c , in.GameID , "move undone" , models.UndoMove )
	return
}

// @route("POST /api/games/{game_id}/redo", summary="Redo the move undone last",
//     tag="Games", errors=(403, 404, 409),
//     description="Makes the move the latest undo took back again, exactly as it was. Who may is as for undo. "
//         "Any new move in between ends what can be redone. Replies with your new view.",
//     mcp="redo_move",
// )
func ( handlers *Handlers ) redoMove( c fiber.Ctx , in *gameIDPath ) ( reply *gameStateReply , err error ) {
	reply , err = handlers.stepMoves( c , in.GameID , "move redone" , models.RedoMove )
	return
}

func ( handlers *Handlers ) stepMoves( c fiber.Ctx , game_id string , what string , step func( store *db.Store , game_id string , user_id uint64 , by string ) ( *models.Game , error ) ) ( reply *gameStateReply , err error ) {
	at , err := handlers.tableOf( c , game_id )
	if err != nil { return }
	game , err := step( at.store , game_id , at.me , security.UserFrom( c ).DisplayName )
	if err != nil {
		err = undoRefusal( err )
		return
	}
	state , err := game.Engine()
	if err != nil { return }
	handlers.audit( c , logs.KindAdmin , what , fiber.Map{ "game_id": game.ID } )
	handlers.gameChangedIn( at.scope , game.ID )
	reply = &gameStateReply{ Game: at.row( game ) , View: at.view( state ) }
	return
}

// @route("POST /api/games/{game_id}/resume", summary="Let the bots go on",
//     tag="Games", errors=(400, 404),
//     description="After an undo or a redo the bots wait, so they do not make the same move again at once. Anyone seated may let them go on.",
//     mcp="resume_bots",
// )
func ( handlers *Handlers ) resumeBots( c fiber.Ctx , in *gameIDPath ) ( reply *gameReply , err error ) {
	at , err := handlers.tableOf( c , in.GameID )
	if err != nil { return }
	game , err := models.ResumeBots( at.store , in.GameID , at.me )
	if err != nil {
		err = undoRefusal( err )
		return
	}
	handlers.gameChangedIn( at.scope , game.ID )
	handlers.kickBotsIn( at.scope , game )
	reply = &gameReply{ Game: at.row( game ) }
	return
}

type undoAccessRequest struct {
	gameIDPath
	Everyone bool `json:"everyone" jsonschema_description:"true lets everyone seated undo and redo; false keeps it to the host." error:"everyone must be true or false"`
}

// @route("POST /api/games/{game_id}/undo-access", summary="Choose who may undo",
//     tag="Games", errors=(403, 404),
//     description="The host lets everyone seated undo and redo moves, or keeps it to themselves, which is how a table starts. Can be changed at any time.",
//     mcp="set_undo_access",
// )
func ( handlers *Handlers ) setUndoAccess( c fiber.Ctx , in *undoAccessRequest ) ( reply *gameReply , err error ) {
	at , err := handlers.tableOf( c , in.GameID )
	if err != nil { return }
	game , err := models.SetUndoAll( at.store , in.GameID , at.me , in.Everyone )
	if err != nil {
		err = undoRefusal( err )
		return
	}
	handlers.audit( c , logs.KindAdmin , "undo access changed" , fiber.Map{ "game_id": game.ID , "everyone": in.Everyone } )
	handlers.gameChangedIn( at.scope , game.ID )
	reply = &gameReply{ Game: at.row( game ) }
	return
}

func undoRefusal( err error ) ( result error ) {
	switch {
	case errors.Is( err , models.ErrUndoNotAllowed ) , errors.Is( err , models.ErrNotHostUndo ):
		result = refuse( fiber.StatusForbidden , err.Error() )
	case errors.Is( err , models.ErrNothingToUndo ) , errors.Is( err , models.ErrNothingToRedo ):
		result = refuse( fiber.StatusConflict , err.Error() )
	default:
		result = historyRefusal( err )
	}
	return
}
