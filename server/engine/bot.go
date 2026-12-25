package engine

import (
	slices "slices"
	strings "strings"
)

// Computer players. A bot decides from its own seat's View, the same one a
// person there would get, so it cannot see another hand.

// Levels, weakest first.
const (
	LevelEasy   = "easy"
	LevelNormal = "normal"
	LevelHard   = "hard"
)

// habits is what a level is like: how often it remembers to call UNO, spots
// somebody who did not, and jumps in; and whether it plans.
type habits struct {
	calls   float64
	catches float64
	jumps   float64
}

var levels = map[string]habits{
	LevelEasy:   { calls: 0.7 , catches: 0.25 , jumps: 0.25 },
	LevelNormal: { calls: 0.88 , catches: 0.6 , jumps: 0.6 },
	LevelHard:   { calls: 0.97 , catches: 0.9 , jumps: 0.95 },
}

// ValidLevel is whether level names one.
func ValidLevel( level string ) ( valid bool ) {
	_ , valid = levels[ level ]
	return
}

// levelOf is how the computer plays a seat: a bot at its own level, a person's
// seat on autoplay at the best.
func ( state *State ) levelOf( seat int ) ( level string ) {
	level = state.Players[ seat ].Level
	if !state.Players[ seat ].Bot { level = LevelHard }
	if !ValidLevel( level ) { level = LevelNormal }
	return
}

// BotNext is the next move the computer has to make for one of the seats in
// bots, if any. Asked again about the same version it answers the same.
func BotNext( state *State , bots []bool ) ( seat int , action Action , ok bool ) {
	if state.Phase == PhaseFinished { return }
	for index , bot := range bots {
		if !bot || state.Exposed == NoSeat || state.Exposed == index { continue }
		if state.chance( index , "catch" ) < levels[ state.levelOf( index ) ].catches {
			seat , action , ok = index , Action{ Type: ActCatch } , true
			return
		}
	}
	if state.Phase == PhaseRoundOver {
		// People deal the next round when they have looked at the scores.
		if !slices.Contains( bots , false ) { action , ok = Action{ Type: ActNextRound } , true }
		return
	}
	for index , bot := range bots {
		if !bot || index == state.Turn || !slices.ContainsFunc( state.Players[ index ].Hand , state.jumps ) { continue }
		if state.chance( index , "jump" ) < levels[ state.levelOf( index ) ].jumps {
			seat , action , ok = index , botMove( state , index ) , true
			return
		}
	}
	if bots[ state.Turn ] { seat , action , ok = state.Turn , botMove( state , state.Turn ) , true }
	return
}

func botMove( state *State , seat int ) ( action Action ) {
	level := state.levelOf( seat )
	brain := &bot{ view: state.ViewFor( seat ) , level: level , chance: func( question string ) float64 { return state.chance( seat , question ) } }
	action = brain.choose()
	return
}

// BotFallback is a move that is always legal for the seat on turn, should the
// rules ever refuse the one a bot chose.
func BotFallback( state *State , seat int ) ( action Action ) {
	switch state.Phase {
	case PhaseColor: action = Action{ Type: ActColor , Color: "R" }
	case PhaseDrawn: action.Type = ActPass
	case PhaseAnswer: action.Type = ActAccept
	case PhaseRoundOver: action.Type = ActNextRound
	default: action.Type = ActDraw
	}
	return
}

type bot struct {
	view   View
	level  string
	chance func( question string ) float64
}

func ( brain *bot ) choose() ( action Action ) {
	legal := brain.view.Legal
	switch {
	case legal.Color:
		action = Action{ Type: ActColor , Color: brain.color( "" ) }
		return
	case legal.Accept && len( legal.Cards ) == 0:
		action.Type = ActAccept
		if legal.Challenge && brain.doubts() { action.Type = ActChallenge }
		return
	case len( legal.Cards ) == 0:
		action.Type = ActDraw
		return
	}
	card , found := brain.card()
	if !found {
		action.Type = ActDraw
		if legal.Pass { action.Type = ActPass }
		return
	}
	action = Action{ Type: ActPlay , Card: card , Uno: brain.chance( "uno" ) < levels[ brain.level ].calls }
	if IsWild( card ) { action.Color = brain.color( card ) }
	if len( legal.Swap ) > 0 && Face( card ) == '7' {
		target := brain.swapWith()
		action.Target = &target
	}
	return
}

