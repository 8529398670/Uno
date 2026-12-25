// Every game table, for admins (the server refuses anyone else): where each
// has got to, to end or delete one whoever hosts it. Handing a seat to a bot
// is on the table itself, in its Players tab (table.js).
const AdminGames = {
	me: null,

	async init( me ) {
		this.me = me;
		Dom.show( Dom.get( "admin-games-panel" ) , true );
		window.addEventListener( "nav" , () => {
			if ( Nav.current() === "admin-games" ) this.refresh();
		} );
		window.addEventListener( "game-changed" , () => {
			if ( Nav.current() === "admin-games" ) this.refreshSoon();
		} );
		await this.refresh();
	},

	// Bots move every second or so: one load at most every three seconds.
	timer: null,
	refreshSoon() {
		if ( this.timer ) return;
		this.timer = setTimeout( () => {
			this.timer = null;
			if ( Nav.current() === "admin-games" && !document.hidden ) this.refresh();
		} , 3000 );
	},

	async refresh() {
		const body = Dom.get( "admin-games-table" ).querySelector( "tbody" );
		await Pager.load( "admin-games-table" , "games" , ( offset ) => Api.adminGames( offset ),
			( game ) => body.appendChild( this.row( game ) ) );
	},

	// "3 of 4: Ann, Bo, Cy"
	players( game ) {
		const names = game.seats.map( ( seat ) => Avatar.name( seat.user_id , seat.name ) + ( seat.bot ? " (" + I18n.get( "games.bot_badge" ) + ")" : "" ) );
		return I18n.get( "games.players_count" ).replace( "{seated}" , String( game.seats.length ) ).replace( "{max}" , String( game.max_players ) )
			+ ( names.length ? ": " + names.join( ", " ) : "" );
	},

	// Whose move it is, and in what phase, for a game being played.
	turn( game ) {
		if ( game.status === "lobby" ) return Dom.el( "span" , { class: "text-body-secondary" , text: I18n.get( "admin_games.not_started" ) } );
		const phase = I18n.get( "admin_games.phase_" + game.phase ) || game.phase;
		if ( game.status === "finished" ) return Dom.el( "span" , { text: I18n.get( "admin_games.turn_finished" ).replace( "{round}" , String( game.round ) ) } );
		const seat = game.seats[ game.actor ];
		return Dom.el( "span" , { text: I18n.get( "admin_games.turn_line" )
			.replace( "{round}" , String( game.round ) ).replace( "{phase}" , phase )
			.replace( "{name}" , seat ? Avatar.name( seat.user_id , seat.name ) : "" ) } );
	},

	actions( game ) {
		const buttons = [
			Dom.el( "a" , { class: "btn btn-sm btn-outline-primary" , text: I18n.get( "games.open_button" ) , attrs: { href: "/games/" + encodeURIComponent( game.id ) } } ),
		];
		if ( game.status === "playing" ) {
			buttons.push( Dom.el( "button" , { class: "btn btn-sm btn-outline-danger" , text: I18n.get( "admin_games.end_button" ) , attrs: { type: "button" , "data-write": "" },
				on: { click: ( event ) => Dom.busy( event.currentTarget , () => this.end( game ) ) } } ) );
		}
		buttons.push( Dom.el( "button" , { class: "btn btn-sm btn-outline-danger" , text: I18n.get( "games.delete_button" ) , attrs: { type: "button" , "data-write": "" },
			on: { click: ( event ) => Dom.busy( event.currentTarget , () => this.remove( game ) ) } } ) );
		return Dom.el( "div" , { class: "d-flex flex-wrap gap-2" , children: buttons } );
	},

	row( game ) {
		return Dom.el( "tr" , { attrs: { "data-key": "admin-game-" + game.id } , children: [
			Dom.el( "td" , { children: [ Dom.el( "div" , { text: game.name } ) , Dom.el( "div" , { class: "small text-body-secondary" , text: Games.summary( game ) } ) ] } ),
			Dom.el( "td" , { children: [ Games.status( game ) ] } ),
			Dom.el( "td" , { class: "small" , text: this.players( game ) } ),
			Dom.el( "td" , { children: [ this.turn( game ) ] } ),
			Dom.el( "td" , { children: [ Dom.when( game.last_move_at , "" ) ] } ),
			Dom.el( "td" , { children: [ this.actions( game ) ] } ),
		] } );
	},

	async end( game ) {
		if ( !( await Dom.confirm( I18n.get( "admin_games.end_confirm" ).replace( "{name}" , () => game.name ) ) ) ) return;
		try {
			await Api.adminEndGame( game.id );
		} catch ( error ) {
			App.showError( error.message );
			return;
		}
		Dom.toast( I18n.get( "admin_games.ended_toast" ) , "ok" );
		await this.refresh();
	},

	async remove( game ) {
		if ( !( await Dom.confirm( I18n.get( "admin_games.delete_confirm" ).replace( "{name}" , () => game.name ) ) ) ) return;
		try {
			await Api.adminDeleteGame( game.id );
		} catch ( error ) {
			App.showError( error.message );
			return;
		}
		await this.refresh();
		Undo.record( {
			label: I18n.get( "undo.deleted_game" ),
			toast: true,
			undo: async () => { await Api.restoreGame( game.id ); await this.refresh(); },
			redo: async () => { await Api.adminDeleteGame( game.id ); await this.refresh(); },
		} );
	},
};
