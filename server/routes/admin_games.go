package routes

import (
	time "time"

	fiber "github.com/gofiber/fiber/v3"

	logs "uno/server/logs"
	models "uno/server/models"
	security "uno/server/security"
)

// Admin tools for game tables: every game with where it has got to, ending
// or deleting one whoever hosts it, and handing a seat of a game being played
// to a bot and back.

type adminGameRow struct {
	gameRow
	Version    int       `json:"version" jsonschema_description:"The rules state's version: 0 until the game starts."`
	Round      int       `json:"round" jsonschema_description:"The round being played: 0 until the game starts."`
	Phase      string    `json:"phase" jsonschema_description:"What the game is waiting for (play, drawn, answer, color, round_over, finished), or empty before it starts."`
	Actor      int       `json:"actor" jsonschema_description:"The seat that has to act now, or -1 before the game starts."`
	LastMoveAt time.Time `json:"last_move_at" jsonschema_description:"When the game last changed."`
}

func ( adminGameRow ) APIName() ( name string ) { name = "AdminGame"; return }

type adminGamesReply struct {
	Games []adminGameRow `json:"games"`
	Paged
}

// @route("GET /api/admin/games", summary="List every game with its progress",
//     tag="Admin", role=ADMIN,
//     description="Every game table, newest first, a page at a time: the same rows as GET /api/games, with "
//         "the state version, round, phase, the seat that has to act and when the game last changed.",
//     mcp="admin_list_games", read_only=True,
// )
func ( handlers *Handlers ) adminListGames( c fiber.Ctx , in *Page ) ( reply *adminGamesReply , err error ) {
	games , err := handlers.gamesSeen( c , true )
	if err != nil { return }
	page , paged := cutPage( games , *in )
	reply = &adminGamesReply{ Paged: paged , Games: make( []adminGameRow , 0 , len( page ) ) }
	for _ , seen := range page {
		game := seen.game
		row := adminGameRow{ gameRow: seen.at.row( game ) , Actor: -1 , LastMoveAt: game.UpdatedAt }
		if state , state_err := game.Engine(); state_err == nil {
			row.Version , row.Round , row.Phase , row.Actor = state.Version , state.Round , state.Phase , state.Turn
		}
		reply.Games = append( reply.Games , row )
	}
	return
}

// @route("POST /api/admin/games/{game_id}/end", summary="End any game",
//     tag="Admin", role=ADMIN, errors=(404, 409),
//     description="Stops a game being played, whoever hosts it. It is kept as finished with no winner.",
//     mcp="admin_end_game",
// )
func ( handlers *Handlers ) adminEndGame( c fiber.Ctx , in *gameIDPath ) ( reply *gameReply , err error ) {
	at , err := handlers.adminTableOf( c , in.GameID )
	if err != nil { return }
	game , err := models.AdminEndGame( at.store , in.GameID )
	if err != nil {
		err = gameRefusal( err )
		return
	}
	handlers.audit( c , logs.KindAdmin , "game ended by admin" , fiber.Map{ "game_id": game.ID } )
	handlers.gameChangedIn( at.scope , game.ID )
	reply = &gameReply{ Game: at.row( game ) }
	return
}

// @route("DELETE /api/admin/games/{game_id}", summary="Delete any game",
//     tag="Admin", role=ADMIN, errors=(404,),
//     description="Removes a game in any status, with its history and its chat, for everyone. POST /api/games/{game_id}/restore puts it back within 10 minutes.",
//     mcp="admin_delete_game", destructive=True,
// )
func ( handlers *Handlers ) adminDeleteGame( c fiber.Ctx , in *gameIDPath ) ( reply *deleteGameReply , err error ) {
	at , err := handlers.adminTableOf( c , in.GameID )
	if err != nil { return }
	if err = models.AdminDeleteGame( at.store , in.GameID , at.me ); err != nil {
		err = gameRefusal( err )
		return
	}
	handlers.audit( c , logs.KindAdmin , "game deleted by admin" , fiber.Map{ "game_id": in.GameID } )
	handlers.gameChangedIn( at.scope , in.GameID )
	reply = &deleteGameReply{ Ok: true }
	return
}

// adminGameReply is the admin's own view of a game just changed.
func adminGameReply( at *place , game *models.Game ) ( reply *gameStateReply , err error ) {
	state , err := game.Engine()
	if err != nil { return }
	reply = &gameStateReply{ Game: at.row( game ) , View: at.view( state ) }
	return
}

// canReturn refuses giving a seat back to someone who is not here any more.
func ( handlers *Handlers ) canReturn( at *place , game_id string , seat int ) ( err error ) {
	game , err := models.GetGame( at.store , game_id )
	if err != nil || seat < 0 || seat >= len( game.Seats ) || models.LinkedNumber( game.Seats[ seat ].Human ) == 0 { return }
	if _ , find_err := handlers.accountIn( at.scope , at.store , game.Seats[ seat ].Human ); find_err != nil { err = models.ErrHumanGone }
	return
}

type adminSeatRequest struct {
	gameIDPath
	Seat int   `json:"seat" path:"seat" jsonschema:"minimum=0" jsonschema_description:"The seat: an index into the game's seats." error:"seat must be 0 or more"`
	Bot  *bool `json:"bot" jsonschema_description:"true hands the seat to a bot; false gives it back to the person it was taken from." error:"bot must be true or false"`
}

// @route("POST /api/admin/games/{game_id}/seats/{seat}", summary="Hand a seat to a bot, or back",
//     tag="Admin", role=ADMIN, errors=(400, 404, 409),
//     description="In a game being played, bot true has a bot play the seat from now on (the person is "
//         "remembered and sees the table as a spectator), and bot false gives it back. A seat that was a bot's "
//         "from the start cannot be given back. Recorded as one more version.",
//     mcp="admin_seat_bot",
// )
func ( handlers *Handlers ) adminSeatBot( c fiber.Ctx , in *adminSeatRequest ) ( reply *gameStateReply , err error ) {
	at , err := handlers.adminTableOf( c , in.GameID )
	if err != nil { return }
	if in.Bot == nil {
		err = refuse( fiber.StatusBadRequest , "bot must be true or false" )
		return
	}
	user := security.UserFrom( c )
	if *in.Bot == false {
		// Someone whose instance is no longer linked has no way to play.
		if err = handlers.canReturn( at , in.GameID , in.Seat ); err != nil {
			err = gameRefusal( err )
			return
		}
	}
	game , err := models.AdminSeatBot( at.store , in.GameID , in.Seat , *in.Bot , user.DisplayName )
	if err != nil {
		err = gameRefusal( err )
		return
	}
	handlers.audit( c , logs.KindAdmin , "seat handed over by admin" , fiber.Map{ "game_id": game.ID , "seat": in.Seat , "bot": *in.Bot } )
	handlers.gameChangedIn( at.scope , game.ID )
	handlers.kickBotsIn( at.scope , game )
	reply , err = adminGameReply( at , game )
	return
}