// card picks what to play. found is false when keeping quiet is better: a bot
// that is not easy does not bluff with a +4 it could be caught for.
func ( brain *bot ) card() ( card string , found bool ) {
	choices := brain.view.Legal.Cards
	if brain.level == LevelEasy {
		card , found = choices[ int( brain.chance( "card" ) * float64( len( choices ) ) ) ] , true
		return
	}
	best := 0.0
	for _ , choice := range choices {
		if Face( choice ) == FaceDraw4 && brain.view.Legal.Bluff && len( choices ) == 1 && brain.view.Phase == PhaseDrawn { continue }
		worth := brain.worth( choice )
		if !found || worth > best { card , best , found = choice , worth , true }
	}
	return
}

// worth ranks a card to play: higher is sooner.
func ( brain *bot ) worth( card string ) ( worth float64 ) {
	view , hand := &brain.view , brain.view.Hand
	face , color := Face( card ) , ColorOf( card )
	// Colors held most of are easiest to go on with.
	for _ , other := range hand {
		if other != card && color != "" && ColorOf( other ) == color { worth += 2 }
	}
	if IsWild( card ) {
		// Wilds are kept for when nothing else fits.
		worth -= 30
		if face == FaceDraw4 {
			worth -= 5
			if view.Legal.Bluff { worth -= 40 }
		}
	}
	if brain.level != LevelHard { return }

	threat , next := brain.threat() , brain.nextCards()
	// Points in hand count for whoever goes out first.
	worth += float64( CardPoints( card ) ) / 10
	if threat <= 2 { worth += float64( CardPoints( card ) ) / 4 }
	switch face {
	case FaceSkip , FaceReverse , FaceDraw2 , FaceDraw4:
		if next <= 2 {
			worth += 25
		} else if !IsWild( card ) {
			// Better kept to stop somebody later, or to go out on.
			worth -= 1
		}
	}
	if len( hand ) == 2 {
		// The last card left should be one that nearly always goes.
		for _ , other := range hand {
			if other != card && IsWild( other ) { worth += 40 }
		}
	}
	if len( view.Legal.Swap ) > 0 && len( hand ) > 1 {
		left := len( hand ) - 1
		if face == '7' {
			worth += 6 * float64( left - view.Players[ brain.swapWith() ].Cards )
		}
		if face == '0' {
			before := ( view.You - view.Dir + len( view.Players ) ) % len( view.Players )
			worth += 6 * float64( left - view.Players[ before ].Cards )
		}
	}
	return
}

// threat is the fewest cards anybody else holds.
func ( brain *bot ) threat() ( cards int ) {
	cards = DeckSize
	for seat , player := range brain.view.Players {
		if seat != brain.view.You { cards = min( cards , player.Cards ) }
	}
	return
}

// nextCards is how many cards the next player holds.
func ( brain *bot ) nextCards() ( cards int ) {
	count := len( brain.view.Players )
	cards = brain.view.Players[ ( brain.view.You + brain.view.Dir + count ) % count ].Cards
	return
}

// swapWith is whom to swap hands with: whoever holds the fewest cards.
func ( brain *bot ) swapWith() ( target int ) {
	others := brain.view.Legal.Swap
	target = others[ 0 ]
	if brain.level == LevelEasy {
		target = others[ int( brain.chance( "swap" ) * float64( len( others ) ) ) ]
		return
	}
	for _ , other := range others {
		if brain.view.Players[ other ].Cards < brain.view.Players[ target ].Cards { target = other }
	}
	return
}

// color is the one to name: the one most of the hand is, without the card
// being played.
func ( brain *bot ) color( playing string ) ( color string ) {
	if brain.level == LevelEasy && brain.chance( "color" ) < 0.4 {
		at := int( brain.chance( "which" ) * 4 )
		color = Colors[ at:at + 1 ]
		return
	}
	most := -1.0
	for _ , candidate := range strings.Split( Colors , "" ) {
		held := brain.chance( "tie/" + candidate ) / 10
		for _ , card := range brain.view.Hand {
			if card != playing && ColorOf( card ) == candidate { held++ }
		}
		if held > most { color , most = candidate , held }
	}
	return
}

// doubts is whether to challenge a +4: the more cards whoever played it still
// holds, the likelier one is the color they passed over.
func ( brain *bot ) doubts() ( result bool ) {
	held := brain.view.Players[ brain.view.PendingBy ].Cards
	switch brain.level {
	case LevelEasy: result = brain.chance( "doubt" ) < 0.15
	case LevelNormal: result = held >= 5 && brain.chance( "doubt" ) < 0.3
	default: result = held >= 7 && brain.chance( "doubt" ) < 0.35
	}
	return
}
