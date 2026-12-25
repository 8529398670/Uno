// Package engine is the rules of the game, with no storage and no network: a
// State, and Apply, which makes one move or refuses it. Whoever calls it
// keeps the state and shows each seat only its own view (view.go).
package engine

import (
	rand "math/rand/v2"
	slices "slices"
)

// A card is an id. A colored card is its color, its face and a or b, which
// tells the two alike apart: R7a, GDb. A wild is its face and a to d: Wa, Fc.
// Every id is in the deck once.

// Colors, in the order hands are sorted.
const Colors = "RYGB"

// Faces that are not a number.
const (
	FaceSkip    = 'S'
	FaceReverse = 'V'
	FaceDraw2   = 'D'
	FaceWild    = 'W'
	FaceDraw4   = 'F'
)

const (
	// DeckSize is how many cards there are.
	DeckSize = 108
	// HandSize is how many cards each player is dealt.
	HandSize = 7
)

// NewDeck is every card, in order.
func NewDeck() ( deck []string ) {
	deck = make( []string , 0 , DeckSize )
	for _ , color := range Colors {
		deck = append( deck , string( color ) + "0a" )
		for _ , face := range "123456789SVD" {
			deck = append( deck , string( []rune{ color , face , 'a' } ) , string( []rune{ color , face , 'b' } ) )
		}
	}
	for _ , copied := range "abcd" { deck = append( deck , "W" + string( copied ) , "F" + string( copied ) ) }
	return
}

// Face is a card's number or action.
func Face( card string ) ( face byte ) {
	if IsWild( card ) {
		face = card[ 0 ]
	} else {
		face = card[ 1 ]
	}
	return
}

// ColorOf is a card's color, or "" for a wild.
func ColorOf( card string ) ( color string ) {
	if !IsWild( card ) { color = card[ :1 ] }
	return
}

// IsWild is whether a card takes the color its player names.
func IsWild( card string ) ( wild bool ) {
	wild = card[ 0 ] == FaceWild || card[ 0 ] == FaceDraw4
	return
}

// ValidColor is whether color is one of the four.
func ValidColor( color string ) ( valid bool ) {
	valid = color == "R" || color == "Y" || color == "G" || color == "B"
	return
}

// CardPoints is what a card left in a hand is worth to whoever went out.
func CardPoints( card string ) ( points int ) {
	face := Face( card )
	switch {
	case IsWild( card ): points = 50
	case face >= '0' && face <= '9': points = int( face - '0' )
	default: points = 20
	}
	return
}

// HandPoints is the points of every card in a hand.
func HandPoints( hand []string ) ( points int ) {
	for _ , card := range hand { points += CardPoints( card ) }
	return
}

// SortHand orders a hand by color, then face, wilds last.
func SortHand( hand []string ) {
	place := func( card string ) ( rank int ) {
		face := Face( card )
		if IsWild( card ) {
			rank = 1000
			if face == FaceDraw4 { rank = 1100 }
			return
		}
		for index , color := range Colors {
			if string( color ) == ColorOf( card ) { rank = index * 100 }
		}
		switch face {
		case FaceSkip: rank += 20
		case FaceReverse: rank += 21
		case FaceDraw2: rank += 22
		default: rank += int( face - '0' )
		}
		return
	}
	slices.SortFunc( hand , func( a string , b string ) int {
		if place( a ) != place( b ) { return place( a ) - place( b ) }
		if a < b { return -1 }
		return 1
	} )
}

func shuffle( rng *rand.Rand , cards []string ) {
	rng.Shuffle( len( cards ) , func( i int , j int ) { cards[ i ] , cards[ j ] = cards[ j ] , cards[ i ] } )
}
