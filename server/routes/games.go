package routes

import (
	errors "errors"
	sort "sort"
	time "time"

	fiber "github.com/gofiber/fiber/v3"

	apidoc "uno/server/apidoc"
	db "uno/server/db"
	engine "uno/server/engine"
	logs "uno/server/logs"
	models "uno/server/models"
	security "uno/server/security"
	stream "uno/server/stream"
)

// The game tables: a lobby anyone signed in can open, join and leave, the
// host starting play, each seat's view of the game and its moves, and a
// stream that tells open pages a table changed. The rules are in
// server/engine; the state lives in Game.State and never leaves the server
// whole, only as one seat's view.

type gameIDPath struct {
	GameID string `json:"game_id" path:"game_id" jsonschema_description:"The game's id, from GET /api/games."`
}

type gameRow struct {
	ID         string        `json:"id"`
	Name       string        `json:"name"`
	HostID     uint64        `json:"host_id"`
	MaxPlayers int           `json:"max_players"`
	Status     string        `json:"status" jsonschema:"enum=lobby,enum=playing,enum=finished"`
	Seats      []models.Seat `json:"seats"`
	Options    engine.Options `json:"options" jsonschema_description:"The rules this table plays by."`
	Undo       undoRow       `json:"undo" jsonschema_description:"Undoing and redoing moves at this table."`
	PaceMs     int           `json:"pace_ms" jsonschema_description:"How long each move stays up before a computer player's next one, in milliseconds (POST /api/games/{game_id}/pace)."`
	MayAdmin   bool          `json:"may_admin" jsonschema_description:"Whether you have an admin's powers at this table."`
	CreatedAt  time.Time     `json:"created_at"`
	UpdatedAt  time.Time     `json:"updated_at"`
}

func ( gameRow ) APIName() ( name string ) { name = "Game"; return }

func newGameRow( game *models.Game ) ( row gameRow ) {
	row = gameRow{
		ID: game.ID , Name: game.Name , HostID: game.HostID , MaxPlayers: game.MaxPlayers,
		Status: game.Status , Seats: game.Seats , Options: game.Rules() , PaceMs: game.Pace() , CreatedAt: game.CreatedAt , UpdatedAt: game.UpdatedAt,
	}
	if row.Seats == nil { row.Seats = []models.Seat{} }
	return
}

// gameRefusal maps a model error to what the caller is told.
func gameRefusal( err error ) ( result error ) {
	switch {
	case errors.Is( err , db.ErrNotFound ):
		result = refuse( fiber.StatusNotFound , "no such game" )
	case errors.Is( err , models.ErrGameFull ) , errors.Is( err , models.ErrGameStarted ) , errors.Is( err , models.ErrAlreadyInGame ):
		result = refuse( fiber.StatusConflict , err.Error() )
	case errors.Is( err , models.ErrNotInGame ) , errors.Is( err , models.ErrTooFewPlayers ) , errors.Is( err , models.ErrNoSuchBot ) , errors.Is( err , models.ErrNoSuchSeat ) , errors.Is( err , models.ErrBadLevel ):
		result = refuse( fiber.StatusBadRequest , err.Error() )
	case errors.Is( err , models.ErrNotHost ) , errors.Is( err , models.ErrNotHostEnd ) , errors.Is( err , models.ErrNotHostBots ) , errors.Is( err , models.ErrNotHostSeat ):
		result = refuse( fiber.StatusForbidden , err.Error() )
	case errors.Is( err , models.ErrNotPlaying ) , errors.Is( err , models.ErrSeatIsBot ),
		errors.Is( err , models.ErrSeatIsHuman ) , errors.Is( err , models.ErrNoHuman ) , errors.Is( err , models.ErrHumanGone ) , engine.IsRule( err ):
		result = refuse( fiber.StatusConflict , err.Error() )
	default:
		result = err
	}
	return
}

