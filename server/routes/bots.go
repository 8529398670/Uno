package routes

import (
	sync "sync"
	time "time"

	fiber "github.com/gofiber/fiber/v3"

	engine "uno/server/engine"
	instances "uno/server/instances"
	logs "uno/server/logs"
	models "uno/server/models"
)

// Computer players: the host seats and unseats them in a lobby, and once a
// game is being played a runner makes their moves one at a time, a short
// pause apart, so the table can watch. The thinking is in server/engine
// (bot.go); this file only drives it.

// The wait before each computer move is the table's pace (models/pace.go),
// never under 150 ms, so a page watching bots stays inside the request limit.

// catchPause is the least a bot waits while somebody can be caught.
const catchPause = 2 * time.Second

// botRunners is which games have a runner going, at most one each. Game ids
// repeat across instances, so a runner is keyed by its instance's scope and
// the game's id together.
type botRunners struct {
	mu      sync.Mutex
	running map[ botRunnerKey ]bool
}

type botRunnerKey struct {
	scope   string
	game_id string
}

func ( runners *botRunners ) claim( scope string , game_id string ) ( claimed bool ) {
	runners.mu.Lock()
	defer runners.mu.Unlock()
	if runners.running == nil { runners.running = map[ botRunnerKey ]bool{} }
	key := botRunnerKey{ scope: scope , game_id: game_id }
	if runners.running[ key ] { return }
	runners.running[ key ] = true
	claimed = true
	return
}

func ( runners *botRunners ) release( scope string , game_id string ) {
	runners.mu.Lock()
	defer runners.mu.Unlock()
	delete( runners.running , botRunnerKey{ scope: scope , game_id: game_id } )
}

// kickBotsIn starts the game's runner if a bot has a move and none is going.
// Every move, start and look at a table calls it, so a server restart or a
// lost runner is picked up by the next page that opens the game. The runner
// works in the instance the game is in, scope.
func ( handlers *Handlers ) kickBotsIn( scope string , game *models.Game ) {
	if scope == "" || scope == instances.ControlScope { return }
	if game == nil { return }
	if !game.BotDue() { return }
	if !handlers.bots.claim( scope , game.ID ) { return }
	go handlers.runBots( scope , game.ID )
}

// runBots outlives the request that started it, so it never keeps that
// request's store: it borrows the instance's database for each move and
// gives it back, so an instance being archived or restored stops it.
func ( handlers *Handlers ) runBots( scope string , game_id string ) {
	for {
		version , pause , due , err := handlers.botWait( scope , game_id )
		if err == nil && due == false { break }
		if err == nil {
			time.Sleep( pause )
			// Someone moved meanwhile: their move stays up its full time too.
			now , _ , _ , now_err := handlers.botWait( scope , game_id )
			if now_err == nil && now != version { continue }
		}
		moved := false
		if err == nil { moved , err = handlers.botStep( scope , game_id ) }
		if err != nil {
			handlers.botFault( scope , game_id , err )
			break
		}
		if !moved { break }
		handlers.gameChangedIn( scope , game_id )
	}
	handlers.bots.release( scope , game_id )
	// A move that landed between the last step and the release is caught here.
	handlers.rekickBots( scope , game_id )
}

// rekickBots looks at the game as it is now and starts its runner if needed.
func ( handlers *Handlers ) rekickBots( scope string , game_id string ) {
	store , give_back , err := handlers.Instances.Acquire( scope )
	if err != nil { return }
	game , err := models.GetGame( store , game_id )
	give_back()
	if err == nil { handlers.kickBotsIn( scope , game ) }
}

// botWait is whether the game has a computer move to make now, how long to
// wait before it, and the version of the game that goes for.
func ( handlers *Handlers ) botWait( scope string , game_id string ) ( version int , pause time.Duration , due bool , err error ) {
	store , give_back , err := handlers.Instances.Acquire( scope )
	if err != nil { return }
	defer give_back()
	game , err := models.GetGame( store , game_id )
	if err != nil { return }
	if state , state_err := game.Engine(); state_err == nil { version = state.Version }
	due = game.BotDue()
	pause = game.BotPause()
	// People get a moment to call UNO, or to catch somebody who has not,
	// before a bot does or play goes on.
	if game.CatchOpen() { pause = max( pause , catchPause ) }
	return
}

// botStep makes one bot move in scope's database.
func ( handlers *Handlers ) botStep( scope string , game_id string ) ( moved bool , err error ) {
	store , give_back , err := handlers.Instances.Acquire( scope )
	if err != nil { return }
	defer give_back()
	_ , moved , err = models.BotStep( store , game_id )
	return
}

func ( handlers *Handlers ) botFault( scope string , game_id string , err error ) {
	if handlers.Logs.Enabled() == false { return }
	handlers.Logs.Log( logs.Entry{
		Kind: logs.KindSystem , Level: logs.LevelError , Msg: "bot move failed",
		Detail: map[ string ]any{ "game_id": game_id , "error": err.Error() },
		Scope: scope,
	} )
}

type addBotRequest struct {
	gameIDPath
	Level string `json:"level,omitempty" jsonschema:"enum=easy,enum=normal,enum=hard,default=normal" jsonschema_description:"How well it plays. Default normal." error:"level must be easy, normal or hard"`
}

type botRequest struct {
	gameIDPath
	UserID uint64 `json:"user_id" jsonschema:"minimum=1" jsonschema_description:"The bot's user_id, from the game's seats (seats with bot true)." error:"user_id must name a bot seat"`
}

// @route("POST /api/games/{game_id}/bots/add", summary="Add a bot",
//     tag="Games", errors=(403, 404, 409),
//     description="The host seats a computer player in a game that has not started. It sees only its own cards.",
//     mcp="add_bot",
// )
func ( handlers *Handlers ) addBot( c fiber.Ctx , in *addBotRequest ) ( reply *gameReply , err error ) {
	at , err := handlers.tableOf( c , in.GameID )
	if err != nil { return }
	level := in.Level
	if level == "" { level = engine.LevelNormal }
	game , err := models.AddBot( at.store , in.GameID , at.me , level )
	if err != nil {
		err = gameRefusal( err )
		return
	}
	handlers.audit( c , logs.KindAdmin , "bot added" , fiber.Map{ "game_id": game.ID } )
	handlers.gameChangedIn( at.scope , game.ID )
	reply = &gameReply{ Game: at.row( game ) }
	return
}

// @route("POST /api/games/{game_id}/bots/remove", summary="Remove a bot",
//     tag="Games", errors=(400, 403, 404, 409),
//     description="The host takes a computer player's seat away in a game that has not started.",
//     mcp="remove_bot",
// )
func ( handlers *Handlers ) removeBot( c fiber.Ctx , in *botRequest ) ( reply *gameReply , err error ) {
	at , err := handlers.tableOf( c , in.GameID )
	if err != nil { return }
	game , err := models.RemoveBot( at.store , in.GameID , at.me , in.UserID )
	if err != nil {
		err = gameRefusal( err )
		return
	}
	handlers.audit( c , logs.KindAdmin , "bot removed" , fiber.Map{ "game_id": game.ID , "bot": in.UserID } )
	handlers.gameChangedIn( at.scope , game.ID )
	reply = &gameReply{ Game: at.row( game ) }
	return
}
