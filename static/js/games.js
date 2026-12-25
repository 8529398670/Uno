// The Games screen: open a table, take or give up a seat, open one. Any change
// to any table comes in over /api/games/stream, so every open list (and
// play.js) looks again without polling.
const Games = {
	me: null,
	source: null,
	// The switches of a table, by their name in the API.
	rules: [ "stacking" , "seven_zero" , "jump_in" , "draw_until" , "auto_uno" ],
	lastKey: "uno.new-game",

	async init( me ) {
		this.me = me;
		const form = Dom.get( "create-game-form" );
		Dom.onSubmit( form , ( event ) => this.onCreate( event ) );
		form.addEventListener( "change" , () => this.drawSummary() );
		this.fillForm();
		this.drawName();
		window.addEventListener( "nav" , () => {
			if ( Nav.current() === "games" ) this.refresh();
		} );
		// Someone's avatar or name changed: the seats show it.
		window.addEventListener( "people-changed" , () => {
			this.drawName();
			if ( Nav.current() === "games" ) this.refresh();
		} );
		this.listen();
		await this.refresh();
	},

	// One EventSource for the whole page. Event "game" carries the game's id.
	listen() {
		this.source = new EventSource( "/api/games/stream" );
		this.source.addEventListener( "game" , ( event ) => {
			if ( Nav.current() === "games" ) this.refreshSoon();
			window.dispatchEvent( new CustomEvent( "game-changed" , { detail: { id: event.data } } ) );
		} );
		// A connection that was lost may have missed a change.
		this.source.addEventListener( "open" , () => {
			if ( this.opened ) window.dispatchEvent( new CustomEvent( "game-changed" , { detail: { id: "" } } ) );
			this.opened = true;
		} );
		// A tab in the background loads nothing; it catches up when shown.
		document.addEventListener( "visibilitychange" , () => {
			if ( !document.hidden && this.stale && Nav.current() === "games" ) this.refreshSoon();
		} );
	},

	// Bots change a game every second or so, and every change is an event: the
	// list loads at most once every refreshGap ms, the last change included.
	refreshGap: 3000,
	refreshTimer: null,
	refreshedAt: 0,
	stale: false,
	refreshSoon() {
		if ( document.hidden ) {
			this.stale = true;
			return;
		}
		if ( this.refreshTimer ) return;
		this.refreshTimer = setTimeout( () => {
			this.refreshTimer = null;
			this.stale = false;
			if ( Nav.current() === "games" ) this.refresh();
		} , Math.max( 0 , this.refreshedAt + this.refreshGap - Date.now() ) );
	},

	// ---- the form ------------------------------------------------------------

	// What the form says now, as the API takes it.
	picked() {
		const pick = { players: Number( Dom.get( "game-players" ).value ) , options: { target: Number( document.querySelector( "[name=\"game-target\"]:checked" ).value ) } };
		this.rules.forEach( ( rule ) => { pick.options[ rule ] = Dom.get( "game-" + rule ).checked; } );
		return pick;
	},

	// The settings of the last game created in this browser.
	fillForm() {
		let last = null;
		try {
			last = JSON.parse( window.localStorage.getItem( this.lastKey ) || "null" );
		} catch ( error ) { /* none kept */ }
		if ( last && last.options ) {
			if ( last.players >= 2 && last.players <= 10 ) Dom.get( "game-players" ).value = String( last.players );
			const target = Dom.get( "game-target-" + last.options.target );
			if ( target ) target.checked = true;
			this.rules.forEach( ( rule ) => { Dom.get( "game-" + rule ).checked = Boolean( last.options[ rule ] ); } );
		}
		this.drawSummary();
	},

	defaultName() { return I18n.get( "games.name_default" ).replace( "{name}" , () => Avatar.name( this.me.id , this.me.display_name ) ).slice( 0 , 80 ); },

	drawName() { Dom.get( "game-name" ).placeholder = this.defaultName(); },

	drawSummary() {
		const pick = this.picked();
		Dom.text( Dom.get( "game-summary" ) , [ I18n.get( "games.summary_players" ).replace( "{n}" , String( pick.players ) ) , this.summary( pick ) ].join( I18n.get( "games.summary_separator" ) ) );
	},

	// A game's settings on one line: "To 500 points · Stacking · Jump-in".
	summary( game ) {
		const options = game.options || {};
		const parts = [ options.target ? I18n.get( "games.summary_target" ).replace( "{n}" , String( options.target ) ) : I18n.get( "games.summary_single" ) ];
		this.rules.filter( ( rule ) => options[ rule ] ).forEach( ( rule ) => parts.push( I18n.get( "games.rules." + rule ) ) );
		return parts.join( I18n.get( "games.summary_separator" ) );
	},

	// Opens the table and goes to it.
	async onCreate( event ) {
		event.preventDefault();
		const name = Dom.get( "game-name" ).value.trim() || this.defaultName();
		const pick = this.picked();
		const pace = Number( Dom.get( "game-pace" ).value );
		let game = null;
		try {
			await Undo.run( {
				label: I18n.get( "undo.game_create" ),
				screen: "games",
				do: async () => { game = ( await Api.createGame( name , pick.players , Object.assign( { pace_ms: pace } , pick.options ) ) ).game; },
				undo: async () => { if ( game ) await Api.leaveGame( game.id ); },
			} );
		} catch ( error ) {
			App.showError( error.message );
			return;
		}
		try {
			window.localStorage.setItem( this.lastKey , JSON.stringify( pick ) );
		} catch ( error ) { /* not kept */ }
		Dom.get( "game-name" ).value = "";
		// The next table starts from the account's pace again.
		Dom.get( "game-pace" ).value = String( this.me.pace_ms );
		Undo.saved( Dom.get( "create-game-form" ) );
		Nav.go( "/games/" + encodeURIComponent( game.id ) );
	},

	// The host, or an admin, may rename or delete a table, in any status.
	canManage( game ) {
		if ( document.documentElement.hasAttribute( "data-view-only" ) ) return false;
		return game.host_id === this.me.id || game.may_admin;
	},

	// The host or an admin removes a game for everyone, after asking. A table
	// still open or in play gets the stronger question. The server keeps it
	// restorable for a few minutes, so the toast offers Undo and Ctrl+Z works.
	async remove( game ) {
		const question = game.status === "finished" ? "games.delete_confirm" : "games.delete_confirm_active";
		if ( !( await Dom.confirm( I18n.get( question ).replace( "{name}" , () => game.name ) ) ) ) return false;
		try {
			await Api.deleteGame( game.id );
		} catch ( error ) {
			App.showError( error.message );
			return false;
		}
		if ( Nav.current() === "games" ) await this.refresh();
		Undo.record( {
			label: I18n.get( "undo.deleted_game" ),
			toast: true,
			// Undo from wherever it was deleted lands on the games list.
			screen: "games",
			undo: async () => { await Api.restoreGame( game.id ); if ( Nav.current() === "games" ) await this.refresh(); },
			redo: async () => { await Api.deleteGame( game.id ); if ( Nav.current() === "games" ) await this.refresh(); },
		} );
		return true;
	},

	seated( game ) {
		return game.seats.some( ( seat ) => seat.user_id === this.me.id );
	},

	status( game ) {
		const tone = { lobby: "primary" , playing: "success" , finished: "secondary" }[ game.status ] || "secondary";
		return Dom.badge( I18n.get( "games.status_" + game.status ) , tone );
	},

	actions( game ) {
		const buttons = [
			Dom.el( "a" , { class: "btn btn-sm btn-outline-primary" , text: I18n.get( "games.open_button" ) , attrs: { href: "/games/" + encodeURIComponent( game.id ) } } ),
		];
		if ( game.status === "lobby" && !this.seated( game ) && game.seats.length < game.max_players ) {
			buttons.push( Dom.el( "button" , { class: "btn btn-sm btn-primary" , text: I18n.get( "games.join_button" ) , attrs: { type: "button" , "data-write": "" },
				on: { click: ( event ) => Dom.busy( event.currentTarget , () => this.join( game ) ) } } ) );
		}
		if ( game.status === "lobby" && this.seated( game ) ) {
			buttons.push( Dom.el( "button" , { class: "btn btn-sm btn-outline-secondary" , text: I18n.get( "games.leave_button" ) , attrs: { type: "button" , "data-write": "" },
				on: { click: ( event ) => Dom.busy( event.currentTarget , () => this.leave( game ) ) } } ) );
		}
		if ( this.canManage( game ) ) {
			buttons.push( Dom.el( "button" , { class: "btn btn-sm btn-outline-danger" , text: I18n.get( "games.delete_button" ) , attrs: { type: "button" , "data-write": "" },
				on: { click: ( event ) => Dom.busy( event.currentTarget , () => this.remove( game ) ) } } ) );
		}
		return Dom.el( "div" , { class: "d-flex flex-wrap gap-2" , children: buttons } );
	},

	// The name edits in place for the host or an admin, with undo. It is
	// someone's own text, and Dom.editable builds with textContent.
	nameCell( game ) {
		if ( !this.canManage( game ) ) return Dom.el( "div" , { text: game.name } );
		return Dom.editable( game.name , {
			label: I18n.get( "games.rename_label" ),
			maxLength: 80,
			save: async ( value ) => {
				const previous = game.name;
				const reply = await Api.renameGame( game.id , value );
				const renamed = reply.game.name;
				if ( renamed === previous ) return previous;
				game.name = renamed;
				Undo.record( {
					label: I18n.get( "undo.game_rename" ),
					toast: true,
					undo: async () => { await Api.renameGame( game.id , previous ); await this.refresh(); },
					redo: async () => { await Api.renameGame( game.id , renamed ); await this.refresh(); },
				} );
				return renamed;
			},
		} );
	},

	row( game ) {
		const players = I18n.get( "games.players_count" )
			.replace( "{seated}" , String( game.seats.length ) )
			.replace( "{max}" , String( game.max_players ) );
		return Dom.el( "tr" , { attrs: { "data-key": "game-" + game.id } , children: [
			Dom.el( "td" , { children: [ Dom.el( "div" , { children: [ this.nameCell( game ) ] } ) , Dom.el( "div" , { class: "small text-body-secondary" , text: this.summary( game ) } ) ] } ),
			Dom.el( "td" , { children: [ Dom.el( "div" , { class: "d-flex align-items-center gap-2" , children: [
				Dom.el( "span" , { class: "avatar-stack" , children: game.seats.map( ( seat ) => Avatar.of( seat.user_id , seat.name , "sm" ) ) } ),
				Dom.el( "span" , { text: players } ),
			] } ) ] } ),
			Dom.el( "td" , { children: [ this.status( game ) ] } ),
			Dom.el( "td" , { children: [ this.actions( game ) ] } ),
		] } );
	},

	async refresh() {
		this.refreshedAt = Date.now();
		const body = Dom.get( "games-table" ).querySelector( "tbody" );
		await Pager.load( "games-table" , "games" , ( offset ) => Api.listGames( offset ),
			( game ) => body.appendChild( this.row( game ) ) );
	},

	async join( game ) {
		try {
			await Undo.run( {
				label: I18n.get( "undo.game_join" ),
				toast: true,
				do: () => Api.joinGame( game.id ),
				undo: () => Api.leaveGame( game.id ),
			} );
			Dom.toast( I18n.get( "games.joined_toast" ).replace( "{name}" , () => game.name ) , "ok" );
		} catch ( error ) {
			App.showError( error.message );
		}
		await this.refresh();
	},

	async leave( game ) {
		try {
			await Undo.run( {
				label: I18n.get( "undo.game_leave" ),
				toast: true,
				do: () => Api.leaveGame( game.id ),
				undo: () => Api.joinGame( game.id ),
			} );
			Dom.toast( I18n.get( "games.left_toast" ).replace( "{name}" , () => game.name ) , "ok" );
		} catch ( error ) {
			App.showError( error.message );
		}
		await this.refresh();
	},
};