// gameChangedIn tells every open games page to look at a game of scope's
// instance again: that instance's pages and those of the ones it plays with.
// Pages of other instances never hear of it.
func ( handlers *Handlers ) gameChangedIn( scope string , game_id string ) {
	if handlers.GameStreams == nil || scope == "" { return }
	handlers.GameStreams.Publish( scope , "game" , game_id )
	for _ , there := range handlers.linkedTo( scope ) { handlers.GameStreams.Publish( there.IID , "game" , game_id ) }
}

// gamesSeen is every game the caller sees, newest first, with the place each
// is in. admin leaves out the places they are no admin in.
func ( handlers *Handlers ) gamesSeen( c fiber.Ctx , admin bool ) ( games []seenGame , err error ) {
	for _ , at := range handlers.everywhere( c ) {
		if admin && at.admin == false { continue }
		listed , list_err := models.ListGames( at.store )
		if list_err != nil {
			err = list_err
			return
		}
		for _ , game := range listed { games = append( games , seenGame{ at: at , game: game } ) }
	}
	sort.SliceStable( games , func( i int , j int ) bool { return games[ i ].game.CreatedAt.After( games[ j ].game.CreatedAt ) } )
	return
}

type seenGame struct {
	at   *place
	game *models.Game
}

type listGamesReply struct {
	Games []gameRow `json:"games"`
	Paged
}

// @route("GET /api/games", summary="List games",
//     tag="Games",
//     description="Every game table, newest first, a page at a time.",
//     mcp="list_games", read_only=True,
// )
func ( handlers *Handlers ) listGames( c fiber.Ctx , in *Page ) ( reply *listGamesReply , err error ) {
	games , err := handlers.gamesSeen( c , false )
	if err != nil { return }
	rows := make( []gameRow , 0 , len( games ) )
	for _ , seen := range games { rows = append( rows , seen.at.row( seen.game ) ) }
	reply = &listGamesReply{}
	reply.Games , reply.Paged = cutPage( rows , *in )
	return
}

type createGameRequest struct {
	Name       string `json:"name" jsonschema:"minLength=1,maxLength=80" jsonschema_description:"1-80 characters." error:"name must be 1-80 characters"`
	MaxPlayers int    `json:"max_players,omitempty" jsonschema:"minimum=2,maximum=10,default=4" jsonschema_description:"Seats at the table, 2-10. Default 4." error:"max_players must be 2-10"`
	Target     *int   `json:"target,omitempty" jsonschema:"enum=0,enum=200,enum=500,default=500" jsonschema_description:"The points that win the game. 0 plays a single round. Default 500." error:"target must be 0, 200 or 500"`
	Stacking   bool   `json:"stacking,omitempty" jsonschema_description:"House rule: a +2 may be answered with a +2 and a +4 with a +4, and the next player faces the whole pile."`
	SevenZero  bool   `json:"seven_zero,omitempty" jsonschema_description:"House rule: a 7 swaps hands with a player you name, and a 0 passes every hand along in the direction of play."`
	JumpIn     bool   `json:"jump_in,omitempty" jsonschema_description:"House rule: a card with the same color and face as the top one may be played out of turn, and play goes on from there."`
	DrawUntil  bool   `json:"draw_until,omitempty" jsonschema_description:"House rule: drawing goes on until a card can be played."`
	AutoUno    bool   `json:"auto_uno,omitempty" jsonschema_description:"UNO is called for everybody and nobody can be caught."`
	PaceMs     *int   `json:"pace_ms,omitempty" jsonschema:"enum=0,enum=300,enum=500,enum=800,enum=1100,enum=1500,enum=2000,enum=2500,enum=3000,enum=4000,enum=5000" jsonschema_description:"How long each move stays up before a computer player's next one, in milliseconds. Default: your account's (POST /api/account/pace)." error:"pace_ms must be one of the paces offered, 0 to 5000"`
}

type gameReply struct {
	Game gameRow `json:"game"`
}

