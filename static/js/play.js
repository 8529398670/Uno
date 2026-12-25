// One game's table, at /games/<id>. The felt fills the window under the
// navbar; Players, Chat, Log and Options are tabs in a side panel (an
// offcanvas below lg) behind the button in the navbar. The game itself is
// js/table.js. This file loads it, keeps it current from the games stream
// (games.js sends "game-changed") and owns the panel.
//
// While the screen shows, <html> carries play-mode, and play-side-hidden when
// the panel is folded away on a wide screen (remembered in this browser).
const Play = {
	me: null,
	game: null,
	chat: null,
	sideKey: "uno.side",

	init( me ) {
		this.me = me;
		Table.init( me );
		Replay.init();
		PlayUndo.init();
		const root = document.documentElement;
		try {
			root.classList.toggle( "play-side-hidden" , window.localStorage.getItem( this.sideKey ) === "hidden" );
		} catch ( error ) { /* no storage: the panel shows */ }
		const fullscreen = Dom.get( "play-fullscreen" );
		Dom.show( fullscreen , Boolean( document.fullscreenEnabled ) );
		fullscreen.addEventListener( "click" , () => this.toggleFullscreen() );
		document.addEventListener( "fullscreenchange" , () => this.fullscreenLabel() );
		Dom.get( "play-panel-toggle" ).addEventListener( "click" , () => this.toggleSide() );
		Dom.onPress( Dom.get( "play-leave" ) , () => this.leave() );
		Dom.onPress( Dom.get( "play-end" ) , () => this.end() );
		Dom.onPress( Dom.get( "play-delete" ) , async () => { if ( await Games.remove( this.game ) ) Nav.go( "/games" ); } );
		Dom.onPress( Dom.get( "play-replay" ) , () => { this.closeSide(); return Replay.enter(); } );
		Dom.get( "table-autoplay" ).addEventListener( "change" , ( event ) => Table.setAuto( event.currentTarget.checked ) );
		Dom.all( "[name=\"table-sort\"]" ).forEach( ( input ) => {
			input.checked = input.value === Hand.sort;
			input.addEventListener( "change" , () => Hand.setSort( input.value ) );
		} );
		this.initPace();

		window.addEventListener( "nav" , () => {
			const on = Nav.current() === "play";
			root.classList.toggle( "play-mode" , on );
			Dom.show( Dom.get( "play-bar" ) , on );
			if ( on ) {
				this.load();
				return;
			}
			this.closeSide();
			this.chat.close();
			Table.close();
			this.game = null;
			if ( document.fullscreenElement ) document.exitFullscreen();
		} );

		// The dots say there is something new in the chat while it is not showing.
		this.chat = new ChatPanel( Dom.get( "play-chat" ) , { compact: true , onUnread: ( count ) => this.unread( count > 0 && !this.chatShown() ) } );
		const seen = () => {
			if ( !this.chatShown() ) return;
			this.unread( false );
			this.chat.log.scrollTop = this.chat.log.scrollHeight;
			this.chat.markRead();
		};
		Dom.get( "play-tab-chat" ).addEventListener( "shown.bs.tab" , seen );
		Dom.get( "play-side" ).addEventListener( "shown.bs.offcanvas" , seen );
		Dom.get( "play-tab-log" ).addEventListener( "shown.bs.tab" , () => {
			const log = Dom.get( "play-log" );
			if ( Replay.active ) Replay.mark();
			else log.scrollTop = log.scrollHeight;
		} );

		window.addEventListener( "people-changed" , () => {
			if ( Nav.current() !== "play" || !this.game ) return;
			this.renderSeats();
			if ( Table.view ) Table.render();
		} );
		window.addEventListener( "game-changed" , ( event ) => {
			// No id: who plays with whom changed, so any table may be gone.
			if ( Nav.current() === "play" && this.game && ( event.detail.id === this.game.id || event.detail.id === "" ) ) this.loadSoon();
		} );
		document.addEventListener( "visibilitychange" , () => {
			if ( document.hidden || !this.stale ) return;
			this.stale = false;
			if ( Nav.current() === "play" && this.game ) this.loadSoon();
		} );
	},

	// The id is the last part of the path: /games/<id>.
	gameId() { return decodeURIComponent( window.location.pathname.replace( /\/+$/ , "" ).split( "/" ).pop() ); },

	// ---- loading -------------------------------------------------------------

	// A burst of changes is one load at most every loadGap ms, the last change
	// always included. It is short because catching somebody is a race.
	loadGap: 350,
	loadTimer: null,
	loadedAt: 0,
	stale: false,
	loadSoon() {
		// A table in a background tab waits until it is shown.
		if ( document.hidden ) {
			this.stale = true;
			return;
		}
		if ( this.loadTimer ) return;
		this.loadTimer = setTimeout( () => {
			this.loadTimer = null;
			this.loadedAt = Date.now();
			this.load();
		} , Math.max( 0 , this.loadedAt + this.loadGap - Date.now() ) );
	},

	// A game that has started is one request: its view comes with its row. A
	// lobby, or a game not loaded yet, asks for the row first.
	async load() {
		const id = this.gameId();
		const here = () => Nav.current() === "play" && this.gameId() === id;
		try {
			let game = this.game && this.game.id === id ? this.game : null;
			let view = null;
			if ( !game || game.status === "lobby" ) game = ( await Api.getGame( id ) ).game;
			if ( game.status !== "lobby" ) ( { game , view } = await Api.gameState( id ) );
			if ( !here() ) return;
			this.game = game;
			Table.show( game , view );
		} catch ( error ) {
			if ( !here() ) return;
			// Ended before a card was dealt: there is no view to show.
			App.showError( error.status === 404 ? I18n.get( "play.not_found" ) : error.message );
			return;
		}
		const title = I18n.get( "nav.page_title" );
		if ( title !== "" ) document.title = title.replace( "{screen}" , () => this.game.name ).replace( "{app}" , I18n.get( "app.title" ) );
		const channel = "game:" + id;
		if ( this.chat.channel !== channel ) this.chat.open( channel , this.game.name );
		this.showGame();
	},

	// The parts beside the felt, from the newest row (Table has it after a move).
	showGame() {
		if ( Table.game ) this.game = Table.game;
		const game = this.game;
		Dom.text( Dom.get( "play-name" ) , game.name );
		this.renderSeats();
		const mine = game.seats.find( ( seat ) => seat.user_id === this.me.id );
		const host = game.host_id === this.me.id;
		const player = Table.live && Table.live.you >= 0 ? Table.live.players[ Table.live.you ] : null;
		Dom.show( Dom.get( "play-leave" ) , game.status === "lobby" && Boolean( mine ) );
		Dom.show( Dom.get( "play-end" ) , host && game.status === "playing" );
		Dom.show( Dom.get( "play-delete" ) , host && game.status === "finished" );
		Dom.show( Dom.get( "play-replay" ) , game.status !== "lobby" );
		Dom.show( Dom.get( "play-mine" ) , game.status === "playing" && Boolean( player ) );
		if ( player ) Dom.get( "table-autoplay" ).checked = player.auto;
		Dom.get( "table-pace" ).value = mine && mine.pace_ms != null ? String( mine.pace_ms ) : "";
		PlayUndo.render( game );
		Dom.text( Dom.get( "play-settings" ) , Games.summary( game ) );
	},

	messageButton( id , name ) {
		const label = I18n.get( "chat.message_person" ).replace( "{name}" , () => name );
		return Dom.el( "button" , { class: "btn btn-sm btn-link p-1" , attrs: { type: "button" , "aria-label": label , title: label , "data-write": "" },
			children: [ Dom.el( "i" , { class: "bi bi-chat-dots" , attrs: { "aria-hidden": "true" } } ) ] , on: { click: () => { Chat.message( id ); } } } );
	},

	// A lobby's seats; once the cards are dealt, Table draws the players.
	renderSeats() {
		if ( this.game.status !== "lobby" ) {
			Table.renderPlayers();
			return;
		}
		Dom.swap( Dom.get( "play-seats" ) , ...this.game.seats.map( ( seat ) => {
			const name = Avatar.name( seat.user_id , seat.name );
			const children = [ Avatar.of( seat.user_id , seat.name , "sm" ) , Dom.el( "span" , { class: "me-auto text-truncate" , text: name } ) ];
			if ( seat.user_id === this.game.host_id ) children.push( Dom.badge( I18n.get( "games.host_badge" ) , "secondary" ) );
			if ( seat.user_id === this.me.id ) children.push( Dom.badge( I18n.get( "games.you_badge" ) , "primary" ) );
			else if ( seat.bot ) children.push( Dom.badge( Table.fill( "games.bot_level" , { level: I18n.get( "games.levels." + ( seat.level || "normal" ) ) } ) , "info" ) );
			else children.push( this.messageButton( seat.user_id , name ) );
			return Dom.el( "li" , { class: "list-group-item d-flex flex-wrap align-items-center gap-2" , attrs: { "data-key": "seat-" + seat.user_id } , children: children } );
		} ) );
	},

	// ---- your options --------------------------------------------------------

	// How long each bot's move stays up: the usual one on the Account screen,
	// and another for one table.
	paces: [ 0 , 300 , 800 , 1500 , 2500 ],
	paceName( ms ) { return I18n.get( "play.paces." + ms ); },
	initPace() {
		const usual = Dom.get( "account-pace" );
		const table = Dom.get( "table-pace" );
		const options = () => this.paces.map( ( ms ) => Dom.el( "option" , { text: this.paceName( ms ) , attrs: { value: String( ms ) } } ) );
		const own = Dom.el( "option" , { attrs: { value: "" } } );
		const label = () => Dom.text( own , I18n.get( "play.pace_usual" ).replace( "{pace}" , this.paceName( this.me.pace_ms ) ) );
		usual.replaceChildren( ...options() );
		table.replaceChildren( own , ...options() );
		usual.value = String( this.me.pace_ms );
		label();
		usual.addEventListener( "change" , async () => {
			const before = this.me.pace_ms;
			const set = async ( ms ) => {
				await Api.setPace( ms );
				this.me.pace_ms = ms;
				usual.value = String( ms );
				label();
			};
			const picked = Number( usual.value );
			try {
				await Undo.run( { label: I18n.get( "undo.pace" ) , do: () => set( picked ) , undo: () => set( before ) } );
			} catch ( error ) {
				usual.value = String( before );
				App.showError( error.message );
			}
		} );
		table.addEventListener( "change" , async () => {
			try {
				const reply = await Api.seatOptions( this.game.id , table.value === "" ? { clear_pace: true } : { pace_ms: Number( table.value ) } );
				Table.game = reply.game;
			} catch ( error ) {
				App.showError( error.message );
			}
			this.showGame();
		} );
	},

	// The host stops the game for everyone, after asking. It cannot be undone.
	async end() {
		if ( !( await Dom.confirm( I18n.get( "play.end_confirm" ) ) ) ) return;
		try {
			await Api.endGame( this.game.id );
		} catch ( error ) {
			App.showError( error.message );
			return;
		}
		this.closeSide();
		Dom.toast( I18n.get( "play.ended_toast" ) , "ok" );
		await this.load();
	},

	// Gives up the seat and goes back to the list; undo takes it again.
	async leave() {
		const game = this.game;
		try {
			await Undo.run( {
				label: I18n.get( "undo.game_leave" ),
				screen: "games",
				toast: true,
				do: () => Api.leaveGame( game.id ),
				undo: () => Api.joinGame( game.id ),
			} );
		} catch ( error ) {
			App.showError( error.message );
			return;
		}
		Dom.toast( I18n.get( "games.left_toast" ).replace( "{name}" , () => game.name ) , "ok" );
		Nav.go( "/games" );
	},

	// ---- the side panel ------------------------------------------------------

	chatShown() {
		const chat = Dom.get( "play-pane-chat" );
		return chat.classList.contains( "active" ) && chat.offsetParent !== null;
	},

	unread( on ) {
		Dom.show( Dom.get( "play-chat-dot" ) , on );
		Dom.show( Dom.get( "play-panel-dot" ) , on );
	},

	toggleSide() {
		if ( !Nav.wide.matches ) {
			bootstrap.Offcanvas.getOrCreateInstance( Dom.get( "play-side" ) ).toggle();
			return;
		}
		const hidden = document.documentElement.classList.toggle( "play-side-hidden" );
		try {
			window.localStorage.setItem( this.sideKey , hidden ? "hidden" : "shown" );
		} catch ( error ) { /* kept for this visit only */ }
		if ( this.chatShown() ) this.unread( false );
	},

	closeSide() {
		const panel = bootstrap.Offcanvas.getInstance( Dom.get( "play-side" ) );
		if ( panel ) panel.hide();
	},

	// The whole page goes fullscreen, so the navbar and the panel are still there.
	async toggleFullscreen() {
		try {
			if ( document.fullscreenElement ) await document.exitFullscreen();
			else await document.documentElement.requestFullscreen();
		} catch ( error ) {
			App.showError( error.message );
		}
	},

	fullscreenLabel() {
		const on = Boolean( document.fullscreenElement );
		Dom.text( Dom.get( "play-fullscreen" ).querySelector( "span" ) , I18n.get( on ? "play.exit_fullscreen" : "play.fullscreen" ) );
		Dom.get( "play-fullscreen" ).querySelector( ".bi" ).className = "bi " + ( on ? "bi-fullscreen-exit" : "bi-arrows-fullscreen" );
	},
};
