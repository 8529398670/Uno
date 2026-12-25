package models

import (
	json "encoding/json"
	errors "errors"
	time "time"

	db "uno/server/db"
	encryption "uno/server/encryption"
	engine "uno/server/engine"
)

// The pace of a table: how long each move stays up before a computer player (a
// bot, or a seat on autoplay) makes the next one. A table has one pace, which
// its host picks when opening it and may change at any time. Each person's
// account has a default, used for the tables they open.

// PaceSteps are the paces offered, in milliseconds; 0 is instant.
var PaceSteps = []int{ 0 , 300 , 500 , 800 , 1100 , 1500 , 2000 , 2500 , 3000 , 4000 , 5000 }

const (
	// DefaultPaceMs is the pace of someone who never chose one, and of a
	// table from before tables had their own.
	DefaultPaceMs = 2000
	// MinBotPause keeps an instant table from hammering the database and
	// the pages watching it.
	MinBotPause = 150 * time.Millisecond
)

var (
	ErrBadPace     = errors.New( "pace_ms must be one of the paces offered, 0 to 5000" )
	ErrNotHostPace = errors.New( "only the host or an admin can change the table's pace" )
)

// ValidPace is whether ms is one of PaceSteps.
func ValidPace( ms int ) ( valid bool ) {
	for _ , step := range PaceSteps {
		if step == ms { valid = true }
	}
	return
}

// AccountPace is the pace of the tables a person opens, or the default.
func AccountPace( user *User ) ( ms int ) {
	ms = DefaultPaceMs
	if user != nil && user.PaceMs != nil { ms = *user.PaceMs }
	return
}

// SetAccountPace sets the pace of the tables user_id opens from now on.
func SetAccountPace( store *db.Store , user_id uint64 , ms int ) ( err error ) {
	if !ValidPace( ms ) {
		err = ErrBadPace
		return
	}
	err = store.UpdateValue( db.BucketUsers , encryption.Uint64ToBytes( user_id ),
		func() any { return &User{} },
		func( item any ) ( mutate_err error ) {
			value := ms
			item.( *User ).PaceMs = &value
			return
		} )
	return
}

// SetAutoplay turns autoplay on or off for a person's own seat.
func SetAutoplay( store *db.Store , game_id string , user_id uint64 , on bool ) ( game *Game , err error ) {
	game , err = UpdateGame( store , game_id , func( found *Game ) ( seat_err error ) {
		if found.SeatOf( user_id ) < 0 {
			seat_err = ErrNotInGame
			return
		}
		if found.Status != GamePlaying {
			seat_err = ErrNotPlaying
			return
		}
		current , seat_err := found.Engine()
		if seat_err != nil { return }
		if seat_err = engine.SetAuto( current , current.SeatOf( user_id ) , on ); seat_err != nil { return }
		found.State , seat_err = json.Marshal( current )
		return
	} )
	return
}

// SetGamePace is the host, or an admin, choosing the table's pace. It counts
// from the next computer move on.
func SetGamePace( store *db.Store , game_id string , user_id uint64 , admin bool , ms int ) ( game *Game , err error ) {
	if !ValidPace( ms ) {
		err = ErrBadPace
		return
	}
	game , err = UpdateGame( store , game_id , func( found *Game ) ( set_err error ) {
		if !admin && found.HostID != user_id {
			set_err = ErrNotHostPace
			return
		}
		found.PaceMs = &ms
		return
	} )
	return
}

// Pace is the table's pace, in milliseconds.
func ( game *Game ) Pace() ( ms int ) {
	ms = DefaultPaceMs
	if game.PaceMs != nil { ms = *game.PaceMs }
	return
}

// BotPause is how long the bot runner waits before the next computer move.
func ( game *Game ) BotPause() ( pause time.Duration ) {
	pause = max( time.Duration( game.Pace() ) * time.Millisecond , MinBotPause )
	return
}
