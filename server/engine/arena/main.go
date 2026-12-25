// Command arena plays bot levels against each other and checks the rules
// after every move. Run it with scripts/arena.sh.
package main

import (
	flag "flag"
	fmt "fmt"
	os "os"
	strings "strings"
	time "time"

	engine "uno/server/engine"
)

func main() {
	levels := flag.String( "levels" , "hard,normal,easy" , "the level in each seat, separated by commas" )
	games := flag.Int( "games" , 2000 , "games to play (for each mix with -all)" )
	target := flag.Int( "target" , 0 , "points to play to: 0 (one round), 200 or 500" )
	seed := flag.Uint64( "seed" , 1 , "the first game's seed" )
	rules := flag.String( "rules" , "" , "house rules: stacking, seven_zero, jump_in, draw_until, auto_uno" )
	all := flag.Bool( "all" , false , "every mix of house rules at every table size, bots of all levels" )
	flag.Parse()

	failed := false
	if *all {
		for mix := 0; mix < 32; mix++ {
			total , begun := engine.ArenaResult{} , time.Now()
			for seats := engine.MinPlayers; seats <= engine.MaxPlayers; seats++ {
				names := make( []string , seats )
				for index := range names { names[ index ] = []string{ engine.LevelHard , engine.LevelNormal , engine.LevelEasy }[ index % 3 ] }
				one := engine.Arena( engine.ArenaConfig{ Levels: names , Options: mixOf( mix , *target ) , Games: *games , Seed: *seed } )
				total.Games , total.Moves , total.Longest = total.Games + one.Games , total.Moves + one.Moves , max( total.Longest , one.Longest )
				total.Refusals , total.Blocked , total.Faults = total.Refusals + one.Refusals , total.Blocked + one.Blocked , append( total.Faults , one.Faults... )
			}
			fmt.Printf( "%-55s %6d games %9d moves, longest %5d, blocked %d, refused %d, faults %d (%s)\n",
				strings.Join( namesOf( mix ) , "+" ) , total.Games , total.Moves , total.Longest , total.Blocked , total.Refusals , len( total.Faults ) , time.Since( begun ).Round( time.Millisecond ) )
			failed = report( total ) || failed
		}
	} else {
		mix := 0
		for index , name := range ruleNames {
			if strings.Contains( "," + *rules + "," , "," + name + "," ) { mix |= 1 << index }
		}
		seats := strings.Split( *levels , "," )
		for _ , level := range seats {
			if !engine.ValidLevel( level ) || len( seats ) < engine.MinPlayers || len( seats ) > engine.MaxPlayers {
				fmt.Fprintln( os.Stderr , "-levels takes 2 to 10 of easy, normal and hard" )
				os.Exit( 2 )
			}
		}
		result := engine.Arena( engine.ArenaConfig{ Levels: seats , Options: mixOf( mix , *target ) , Games: *games , Seed: *seed } )
		fmt.Printf( "%d games, %.1f rounds and %.0f moves each; an even share is %.1f%%\n" , result.Games , float64( result.Rounds ) / float64( result.Games ) , float64( result.Moves ) / float64( result.Games ) , 100 / float64( len( seats ) ) )
		for index , level := range seats {
			fmt.Printf( "  %-8s wins %5.1f%% +/- %.1f\n" , level , 100 * float64( result.Wins[ index ] ) / float64( result.Games ) , 100 * engine.Margin( result.Wins[ index ] , result.Games ) )
		}
		failed = report( result )
	}
	if failed { os.Exit( 1 ) }
}

var ruleNames = []string{ "stacking" , "seven_zero" , "jump_in" , "draw_until" , "auto_uno" }

func namesOf( mix int ) ( names []string ) {
	for index , name := range ruleNames {
		if mix & ( 1 << index ) != 0 { names = append( names , name ) }
	}
	if len( names ) == 0 { names = []string{ "official" } }
	return
}

func mixOf( mix int , target int ) ( options engine.Options ) {
	options = engine.Options{ Target: target , Stacking: mix & 1 != 0 , SevenZero: mix & 2 != 0 , JumpIn: mix & 4 != 0 , DrawUntil: mix & 8 != 0 , AutoUno: mix & 16 != 0 }
	return
}

// report prints what went wrong, and whether anything did.
func report( result engine.ArenaResult ) ( failed bool ) {
	failed = result.Refusals > 0 || len( result.Faults ) > 0
	for index , fault := range result.Faults {
		if index == 5 { break }
		fmt.Println( "  " + fault )
	}
	return
}