// @route("POST /api/games", summary="Create a game",
//     tag="Games", status=201,
//     description="Opens a lobby with you in the first seat.",
//     mcp="create_game",
// )
func ( handlers *Handlers ) createGame( c fiber.Ctx , in *createGameRequest ) ( reply *gameReply , err error ) {
	max_players := in.MaxPlayers
	if max_players == 0 { max_players = 4 }
	user := security.UserFrom( c )
	options := engine.DefaultOptions()
	if in.Target != nil { options.Target = *in.Target }
	options.Stacking , options.SevenZero , options.JumpIn = in.Stacking , in.SevenZero , in.JumpIn
	options.DrawUntil , options.AutoUno = in.DrawUntil , in.AutoUno
	pace_ms := models.AccountPace( user )
	if in.PaceMs != nil { pace_ms = *in.PaceMs }
	game , err := models.CreateGame( handlers.store( c ) , in.Name , max_players , options , pace_ms , user.ID , user.DisplayName )
	if errors.Is( err , models.ErrBadGameName ) || errors.Is( err , models.ErrBadPace ) {
		err = refuse( fiber.StatusBadRequest , err.Error() )
		return
	}
	if err != nil { return }
	handlers.audit( c , logs.KindAdmin , "game created" , fiber.Map{ "game_id": game.ID , "name": game.Name } )
	handlers.gameChangedIn( security.ScopeFrom( c ) , game.ID )
	reply = &gameReply{ Game: handlers.ours( c ).row( game ) }
	return
}

// @route("GET /api/games/{game_id}", summary="Get a game",
//     tag="Games", errors=(404,),
//     description="One table: its seats, status and host.",
//     mcp="get_game", read_only=True,
// )
func ( handlers *Handlers ) getGame( c fiber.Ctx , in *gameIDPath ) ( reply *gameReply , err error ) {
	at , err := handlers.tableOf( c , in.GameID )
	if err != nil { return }
	game , err := models.GetGame( at.store , in.GameID )
	if err != nil {
		err = gameRefusal( err )
		return
	}
	reply = &gameReply{ Game: at.row( game ) }
	return
}

// @route("POST /api/games/{game_id}/join", summary="Join a game",
//     tag="Games", errors=(404, 409),
//     description="Takes a free seat in a game that has not started.",
//     mcp="join_game",
// )
func ( handlers *Handlers ) joinGame( c fiber.Ctx , in *gameIDPath ) ( reply *gameReply , err error ) {
	// Not while who plays with whom is changing (relink).
	handlers.linking.RLock()
	defer handlers.linking.RUnlock()
	at , err := handlers.tableOf( c , in.GameID )
	if err != nil { return }
	user := security.UserFrom( c )
	game , err := models.JoinGame( at.store , in.GameID , at.me , user.DisplayName )
	if err != nil {
		err = gameRefusal( err )
		return
	}
	handlers.audit( c , logs.KindAdmin , "game joined" , fiber.Map{ "game_id": game.ID } )
	handlers.gameChangedIn( at.scope , game.ID )
	reply = &gameReply{ Game: at.row( game ) }
	return
}

type leaveGameReply struct {
	Ok      bool `json:"ok"`
	Deleted bool `json:"deleted" jsonschema_description:"True when you were the last player, which removes the game."`
}

// @route("POST /api/games/{game_id}/leave", summary="Leave a game",
//     tag="Games", errors=(404, 409),
//     description="Gives up your seat in a game that has not started. The last player leaving removes it.",
//     mcp="leave_game",
// )
func ( handlers *Handlers ) leaveGame( c fiber.Ctx , in *gameIDPath ) ( reply *leaveGameReply , err error ) {
	at , err := handlers.tableOf( c , in.GameID )
	if err != nil { return }
	_ , deleted , err := models.LeaveGame( at.store , in.GameID , at.me )
	if err != nil {
		err = gameRefusal( err )
		return
	}
	handlers.audit( c , logs.KindAdmin , "game left" , fiber.Map{ "game_id": in.GameID , "deleted": deleted } )
	handlers.gameChangedIn( at.scope , in.GameID )
	reply = &leaveGameReply{ Ok: true , Deleted: deleted }
	return
}

