package engine

import (
	fmt "fmt"
	math "math"
	rand "math/rand/v2"
	runtime "runtime"
	sync "sync"
)

// The arena plays bots against each other with nobody watching, for two
// things: to see which level is better, and to check after every move that
// the rules hold together (Check). Run it with scripts/arena.sh.

// ArenaConfig is one run: Levels takes the seats in turn, moving round by one
// every game so nobody always goes first.
type ArenaConfig struct {
	Levels  []string
	Options Options
	Games   int
	Seed    uint64
}

// ArenaResult is a finished run. Wins is by position in Levels.
type ArenaResult struct {
	Games    int
	Wins     []int
	Rounds   int
	Moves    int
	Longest  int
	Refusals int
	Blocked  int
	Faults   []string
}

// arenaMoveLimit stops a game that has gone on far too long.
const arenaMoveLimit = 200000

// Check is what must be true of a state between any two moves: every card in
// exactly one place, and somebody able to move.
func Check( state *State ) ( err error ) {
	seen := map[string]bool{}
	count := func( cards []string ) {
		for _ , card := range cards {
			if seen[ card ] { err = fmt.Errorf( "%s is in two places" , card ) }
			seen[ card ] = true
		}
	}
	count( state.Deck )
	count( state.Discard )
	for _ , player := range state.Players { count( player.Hand ) }
	switch {
	case err != nil:
	case len( seen ) != DeckSize: err = fmt.Errorf( "%d cards, not %d" , len( seen ) , DeckSize )
	case state.Phase == PhaseAnswer && ( state.Pending == 0 || state.PendingBy == NoSeat ): err = fmt.Errorf( "an answer to nothing" )
	case state.Phase != PhaseAnswer && ( state.Pending != 0 || state.PendingBy != NoSeat ): err = fmt.Errorf( "draw cards left waiting in %s" , state.Phase )
	case state.Phase == PhaseDrawn && state.Drawn == "": err = fmt.Errorf( "no card was drawn" )
	case state.Phase != PhaseColor && !ValidColor( state.Color ): err = fmt.Errorf( "no color to follow" )
	case state.Exposed != NoSeat && len( state.Players[ state.Exposed ].Hand ) != 1: err = fmt.Errorf( "the seat to catch does not hold one card" )
	case state.Phase == PhaseFinished || state.Phase == PhaseRoundOver:
	default:
		legal := state.ViewFor( state.Turn ).Legal
		if len( legal.Cards ) == 0 && !legal.Draw && !legal.Pass && !legal.Accept && !legal.Color { err = fmt.Errorf( "nobody can move in %s" , state.Phase ) }
		for seat , player := range state.Players {
			if len( player.Hand ) == 0 { err = fmt.Errorf( "seat %d has no cards and the round goes on" , seat ) }
		}
	}
	return
}

// Arena plays a run, its games spread over the processors.
func Arena( config ArenaConfig ) ( result ArenaResult ) {
	result.Games , result.Wins = config.Games , make( []int , len( config.Levels ) )
	var mu sync.Mutex
	var wait sync.WaitGroup
	next := make( chan int )
	for worker := 0; worker < runtime.NumCPU(); worker++ {
		wait.Add( 1 )
		go func() {
			defer wait.Done()
			for game := range next {
				one := arenaGame( config , game )
				mu.Lock()
				for index := range one.Wins { result.Wins[ index ] += one.Wins[ index ] }
				result.Rounds , result.Moves , result.Longest = result.Rounds + one.Rounds , result.Moves + one.Moves , max( result.Longest , one.Moves )
				result.Refusals , result.Blocked , result.Faults = result.Refusals + one.Refusals , result.Blocked + one.Blocked , append( result.Faults , one.Faults... )
				mu.Unlock()
			}
		}()
	}
	for game := 0; game < config.Games; game++ { next <- game }
	close( next )
	wait.Wait()
	return
}

func arenaGame( config ArenaConfig , game int ) ( result ArenaResult ) {
	seed , count := config.Seed + uint64( game ) , len( config.Levels )
	rng := rand.New( rand.NewPCG( seed , seed ^ 0x9e3779b97f4a7c15 ) )
	result.Wins = make( []int , count )
	seats , bots := make( []SeatInfo , count ) , make( []bool , count )
	for index := range seats {
		level := config.Levels[ ( index + game ) % count ]
		seats[ index ] , bots[ index ] = SeatInfo{ UserID: uint64( index + 1 ) , Name: level , Color: index , Bot: true , Level: level } , true
	}
	state := New( rng , seats , config.Options )
	fault := func( what string ) {
		result.Faults = append( result.Faults , fmt.Sprintf( "game %d (seed %d), version %d: %s" , game , seed , state.Version , what ) )
	}
	for state.Phase != PhaseFinished {
		if err := Check( state ); err != nil {
			fault( err.Error() )
			return
		}
		if result.Moves >= arenaMoveLimit {
			fault( "the game does not end" )
			return
		}
		seat , action , ok := BotNext( state , bots )
		if !ok {
			fault( "no bot has a move" )
			return
		}
		if err := Apply( state , rng , seat , action ); err != nil {
			result.Refusals++
			if err = Apply( state , rng , state.Turn , BotFallback( state , state.Turn ) ); err != nil {
				fault( err.Error() )
				return
			}
		}
		for _ , entry := range state.Log {
			if entry.Kind == "blocked" && entry.V == state.Version { result.Blocked++ }
		}
		result.Moves++
	}
	result.Rounds = state.Round
	result.Wins[ ( state.Winner + game ) % count ]++
	return
}

// Margin is half the 95% interval of a win rate.
func Margin( wins int , games int ) ( margin float64 ) {
	rate := float64( wins ) / float64( games )
	margin = 1.96 * math.Sqrt( rate * ( 1 - rate ) / float64( games ) )
	return
}
