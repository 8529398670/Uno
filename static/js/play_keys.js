// The table's keyboard shortcuts, listed with the rest on the Shortcuts
// screen (js/shortcuts.js) under their own heading. Each acts only on the
// play screen, and only when its move is one the server allows now; any other
// time it returns false, so the key does whatever it would otherwise.
const PlayKeys = {
	// What may be done now, or null: not in a replay, a lobby or a dialog.
	legal() {
		if ( Nav.current() !== "play" || Replay.active || !Table.view || document.querySelector( ".modal.show" ) ) return null;
		return Table.view.legal;
	},

	// Sends move when the view allows it.
	move( allowed , move ) {
		const legal = this.legal();
		if ( !legal || Table.asking || !legal[ allowed ] ) return false;
		Table.move( move );
		return undefined;
	},

	// Pressed a moment too early or too late, Space must not press the card or
	// the deck that has the focus. Any other button keeps its own Space.
	uno( event ) {
		const legal = this.legal();
		if ( !legal ) return false;
		if ( event.key === " " ) {
			const control = event.target.closest && event.target.closest( "button, a, summary, [role=\"button\"], [role=\"tab\"]" );
			if ( control && !control.closest( "#table-hand, #table-deck, #table-uno" ) ) return false;
		}
		if ( !legal.uno && !legal.call_uno ) return event.key === " " && !Table.view.options.auto_uno ? undefined : false;
		// Holding the key down would switch the call on and off again.
		if ( !event.repeat ) Table.uno();
		return undefined;
	},

	step( delta ) {
		return this.legal() && !Table.asking && CardKeys.step( delta ) ? undefined : false;
	},

	// The nth button of the question being asked: a color, or whom to swap with.
	pick( n ) {
		const buttons = this.legal() && Dom.all( "#table-prompt .color-choice, #table-prompt .swap-choice" );
		if ( !buttons || !buttons[ n ] ) return false;
		buttons[ n ].click();
		return undefined;
	},

	cancel() {
		if ( !this.legal() || !Table.asking ) return false;
		Table.cancel();
		return undefined;
	},
};

[
	{ id: "game_prev" , keys: [ "ArrowLeft" ] , run: () => PlayKeys.step( -1 ) },
	{ id: "game_next" , keys: [ "ArrowRight" ] , run: () => PlayKeys.step( 1 ) },
	{ id: "game_draw" , keys: [ "D" ] , run: () => PlayKeys.move( "draw" , { type: "draw" } ) },
	{ id: "game_keep" , keys: [ "K" ] , run: () => PlayKeys.move( "pass" , { type: "pass" } ) },
	{ id: "game_uno" , keys: [ "Space" , "U" ] , run: ( event ) => PlayKeys.uno( event ) },
	{ id: "game_catch" , keys: [ "C" ] , run: () => PlayKeys.move( "catch" , { type: "catch" } ) },
	{ id: "game_accept" , keys: [ "A" ] , run: () => PlayKeys.move( "accept" , { type: "accept" } ) },
	{ id: "game_challenge" , keys: [ "X" ] , run: () => PlayKeys.move( "challenge" , { type: "challenge" } ) },
	{ id: "game_pick_1" , keys: [ "1" ] , run: () => PlayKeys.pick( 0 ) },
	{ id: "game_pick_2" , keys: [ "2" ] , run: () => PlayKeys.pick( 1 ) },
	{ id: "game_pick_3" , keys: [ "3" ] , run: () => PlayKeys.pick( 2 ) },
	{ id: "game_pick_4" , keys: [ "4" ] , run: () => PlayKeys.pick( 3 ) },
	{ id: "game_cancel" , keys: [ "Escape" ] , run: () => PlayKeys.cancel() },
	{ id: "game_next_round" , keys: [ "N" ] , run: () => PlayKeys.move( "next_round" , { type: "next_round" } ) },
].forEach( ( action ) => Shortcuts.register( Object.assign( { label: "shortcuts." + action.id , group: "shortcuts.group_game" } , action ) ) );
