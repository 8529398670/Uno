// Undo and redo of the game's own moves (server/models/undo.go): the two
// buttons in the navbar, and the keys for undo and redo while a dealt table
// shows. Everywhere else those keys are the page's own Undo (undo.js).
//
// The host may, and everyone seated once the host switches that on under
// Options. The bots wait after an undo, until a person moves or presses
// Resume over the hand (table.js).
const PlayUndo = {
	init() {
		Dom.get( "play-undo-button" ).addEventListener( "click" , () => this.step( "undo" ) );
		Dom.get( "play-redo-button" ).addEventListener( "click" , () => this.step( "redo" ) );
		Dom.get( "table-undo-everyone" ).addEventListener( "change" , ( event ) => this.setEveryone( event.currentTarget ) );
	},

	// From Play.showGame, with every new game row.
	render( game ) {
		const undo = game.undo;
		Dom.show( Dom.get( "play-undo" ) , game.status !== "lobby" && undo.may );
		Dom.get( "play-undo-button" ).disabled = !undo.can_undo;
		Dom.get( "play-redo-button" ).disabled = !undo.can_redo;
		Dom.show( Dom.get( "play-undo-access" ) , game.host_id === Play.me.id );
		Dom.get( "table-undo-everyone" ).checked = undo.everyone;
	},

	// True when the key was the table's.
	key( kind ) {
		if ( Nav.current() !== "play" || Replay.active || !Table.view ) return false;
		// Someone who may not still has their own changes to undo.
		if ( !Table.game.undo.may && ( kind === "undo" ? Undo.canUndo() : Undo.canRedo() ) ) return false;
		this.step( kind );
		return true;
	},

	async step( kind ) {
		if ( Table.busy || Replay.active || !Table.game ) return;
		const undo = Table.game.undo;
		const back = kind === "undo";
		if ( !undo.may || !( back ? undo.can_undo : undo.can_redo ) ) {
			Dom.toast( I18n.get( !undo.may ? "table.undo_not_allowed" : back ? "table.nothing_to_undo" : "table.nothing_to_redo" ) , "ok" );
			return;
		}
		Table.cancel();
		Table.busy = true;
		try {
			const reply = await ( back ? Api.undoMove( Table.game.id ) : Api.redoMove( Table.game.id ) );
			Table.game = reply.game;
			Table.take( reply.view );
			Play.showGame();
		} catch ( error ) {
			Dom.toast( error.message.charAt( 0 ).toUpperCase() + error.message.slice( 1 ) , "error" );
			Play.loadSoon();
		} finally {
			Table.busy = false;
		}
	},

	async resume() {
		try {
			await Api.resumeBots( Table.game.id );
		} catch ( error ) {
			App.showError( error.message );
		}
		await Play.load();
	},

	async setEveryone( box ) {
		const id = Play.game.id;
		const set = async ( on ) => {
			await Api.undoAccess( id , on );
			if ( Nav.current() === "play" ) await Play.load();
		};
		const on = box.checked;
		try {
			await Undo.run( { label: I18n.get( "undo.undo_access" ) , do: () => set( on ) , undo: () => set( !on ) } );
		} catch ( error ) {
			box.checked = !on;
			App.showError( error.message );
		}
	},
};