// @route("POST /api/games/{game_id}/start", summary="Start a game",
//     tag="Games", errors=(400, 403, 404, 409),
//     description="The host deals to the players seated now (2-10). Seats close.",
//     mcp="start_game",
// )
func ( handlers *Handlers ) startGame( c fiber.Ctx , in *gameIDPath ) ( reply *gameReply , err error ) {
	at , err := handlers.tableOf( c , in.GameID )
	if err != nil { return }
	game , err := models.StartGame( at.store , in.GameID , at.me )
	if err != nil {
		err = gameRefusal( err )
		return
	}
	handlers.audit( c , logs.KindAdmin , "game started" , fiber.Map{ "game_id": game.ID , "players": len( game.Seats ) } )
	handlers.gameChangedIn( at.scope , game.ID )
	handlers.kickBotsIn( at.scope , game )
	reply = &gameReply{ Game: at.row( game ) }
	return
}

type gameStateReply struct {
	Game gameRow     `json:"game"`
	View engine.View `json:"view" jsonschema_description:"The game as you may see it: your own hand, how many cards everybody else holds, the pile, the log, and under legal what you may do now."`
}

// @route("POST /api/games/{game_id}/end", summary="End a game",
//     tag="Games", errors=(403, 404, 409),
//     description="The host stops a game being played. It is kept as finished with no winner.",
//     mcp="end_game",
// )
func ( handlers *Handlers ) endGame( c fiber.Ctx , in *gameIDPath ) ( reply *gameReply , err error ) {
	at , err := handlers.tableOf( c , in.GameID )
	if err != nil { return }
	game , err := models.EndGame( at.store , in.GameID , at.me )
	if err != nil {
		err = gameRefusal( err )
		return
	}
	handlers.audit( c , logs.KindAdmin , "game ended" , fiber.Map{ "game_id": game.ID } )
	handlers.gameChangedIn( at.scope , game.ID )
	reply = &gameReply{ Game: at.row( game ) }
	return
}

type deleteGameReply struct {
	Ok bool `json:"ok"`
}

// @route("POST /api/games/{game_id}/delete", summary="Delete a game",
//     tag="Games", errors=(403, 404),
//     description="The host, or an admin, removes a game and its chat for everyone, in any status. restore_game puts it back within 10 minutes.",
//     mcp="delete_game", destructive=True,
// )
func ( handlers *Handlers ) deleteGame( c fiber.Ctx , in *gameIDPath ) ( reply *deleteGameReply , err error ) {
	at , err := handlers.tableOf( c , in.GameID )
	if err != nil { return }
	if err = models.DeleteGame( at.store , in.GameID , at.me , at.admin ); err != nil {
		err = gameRefusal( err )
		return
	}
	handlers.audit( c , logs.KindAdmin , "game deleted" , fiber.Map{ "game_id": in.GameID } )
	handlers.gameChangedIn( at.scope , in.GameID )
	reply = &deleteGameReply{ Ok: true }
	return
}

// @route("POST /api/games/{game_id}/restore", summary="Undo deleting a game",
//     tag="Games", errors=(403, 404, 409),
//     description="Puts back a game deleted in the last 10 minutes, as it was, with its history and chat. "
//         "Whoever deleted it, or an admin, may restore it.",
//     mcp="restore_game",
// )
func ( handlers *Handlers ) restoreGame( c fiber.Ctx , in *gameIDPath ) ( reply *gameReply , err error ) {
	at , err := handlers.tableOf( c , in.GameID )
	if err != nil { return }
	game , err := models.RestoreGame( at.store , in.GameID , at.me , at.admin )
	if err != nil {
		err = restoreRefusal( err )
		return
	}
	handlers.audit( c , logs.KindAdmin , "game restored" , fiber.Map{ "game_id": game.ID } )
	// Someone at it may have become a stranger while it was gone.
	if instance , ok := handlers.Instances.Get( at.scope ); ok {
		if err = handlers.removeStrangers( instance ); err != nil { return }
		if game , err = models.GetGame( at.store , in.GameID ); err != nil {
			err = gameRefusal( err )
			return
		}
	}
	handlers.gameChangedIn( at.scope , game.ID )
	reply = &gameReply{ Game: at.row( game ) }
	return
}

