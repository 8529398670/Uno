package models

import (
	errors "errors"
	testing "testing"
	time "time"

	engine "uno/server/engine"
)

func TestPaceIsTheTablesOwn( t *testing.T ) {
	store := testStore( t )
	if AccountPace( &User{} ) != 2000 || ( &Game{} ).Pace() != 2000 { t.Error( "the default pace is not 2 seconds" ) }
	if _ , err := CreateGame( store , "Table" , 4 , engine.DefaultOptions() , 123 , 1 , "Ana" ); !errors.Is( err , ErrBadPace ) { t.Errorf( "a pace not offered: %v" , err ) }
	game , err := CreateGame( store , "Table" , 4 , engine.DefaultOptions() , 3000 , 1 , "Ana" )
	if err != nil { t.Fatal( err ) }
	if game.BotPause() != 3 * time.Second { t.Errorf( "pause %v" , game.BotPause() ) }
	if _ , err = SetGamePace( store , game.ID , 2 , false , 500 ); !errors.Is( err , ErrNotHostPace ) { t.Errorf( "not the host: %v" , err ) }
	if _ , err = SetGamePace( store , game.ID , 1 , false , 123 ); !errors.Is( err , ErrBadPace ) { t.Errorf( "a pace not offered: %v" , err ) }
	if game , err = SetGamePace( store , game.ID , 1 , false , 0 ); err != nil || game.BotPause() != MinBotPause { t.Errorf( "instant: %v" , err ) }
	if game , err = SetGamePace( store , game.ID , 2 , true , 500 ); err != nil || game.Pace() != 500 { t.Errorf( "an admin: %v" , err ) }
}
