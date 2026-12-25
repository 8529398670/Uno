package routes

import (
	http "net/http"
	testing "testing"

	fiber "github.com/gofiber/fiber/v3"
)

// The host may undo and redo from the start; a player only while the host
// lets everyone.
func TestUndoIsTheHostsUntilEveryoneMay( t *testing.T ) {
	fixture := newAuthFixture( t )
	host , alice := fixture.signIn( t , fixture.owner.ID ) , fixture.signIn( t , fixture.alice.ID )
	_ , made := send( t , host , "/api/games" , fiber.Map{ "name": "Table" } )
	path := "/api/games/" + made[ "game" ].( map[ string ]any )[ "id" ].( string )
	send( t , alice , path + "/join" , fiber.Map{} )
	if status , reply := send( t , host , path + "/start" , fiber.Map{} ); status != 200 { t.Fatalf( "start: %d %v" , status , reply ) }

	undo_of := func( client *browser ) ( row map[ string ]any ) {
		_ , reply := client.do( t , http.MethodGet , path + "/state" , nil )
		row = reply[ "game" ].( map[ string ]any )[ "undo" ].( map[ string ]any )
		return
	}
	expect := func( client *browser , what string , body fiber.Map , want int ) {
		t.Helper()
		if status , reply := send( t , client , path + what , body ); status != want { t.Errorf( "%s: %d %v, want %d" , what , status , reply , want ) }
	}
	if undo_of( host )[ "may" ] != true || undo_of( alice )[ "may" ] != false { t.Error( "a new table does not keep undo to its host" ) }
	expect( host , "/undo" , fiber.Map{} , 409 )

	// Whoever is due makes a move: a draw, or the color a first wild asks for.
	for _ , client := range []*browser{ host , alice } {
		if status , _ := send( t , client , path + "/act" , fiber.Map{ "type": "color" , "color": "R" } ); status == 200 { break }
		if status , _ := send( t , client , path + "/act" , fiber.Map{ "type": "draw" } ); status == 200 { break }
	}
	expect( alice , "/undo" , fiber.Map{} , 403 )
	expect( alice , "/undo-access" , fiber.Map{ "everyone": true } , 403 )
	expect( host , "/undo" , fiber.Map{} , 200 )
	expect( alice , "/redo" , fiber.Map{} , 403 )
	expect( host , "/undo-access" , fiber.Map{ "everyone": true } , 200 )
	if undo_of( alice )[ "may" ] != true { t.Error( "a player may not undo once everyone may" ) }
	expect( alice , "/redo" , fiber.Map{} , 200 )
	expect( alice , "/redo" , fiber.Map{} , 409 )
	expect( alice , "/resume" , fiber.Map{} , 200 )
	expect( host , "/undo-access" , fiber.Map{ "everyone": false } , 200 )
	expect( alice , "/undo" , fiber.Map{} , 403 )
}
