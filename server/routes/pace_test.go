package routes

import (
	testing "testing"

	fiber "github.com/gofiber/fiber/v3"
)

// A new table takes its host's default unless one is picked for it, and only
// the host changes it afterwards.
func TestATableStartsWithItsHostsPace( t *testing.T ) {
	fixture := newAuthFixture( t )
	host , alice := fixture.signIn( t , fixture.owner.ID ) , fixture.signIn( t , fixture.alice.ID )
	open := func( body fiber.Map ) ( game map[ string ]any ) {
		t.Helper()
		body[ "name" ] = "Table"
		status , reply := send( t , host , "/api/games" , body )
		if status != 201 { t.Fatalf( "create: %d %v" , status , reply ) }
		game = reply[ "game" ].( map[ string ]any )
		return
	}
	if got := open( fiber.Map{} )[ "pace_ms" ]; got != float64( 2000 ) { t.Errorf( "default pace %v" , got ) }
	if status , reply := send( t , host , "/api/account/pace" , fiber.Map{ "pace_ms": 3000 } ); status != 200 { t.Fatalf( "account pace: %d %v" , status , reply ) }
	if got := open( fiber.Map{ "pace_ms": 0 } )[ "pace_ms" ]; got != float64( 0 ) { t.Errorf( "picked pace %v" , got ) }
	game := open( fiber.Map{} )
	if game[ "pace_ms" ] != float64( 3000 ) { t.Errorf( "account pace not used: %v" , game[ "pace_ms" ] ) }
	path := "/api/games/" + game[ "id" ].( string )
	if status , _ := send( t , host , path + "/pace" , fiber.Map{ "pace_ms": 123 } ); status < 400 || status >= 500 { t.Errorf( "a pace not offered: %d" , status ) }
	status , reply := send( t , host , path + "/pace" , fiber.Map{ "pace_ms": 1500 } )
	if status != 200 || reply[ "game" ].( map[ string ]any )[ "pace_ms" ] != float64( 1500 ) { t.Errorf( "host: %d %v" , status , reply ) }
	if status , _ = send( t , alice , path + "/pace" , fiber.Map{ "pace_ms": 0 } ); status != 403 { t.Errorf( "not the host: %d" , status ) }
}
