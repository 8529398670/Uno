package routes

import (
	errors "errors"

	fiber "github.com/gofiber/fiber/v3"

	logs "uno/server/logs"
	models "uno/server/models"
	security "uno/server/security"
)

// How long each move stays up before a computer player's next one
// (models/pace.go): the account's default for the tables it opens, and each
// table's own, which its host may change at any time. And autoplay, a
// person's own option at a table.

type setPaceRequest struct {
	PaceMs int `json:"pace_ms" jsonschema:"enum=0,enum=300,enum=500,enum=800,enum=1100,enum=1500,enum=2000,enum=2500,enum=3000,enum=4000,enum=5000" jsonschema_description:"The pace of the tables you open, in milliseconds; 0 is instant." error:"pace_ms must be one of the paces offered, 0 to 5000"`
}

type setPaceReply struct {
	Ok     bool `json:"ok"`
	PaceMs int  `json:"pace_ms"`
}

// @route("POST /api/account/pace", summary="Set your default pace",
//     tag="Account", errors=(400,),
//     description="The pace a table you open starts with: how long each move stays up before a bot, or a seat on autoplay, makes the next. "
//         "Tables already open keep theirs (POST /api/games/{game_id}/pace). 2000 for someone who never chose.",
//     mcp="set_play_pace",
// )
func ( handlers *Handlers ) setMyPace( c fiber.Ctx , in *setPaceRequest ) ( reply *setPaceReply , err error ) {
	user := security.UserFrom( c )
	if err = models.SetAccountPace( handlers.store( c ) , user.ID , in.PaceMs ); err != nil {
		if errors.Is( err , models.ErrBadPace ) { err = refuse( fiber.StatusBadRequest , err.Error() ) }
		return
	}
	reply = &setPaceReply{ Ok: true , PaceMs: in.PaceMs }
	return
}

type gamePaceRequest struct {
	gameIDPath
	PaceMs int `json:"pace_ms" jsonschema:"enum=0,enum=300,enum=500,enum=800,enum=1100,enum=1500,enum=2000,enum=2500,enum=3000,enum=4000,enum=5000" jsonschema_description:"How long each move stays up before a computer player's next one, in milliseconds; 0 is instant." error:"pace_ms must be one of the paces offered, 0 to 5000"`
}

// @route("POST /api/games/{game_id}/pace", summary="Set a table's pace",
//     tag="Games", errors=(400, 403, 404),
//     description="The host, or an admin, chooses how long each move stays up before a bot, or a seat on autoplay, makes the next. "
//         "Can be changed at any time, also while playing.",
//     mcp="set_game_pace",
// )
func ( handlers *Handlers ) setGamePace( c fiber.Ctx , in *gamePaceRequest ) ( reply *gameReply , err error ) {
	at , err := handlers.tableOf( c , in.GameID )
	if err != nil { return }
	game , err := models.SetGamePace( at.store , in.GameID , at.me , at.admin , in.PaceMs )
	if err != nil {
		switch {
		case errors.Is( err , models.ErrBadPace ):
			err = refuse( fiber.StatusBadRequest , err.Error() )
		case errors.Is( err , models.ErrNotHostPace ):
			err = refuse( fiber.StatusForbidden , err.Error() )
		default:
			err = gameRefusal( err )
		}
		return
	}
	handlers.audit( c , logs.KindAdmin , "table pace changed" , fiber.Map{ "game_id": game.ID , "pace_ms": in.PaceMs } )
	handlers.gameChangedIn( at.scope , game.ID )
	reply = &gameReply{ Game: at.row( game ) }
	return
}

type seatOptionsRequest struct {
	gameIDPath
	Autoplay bool `json:"autoplay" jsonschema_description:"true has the strongest bot play your seat for you until you turn it off; your hand stays yours to see. Only in a game being played." error:"autoplay must be true or false"`
}

// @route("POST /api/games/{game_id}/seat", summary="Your options at a table",
//     tag="Games", errors=(400, 404, 409),
//     description="Turn autoplay on or off for your own seat. "
//         "Autoplay is a move of its own in the log. Replies with your new view.",
//     mcp="set_seat_options",
// )
func ( handlers *Handlers ) setSeatOptions( c fiber.Ctx , in *seatOptionsRequest ) ( reply *gameStateReply , err error ) {
	at , err := handlers.tableOf( c , in.GameID )
	if err != nil { return }
	game , err := models.SetAutoplay( at.store , in.GameID , at.me , in.Autoplay )
	if err != nil {
		err = gameRefusal( err )
		return
	}
	handlers.audit( c , logs.KindAdmin , "autoplay changed" , fiber.Map{ "game_id": game.ID , "on": in.Autoplay } )
	handlers.gameChangedIn( at.scope , game.ID )
	handlers.kickBotsIn( at.scope , game )
	reply = &gameStateReply{ Game: at.row( game ) }
	if state , state_err := game.Engine(); state_err == nil {
		reply.View = at.view( state )
	}
	return
}