type renameGameRequest struct {
	gameIDPath
	Name string `json:"name" jsonschema:"minLength=1,maxLength=80" jsonschema_description:"The table's new name, 1-80 characters." error:"name must be 1-80 characters"`
}

// @route("POST /api/games/{game_id}/rename", summary="Rename a game",
//     tag="Games", errors=(400, 403, 404),
//     description="The host, or an admin, gives a table a new name.",
//     mcp="rename_game",
// )
func ( handlers *Handlers ) renameGame( c fiber.Ctx , in *renameGameRequest ) ( reply *gameReply , err error ) {
	at , err := handlers.tableOf( c , in.GameID )
	if err != nil { return }
	game , err := models.RenameGame( at.store , in.GameID , at.me , at.admin , in.Name )
	if errors.Is( err , models.ErrBadGameName ) {
		err = refuse( fiber.StatusBadRequest , err.Error() )
		return
	}
	if err != nil {
		err = gameRefusal( err )
		return
	}
	handlers.audit( c , logs.KindAdmin , "game renamed" , fiber.Map{ "game_id": game.ID , "name": game.Name } )
	handlers.gameChangedIn( at.scope , game.ID )
	reply = &gameReply{ Game: at.row( game ) }
	return
}

// @route("GET /api/games/{game_id}/state", summary="See a game being played",
//     tag="Games", errors=(404, 409),
//     description="Your view of a started game. A spectator sees everything public; a player also sees their own cards and legal moves.",
//     mcp="get_game_state", read_only=True,
// )
func ( handlers *Handlers ) gameState( c fiber.Ctx , in *gameIDPath ) ( reply *gameStateReply , err error ) {
	at , err := handlers.tableOf( c , in.GameID )
	if err != nil { return }
	game , err := models.GetGame( at.store , in.GameID )
	if err != nil {
		err = gameRefusal( err )
		return
	}
	state , err := game.Engine()
	if err != nil {
		err = gameRefusal( err )
		return
	}
	view := at.view( state )
	if security.ActorFrom( c ).Role == models.RoleViewer {
		// A viewer (a viewer account, or a view link to a player) sees the
		// seat's cards but has no moves: the table shows none to make. Bots
		// due a move are started by whoever looks next, but a viewer only
		// looks and never sets anything running.
		view.Legal = nil
	} else {
		handlers.kickBotsIn( at.scope , game )
	}
	reply = &gameStateReply{ Game: at.row( game ) , View: view }
	return
}

type gameActionRequest struct {
	gameIDPath
	Type   string `json:"type" jsonschema:"enum=play,enum=draw,enum=pass,enum=accept,enum=challenge,enum=color,enum=uno,enum=catch,enum=next_round" jsonschema_description:"The move; legal in your view says which are open. play: card, one of legal.cards; with a wild also color; with a 7 while legal.swap has seats also target. draw: take a card, when you cannot or will not play. pass: keep the card you just drew. accept: take the draw cards aimed at you. challenge: say the Wild +4 aimed at you was played while holding the color it replaced; if so its player takes the cards, if not you take 2 more. color: name the color for a wild turned up at the start. uno: call UNO late, before the next move. catch: catch the seat in exposed, who takes 2 cards. next_round: deal again after a round." error:"unknown move"`
	Card   string `json:"card,omitempty" jsonschema:"maxLength=3" jsonschema_description:"play: the card's id, from legal.cards."`
	Color  string `json:"color,omitempty" jsonschema:"enum=R,enum=Y,enum=G,enum=B" jsonschema_description:"play with a wild, and color: the color to follow." error:"color must be R, Y, G or B"`
	Target *int   `json:"target,omitempty" jsonschema:"minimum=0,maximum=9" jsonschema_description:"play with a 7 under the seven_zero rule: the seat to swap hands with, one of legal.swap."`
	Uno    bool   `json:"uno,omitempty" jsonschema_description:"play: call UNO along with it. Needed when it leaves you with one card (legal.call_uno), unless the table calls it for everybody."`
}

// @route("POST /api/games/{game_id}/act", summary="Make a move",
//     tag="Games", errors=(400, 404, 409),
//     description="One move in a game you are playing. A move the rules do not allow now answers 409 with the reason. Replies with your new view.",
//     mcp="game_move",
// )
func ( handlers *Handlers ) gameAction( c fiber.Ctx , in *gameActionRequest ) ( reply *gameStateReply , err error ) {
	at , err := handlers.tableOf( c , in.GameID )
	if err != nil { return }
	action := engine.Action{ Type: in.Type , Card: in.Card , Color: in.Color , Target: in.Target , Uno: in.Uno }
	game , state , err := models.PlayGame( at.store , in.GameID , at.me , action )
	if err != nil {
		err = gameRefusal( err )
		return
	}
	if game.Status == models.GameFinished {
		handlers.audit( c , logs.KindAdmin , "game finished" , fiber.Map{ "game_id": game.ID , "winner": state.Winner } )
	}
	handlers.gameChangedIn( at.scope , game.ID )
	handlers.kickBotsIn( at.scope , game )
	reply = &gameStateReply{ Game: at.row( game ) , View: at.view( state ) }
	return
}

// streamGames nudges open pages when any table changes: event "game", data
// the game's id. The page then reads that game the usual way.
//
// @route("GET /api/games/stream", summary="Game changes as they happen",
//     tag="Games", access=SESSION_ONLY, reply_type="text/event-stream",
// )
func ( handlers *Handlers ) streamGames( c fiber.Ctx , in *apidoc.None ) ( err error ) {
	credential , cookie_err := handlers.Guard.DecryptCookie( c.Cookies( handlers.cfg().SessionCookieName() ) )
	scope := security.ScopeFrom( c )
	if cookie_err != nil || handlers.GameStreams == nil || scope == "" {
		err = refuse( fiber.StatusNotFound , "not found" )
		return
	}
	err = stream.Serve( c , handlers.GameStreams.For( scope ) , func() bool {
		return handlers.Guard.StillSignedInAs( credential )
	} )
	return
}

type hostSeatRequest struct {
	gameIDPath
	Seat int  `json:"seat" jsonschema:"minimum=0,maximum=9" jsonschema_description:"The seat, from 0." error:"seat must name a seat"`
	Bot  bool `json:"bot" jsonschema_description:"true hands the seat to a bot; false gives it back to the person it was taken from." error:"bot must be true or false"`
}

// @route("POST /api/games/{game_id}/seat-bot", summary="Hand a player's seat to a bot",
//     tag="Games", errors=(400, 403, 404, 409),
//     description="The host has a bot play on for somebody who has gone away, or gives them their seat back.",
//     mcp="set_seat_bot",
// )
func ( handlers *Handlers ) hostSeatBot( c fiber.Ctx , in *hostSeatRequest ) ( reply *gameReply , err error ) {
	at , err := handlers.tableOf( c , in.GameID )
	if err != nil { return }
	if in.Bot == false {
		if err = handlers.canReturn( at , in.GameID , in.Seat ); err != nil {
			err = gameRefusal( err )
			return
		}
	}
	game , err := models.HostSeatBot( at.store , in.GameID , at.me , in.Seat , in.Bot , security.UserFrom( c ).DisplayName )
	if err != nil {
		err = gameRefusal( err )
		return
	}
	handlers.audit( c , logs.KindAdmin , "seat handed over" , fiber.Map{ "game_id": game.ID , "seat": in.Seat , "bot": in.Bot } )
	handlers.gameChangedIn( at.scope , game.ID )
	handlers.kickBotsIn( at.scope , game )
	reply = &gameReply{ Game: at.row( game ) }
	return
}
