// The game itself, inside #felt: the other players around the table, the
// deck and the pile, your hand and whatever you are asked. Everything shown
// is the server's view (server/engine/view.go), and what can be pressed is
// what view.legal allows: this file holds no rules.
//
// Play (play.js) loads the views and hands them to show(); Replay (replay.js)
// shows older ones through showReplay() while the newest waits in live.
const Table = {
	me: null,
	game: null,
	view: null,
	live: null,
	// A move is being sent.
	busy: false,
	// The next card played calls UNO along with it.
	armed: false,
	// The question a card being played asks: { card , kind , pick }.
	asking: null,
	prompted: "",
	question: "",
	resulted: "",
	seats: new Map(),

	init( me ) {
		this.me = me;
		Cards.init();
		Hand.init( Dom.get( "table-hand" ) , ( id , landed ) => this.playCard( id , landed ) );
		const deck = Cards.el( null , { tag: "button" , class: "table-deck-card" } );
		deck.removeAttribute( "aria-hidden" );
		deck.id = "table-deck-button";
		deck.addEventListener( "click" , () => this.draw() );
		Dom.get( "table-deck" ).prepend( deck );
		Dom.onPress( Dom.get( "table-uno" ) , () => this.uno() );
		Dom.get( "table-start" ).addEventListener( "click" , ( event ) => Dom.busy( event.currentTarget , () => this.lobbyDo( () => Api.startGame( this.game.id ) ) ) );
		Dom.get( "table-join" ).addEventListener( "click" , ( event ) => Dom.busy( event.currentTarget , () => this.lobbyDo( () => Api.joinGame( this.game.id ) ) ) );
		Dom.get( "table-add-bot" ).addEventListener( "click" , ( event ) => Dom.busy( event.currentTarget , () => this.lobbyDo( () => Api.addBot( this.game.id , Dom.get( "table-bot-level" ).value ) ) ) );
		Dom.get( "table-copy" ).addEventListener( "click" , () => Dom.copy( Dom.get( "table-link" ) ) );
		Qr.toggle( Dom.get( "table-qr-button" ) , Dom.get( "table-qr" ) , Dom.get( "table-link" ) );
	},

	// ---- what to show --------------------------------------------------------

	// The game as Play loaded it: a lobby has no view.
	show( game , view ) {
		if ( this.game && this.game.id !== game.id ) this.close();
		this.game = game;
		const lobby = game.status === "lobby";
		Dom.show( Dom.get( "table-lobby" ) , lobby );
		Dom.show( Dom.get( "table-play" ) , !lobby );
		if ( lobby ) this.renderLobby();
		else if ( view ) this.take( view );
	},

	// A newer view, unless it is older than the one here.
	take( view ) {
		if ( this.live && view.version < this.live.version ) return;
		this.live = view;
		if ( Replay.active ) return;
		const before = this.view;
		this.view = view;
		this.render();
		if ( before && before.version < view.version ) this.animate( before , view );
	},

	showReplay( view ) {
		this.view = view;
		this.render();
	},

	// Another table, or none.
	close() {
		this.cancel();
		Hand.reset();
		this.view = this.live = null;
		this.game = null;
		this.armed = false;
		this.prompted = this.resulted = this.question = "";
		this.seats.clear();
		[ "table-left" , "table-top" , "table-right" , "table-pile" , "table-prompt" , "table-result" , "play-log" ].forEach( ( id ) => Dom.swap( Dom.get( id ) ) );
		Dom.text( Dom.get( "table-status" ) , "" );
		Dom.all( ".flyer" ).forEach( ( node ) => node.remove() );
	},

	// ---- words ---------------------------------------------------------------

	fill( key , values ) {
		return Object.entries( values || {} ).reduce( ( text , [ name , value ] ) => text.replace( "{" + name + "}" , () => String( value ) ) , I18n.get( key ) );
	},

	nameOf( seat ) {
		const player = this.view && this.view.players[ seat ];
		return player ? Avatar.name( player.user_id , player.name ) : "";
	},

	mine( seat ) { return this.view.you >= 0 && this.view.you === seat; },

	cards( count ) { return this.fill( count === 1 ? "table.card" : "table.cards" , { n: count } ); },

	// A log entry in words, "" for one that needs none. The line for your own
	// seat is log.<kind>_you.
	logLine( entry ) {
		const args = entry.args || {};
		let kind = entry.kind;
		if ( kind === "played" && args.jump ) kind = "jumped";
		if ( kind === "challenged" ) kind = args.bluff ? "challenge_won" : "challenge_lost";
		if ( kind === "seat_bot" && !args.by ) kind = "seat_bot_left";
		const you = entry.seat >= 0 && this.mine( entry.seat );
		const text = ( you && I18n.get( "log." + kind + "_you" ) ) || I18n.get( "log." + kind );
		if ( !text ) return "";
		const other = args.seat !== undefined ? args.seat : args.with;
		let card = args.card ? Cards.name( args.card ) : "";
		if ( card && args.color && Cards.wild( args.card ) ) card = this.fill( "log.wild_as" , { card: card , color: Cards.colorName( args.color ) } );
		const held = entry.private && entry.private.cards;
		return [ [ "name" , this.nameOf( entry.seat ) ] , [ "card" , card ] , [ "color" , args.color ? Cards.colorName( args.color ) : "" ],
			[ "cards" , held && held.length ? held.map( ( id ) => Cards.name( id ) ).join( ", " ) : this.cards( args.count || 0 ) ],
			[ "other" , other === undefined ? "" : this.mine( other ) ? I18n.get( "log.you" ) : this.nameOf( other ) ],
			[ "by" , args.by || "" ] , [ "points" , args.points ] , [ "score" , args.score ] , [ "round" , args.round ],
		].reduce( ( line , [ name , value ] ) => line.replace( "{" + name + "}" , () => String( value ) ) , text );
	},

	// What happens now, over your hand.
	statusText() {
		const view = this.view;
		const my = this.mine( view.turn );
		const name = this.nameOf( view.turn );
		if ( view.phase === "finished" ) return view.winner < 0 ? I18n.get( "table.status.ended" ) : this.mine( view.winner ) ? I18n.get( "table.status.won_you" ) : this.fill( "table.status.won" , { name: this.nameOf( view.winner ) } );
		if ( view.phase === "round_over" ) return view.round_winner < 0 ? I18n.get( "table.status.round_blocked" ) : this.mine( view.round_winner ) ? I18n.get( "table.status.round_you" ) : this.fill( "table.status.round" , { name: this.nameOf( view.round_winner ) } );
		if ( view.phase === "answer" ) return this.fill( my ? "table.status.answer_you" : "table.status.answer" , { name: name , cards: this.cards( view.pending ) } );
		if ( my && view.phase === "play" && view.legal && !view.legal.cards.length ) return I18n.get( "table.status.stuck_you" );
		if ( !my && view.legal && view.legal.jump_in ) return this.fill( "table.status.jump" , { name: name } );
		return this.fill( "table.status." + view.phase + ( my ? "_you" : "" ) , { name: name } );
	},

	// ---- drawing -------------------------------------------------------------

	render() {
		const view = this.view;
		if ( !view ) return;
		const legal = view.legal;
		if ( this.asking && !( legal && legal.cards.includes( this.asking.card ) ) ) this.cancel();
		if ( !legal || !legal.call_uno ) this.armed = false;
		const felt = Dom.get( "felt" );
		felt.classList.toggle( "is-mine" , this.mine( view.turn ) && !this.over() );
		felt.setAttribute( "data-color" , view.color || "" );
		this.renderSeats();
		this.renderCenter();
		this.renderMine();
		Hand.render( view , new Set( legal && !Replay.active ? legal.cards : [] ) );
		CardKeys.refresh();
		this.renderPrompt();
		this.renderResult();
		this.renderPlayers();
		this.renderLog();
	},

	over() { return this.view.phase === "round_over" || this.view.phase === "finished"; },

	// The others in the order play goes up through the seats, clockwise from
	// your left: up the left side, along the top, down the right.
	renderSeats() {
		const view = this.view;
		const count = view.players.length;
		const from = view.you >= 0 ? view.you : count - 1;
		const others = view.players.map( ( player , i ) => ( from + 1 + i ) % count ).slice( 0 , view.you >= 0 ? count - 1 : count );
		const side = others.length <= 3 ? 0 : others.length <= 6 ? 1 : 2;
		const places = { "table-left": others.slice( 0 , side ) , "table-top": others.slice( side , others.length - side ) , "table-right": others.slice( others.length - side ) };
		Object.entries( places ).forEach( ( [ id , list ] ) => {
			const holder = Dom.get( id );
			list.forEach( ( seat , i ) => {
				const node = this.seatNode( seat );
				if ( holder.children[ i ] !== node ) holder.insertBefore( node , holder.children[ i ] || null );
			} );
		} );
	},

	seatNode( seat ) {
		const view = this.view;
		const player = view.players[ seat ];
		let parts = this.seats.get( seat );
		if ( !parts ) {
			parts = {
				face: Dom.el( "span" , { class: "seat-face" } ) , name: Dom.el( "span" , { class: "seat-name" } ) , fan: Dom.el( "span" , { class: "seat-fan" } ),
				count: Dom.el( "span" , { class: "seat-count" } ) , score: Dom.el( "span" , { class: "seat-score" } ) , uno: Dom.el( "span" , { class: "seat-uno" , text: I18n.get( "table.uno" ) } ),
				bubble: Dom.el( "span" , { class: "seat-bubble" , attrs: { "aria-hidden": "true" } } ),
				grab: Dom.el( "button" , { class: "btn btn-danger btn-sm seat-catch" , text: I18n.get( "table.catch" ) , attrs: { type: "button" , "data-write": "" } , on: { click: () => this.move( { type: "catch" } ) } } ),
			};
			parts.node = Dom.el( "div" , { class: "seat" , attrs: { "data-seat": seat , role: "group" } , children: [
				parts.face , parts.name , Dom.el( "span" , { class: "seat-line" , children: [ parts.fan , parts.count ] } ) , parts.score , parts.uno , parts.grab , parts.bubble ] } );
			this.seats.set( seat , parts );
		}
		const name = this.nameOf( seat );
		const turn = view.turn === seat && !this.over();
		const label = this.fill( "table.seat_label" , { name: name , cards: this.cards( player.cards ) , score: player.score } ) + ( turn ? " " + I18n.get( "table.seat_turn" ) : "" );
		parts.node.setAttribute( "aria-label" , label );
		parts.node.classList.toggle( "is-turn" , turn );
		const person = Avatar.person( player.user_id , player.name );
		const look = JSON.stringify( [ player.user_id , person.display_name , person.avatar ] );
		if ( parts.look !== look ) Dom.swap( parts.face , Avatar.of( player.user_id , player.name , "md" ) );
		parts.look = look;
		Dom.text( parts.name , name );
		Dom.text( parts.count , player.cards );
		Dom.text( parts.score , view.options.target ? this.fill( "table.points" , { n: player.score } ) : "" );
		Dom.show( parts.uno , player.cards === 1 && player.called && !this.over() );
		const catching = view.exposed === seat && Boolean( view.legal && view.legal.catch ) && !Replay.active;
		Dom.show( parts.grab , catching );
		parts.node.classList.toggle( "is-exposed" , catching );
		// Backs, or the cards themselves once they may be seen.
		const held = player.hand && player.hand.length ? Hand.sorted( player.hand ) : null;
		const shown = held ? held.join( " " ) : String( Math.min( 6 , player.cards ) );
		if ( parts.shown !== shown ) Dom.swap( parts.fan , ...( held || new Array( Math.min( 6 , player.cards ) ).fill( null ) ).map( ( id ) => Cards.el( id ) ) );
		parts.fan.classList.toggle( "is-open" , Boolean( held ) );
		parts.shown = shown;
		return parts.node;
	},

	renderCenter() {
		const view = this.view;
		const pile = Dom.get( "table-pile" );
		const known = new Map( Array.from( pile.children ).map( ( node ) => [ node.getAttribute( "data-card" ) , node ] ) );
		const nodes = view.recent.map( ( id , i ) => {
			const node = known.get( id ) || Cards.el( id , { class: "pile-card" } );
			// Lying a little askew, the same way every time it is drawn.
			const tilt = i === view.recent.length - 1 && view.recent.length === 1 ? 0 : ( id.charCodeAt( 0 ) * 7 + id.charCodeAt( 1 ) * 13 + id.length * 5 + id.charCodeAt( id.length - 1 ) * 11 ) % 25 - 12;
			Dom.vars( node , { tilt: tilt + "deg" } );
			node.setAttribute( "aria-hidden" , String( i < view.recent.length - 1 ) );
			return node;
		} );
		if ( nodes.length !== pile.children.length || nodes.some( ( node , i ) => pile.children[ i ] !== node ) ) pile.replaceChildren( ...nodes );

		const legal = view.legal;
		const deck = Dom.get( "table-deck-button" );
		const may = Boolean( legal && legal.draw ) && !Replay.active;
		deck.disabled = !may;
		deck.classList.toggle( "is-wanted" , may && !legal.cards.length );
		deck.setAttribute( "aria-label" , this.fill( may ? "table.deck_draw" : "table.deck" , { n: view.deck_count } ) );
		Dom.text( Dom.get( "table-deck-count" ) , view.deck_count );

		const color = Dom.get( "table-color" );
		if ( color.getAttribute( "data-color" ) !== view.color ) {
			color.setAttribute( "data-color" , view.color );
			Dom.swap( color , view.color ? Cards.shape( view.color ) : null , Dom.el( "span" , { text: view.color ? Cards.colorName( view.color ) : I18n.get( "table.no_color" ) } ) );
		}
		const way = Dom.get( "table-direction" );
		way.classList.toggle( "is-back" , view.dir < 0 );
		way.setAttribute( "aria-label" , I18n.get( view.dir < 0 ? "table.direction_back" : "table.direction" ) );
		Dom.show( Dom.get( "table-pending" ) , view.phase === "answer" );
		Dom.text( Dom.get( "table-pending" ) , "+" + view.pending );
	},

	// Your own line over the hand: who you are, your points, and the UNO button.
	renderMine() {
		const view = this.view;
		const legal = view.legal;
		const seated = view.you >= 0;
		const line = Dom.get( "table-me" );
		line.classList.toggle( "is-watching" , !seated );
		const me = Dom.get( "table-me-name" );
		if ( !seated ) Dom.text( me , I18n.get( "table.watching" ) );
		else {
			const player = view.players[ view.you ];
			Dom.text( me , [ this.nameOf( view.you ) , this.cards( player.cards ) ].concat( view.options.target ? this.fill( "table.points" , { n: player.score } ) : [] ).join( I18n.get( "games.summary_separator" ) ) );
		}
		Dom.show( Dom.get( "table-me-uno" ) , seated && view.players[ view.you ].cards === 1 && view.players[ view.you ].called && !this.over() );
		const button = Dom.get( "table-uno" );
		const late = Boolean( legal && legal.uno );
		const open = Boolean( legal && ( legal.uno || legal.call_uno ) ) && !Replay.active;
		// Its room is kept at a table where UNO is called by hand, so nothing
		// moves when it can be pressed.
		Dom.show( button , seated && !view.options.auto_uno );
		button.disabled = !open;
		button.classList.toggle( "is-late" , late );
		button.classList.toggle( "is-armed" , this.armed );
		button.setAttribute( "aria-pressed" , String( this.armed ) );
		button.setAttribute( "title" , I18n.get( late ? "table.uno_late" : this.armed ? "table.uno_armed" : "table.uno_hint" ) );
	},

	button( key , tone , run , values ) {
		return Dom.el( "button" , { class: "btn " + tone , text: this.fill( key , values ) , attrs: { type: "button" , "data-write": "" } , on: { click: run } } );
	},

	colorButtons( pick ) {
		return Dom.el( "div" , { class: "color-picker" , attrs: { role: "group" , "aria-label": I18n.get( "table.pick_color" ) } , children: Cards.colors.map( ( color ) =>
			Dom.el( "button" , { class: "btn color-choice" , attrs: { type: "button" , "data-color": color } , on: { click: () => pick( color ) } , children: [ Cards.shape( color ) , Dom.el( "span" , { text: Cards.colorName( color ) } ) ] } ) ) } );
	},

	// What you are asked, or may do besides playing a card.
	renderPrompt() {
		this.drawPrompt();
		Dom.text( Dom.get( "table-status" ) , CardKeys.text() || this.question || this.statusText() );
	},

	drawPrompt() {
		const view = this.view;
		const legal = Replay.active ? null : view.legal;
		const player = view.you >= 0 ? view.players[ view.you ] : null;
		const state = [ this.asking && this.asking.kind + this.asking.card , view.phase , view.turn === view.you , view.pending , player && player.auto ];
		if ( legal ) state.push( legal.draw , legal.pass , legal.accept , legal.challenge , legal.color , legal.cards.length > 0 , legal.bluff );
		// The bots wait after an undo, until a person moves or says go on.
		const held = !Replay.active && Boolean( player ) && this.game.undo.bot_waiting && !this.asking;
		state.push( held );
		if ( this.asking && this.asking.kind === "swap" ) state.push( view.players.map( ( one ) => one.cards ) );
		const key = JSON.stringify( state );
		if ( key === this.prompted ) return;
		this.prompted = key;
		// The question itself goes in the status line, so nothing changes height.
		this.question = "";
		const nodes = [];
		if ( this.asking ) {
			const asking = this.asking;
			if ( asking.kind === "color" ) {
				this.question = I18n.get( legal && legal.bluff && Cards.parse( asking.card ).kind === "F" ? "table.pick_color_bluff" : "table.pick_color" );
				nodes.push( this.colorButtons( ( color ) => asking.pick( { color: color } ) ) );
			} else {
				this.question = I18n.get( "table.pick_swap" );
				nodes.push( ...legal.swap.map( ( seat ) => Dom.el( "button" , { class: "btn btn-outline-primary swap-choice" , attrs: { type: "button" } , on: { click: () => asking.pick( { target: seat } ) } , children: [
					Avatar.of( view.players[ seat ].user_id , view.players[ seat ].name , "sm" ) , Dom.el( "span" , { text: this.fill( "table.swap_choice" , { name: this.nameOf( seat ) , n: view.players[ seat ].cards } ) } ) ] } ) ) );
			}
			nodes.push( this.button( "table.cancel" , "btn-outline-secondary" , () => asking.pick( null ) ) );
		} else if ( legal && !this.over() ) {
			if ( player.auto ) {
				this.question = I18n.get( "table.auto_on" );
				nodes.push( this.button( "table.auto_stop" , "btn-primary" , () => this.setAuto( false ) ) );
			} else if ( legal.color ) {
				this.question = I18n.get( "table.pick_first" );
				nodes.push( this.colorButtons( ( color ) => this.move( { type: "color" , color: color } ) ) );
			} else if ( legal.accept ) {
				if ( legal.cards.length ) this.question = I18n.get( "table.may_stack" );
				nodes.push( this.button( "table.accept" , "btn-primary" , () => this.move( { type: "accept" } ) , { cards: this.cards( view.pending ) } ) );
				if ( legal.challenge ) nodes.push( this.button( "table.challenge" , "btn-outline-danger" , () => this.move( { type: "challenge" } ) ) );
			} else if ( legal.pass ) nodes.push( this.button( "table.keep" , "btn-primary" , () => this.move( { type: "pass" } ) ) );
			else if ( legal.draw ) nodes.push( this.button( "table.draw" , legal.cards.length ? "btn-outline-primary" : "btn-primary" , () => this.draw() ) );
		}
		if ( held ) {
			this.question = I18n.get( "table.held" );
			nodes.push( this.button( "table.resume" , "btn-primary" , () => PlayUndo.resume() ) );
		}
		Dom.swap( Dom.get( "table-prompt" ) , ...nodes );
	},

	// After a round, or the game: who won, the points, and what each held.
	renderResult() {
		const view = this.view;
		const holder = Dom.get( "table-result" );
		const shown = this.over() && !Replay.active;
		Dom.show( holder , shown );
		Dom.get( "felt" ).classList.toggle( "is-over" , shown );
		const key = shown ? view.version + view.phase + view.you : "";
		if ( key === this.resulted ) return;
		this.resulted = key;
		if ( !shown ) {
			Dom.swap( holder );
			return;
		}
		const points = view.options.target > 0;
		const order = view.players.map( ( player , seat ) => seat ).sort( ( a , b ) => ( b === view.winner ) - ( a === view.winner ) || view.players[ b ].score - view.players[ a ].score || view.players[ a ].cards - view.players[ b ].cards );
		const rows = order.map( ( seat ) => {
			const player = view.players[ seat ];
			const won = seat === ( view.phase === "finished" ? view.winner : view.round_winner );
			return Dom.el( "li" , { class: "result-row" + ( won ? " is-winner" : "" ) , children: [
				Avatar.of( player.user_id , player.name , "sm" ),
				Dom.el( "span" , { class: "result-name" , text: this.nameOf( seat ) } ),
				Dom.el( "span" , { class: "result-cards" , children: Hand.sorted( player.hand || [] ).map( ( id ) => Cards.el( id ) ) } ),
				points ? Dom.el( "strong" , { class: "result-score" , text: player.score } ) : Dom.el( "span" ),
			] } );
		} );
		const nodes = [ Dom.el( "h3" , { class: "h5 mb-0" , text: this.statusText() } ) ];
		if ( view.round_winner >= 0 ) nodes.push( Dom.el( "p" , { class: "small text-body-secondary mb-0" , text: this.fill( points ? "table.round_points" : "table.round_value" , { n: view.round_points , target: view.options.target } ) } ) );
		nodes.push( Dom.el( "ol" , { class: "result-list list-unstyled mb-0" , children: rows } ) );
		const buttons = [];
		if ( view.legal && view.legal.next_round ) buttons.push( this.button( "table.next_round" , "btn-primary" , () => this.move( { type: "next_round" } ) ) );
		if ( view.phase === "finished" ) {
			buttons.push( Dom.el( "a" , { class: "btn btn-primary" , text: I18n.get( "table.back" ) , attrs: { href: "/games" } } ) );
			buttons.push( Dom.el( "button" , { class: "btn btn-outline-primary" , text: I18n.get( "replay.watch" ) , attrs: { type: "button" } , on: { click: () => Replay.enter( 0 ) } } ) );
		}
		if ( buttons.length ) nodes.push( Dom.el( "div" , { class: "d-flex flex-wrap justify-content-center gap-2" , children: buttons } ) );
		Dom.swap( holder , ...nodes );
	},

	// The Players tab, once the cards are dealt (play.js draws a lobby's).
	renderPlayers() {
		const view = this.view;
		const game = this.game;
		if ( !view || !game || game.status === "lobby" ) return;
		const badge = ( key , tone ) => Dom.badge( I18n.get( key ) , tone );
		Dom.swap( Dom.get( "play-seats" ) , ...view.players.map( ( player , seat ) => {
			const badges = [];
			if ( player.user_id === game.host_id ) badges.push( badge( "games.host_badge" , "secondary" ) );
			if ( this.mine( seat ) ) badges.push( badge( "games.you_badge" , "primary" ) );
			if ( player.bot ) badges.push( Dom.badge( this.fill( "games.bot_level" , { level: I18n.get( "games.levels." + ( player.level || "normal" ) ) } ) , "info" ) );
			else if ( player.auto ) badges.push( badge( "games.auto_badge" , "info" ) );
			const line = [ this.cards( player.cards ) ].concat( view.options.target ? this.fill( "table.points" , { n: player.score } ) : [] ).join( I18n.get( "games.summary_separator" ) );
			const children = [ Avatar.of( player.user_id , player.name , "sm" ),
				Dom.el( "span" , { class: "me-auto min-w-0" , children: [ Dom.el( "span" , { class: "d-block text-truncate" , text: this.nameOf( seat ) } ) , Dom.el( "span" , { class: "small text-body-secondary" , text: line } ) ] } ) ].concat( badges );
			if ( !player.bot && !this.mine( seat ) ) children.push( Play.messageButton( player.user_id , this.nameOf( seat ) ) );
			const hand = this.handOver( player , seat );
			if ( hand ) children.push( hand );
			return Dom.el( "li" , { class: "list-group-item d-flex flex-wrap align-items-center gap-2" + ( view.turn === seat && !this.over() ? " player-turn" : "" ) , attrs: { "data-key": "seat-" + seat } , children: children } );
		} ) );
	},

	// The host, or an admin, has a bot play on for somebody who has gone, and
	// gives the seat back.
	handOver( player , seat ) {
		const game = this.game;
		const host = game.host_id === this.me.id;
		const held = game.seats[ seat ] || {};
		if ( game.status !== "playing" || Replay.active || !( host || game.may_admin ) || this.mine( seat ) ) return null;
		if ( player.bot && !held.human ) return null;
		const bot = !player.bot;
		return Dom.el( "button" , { class: "btn btn-sm btn-outline-secondary" , text: I18n.get( bot ? "play.hand_to_bot" : "play.give_back" ) , attrs: { type: "button" , "data-write": "" } , on: { click: async () => {
			const name = this.nameOf( seat );
			try {
				if ( host ) await Api.hostSeatBot( game.id , seat , bot );
				else await Api.adminSeatBot( game.id , seat , bot );
			} catch ( error ) {
				App.showError( error.message );
				return;
			}
			Dom.toast( this.fill( bot ? "play.handed_toast" : "play.given_back_toast" , { name: name } ) , "ok" );
			await Play.load();
		} } } );
	},

	// Every line so far, the newest last. Pressing one opens the replay there.
	renderLog() {
		if ( !this.live ) return;
		const log = Dom.get( "play-log" );
		const last = log.lastElementChild ? Number( log.lastElementChild.getAttribute( "data-n" ) ) : -1;
		const down = log.scrollHeight - log.scrollTop - log.clientHeight < 40;
		const lines = this.live.log.filter( ( entry ) => entry.n > last ).map( ( entry ) => {
			const text = this.logLine( entry );
			return text && Dom.el( "li" , { class: "game-log-line" , text: text , attrs: { "data-n": entry.n , "data-v": entry.v , role: "button" , tabindex: "0" , title: I18n.get( "replay.open_hint" ) } } );
		} ).filter( Boolean );
		log.append( ...lines );
		if ( down && lines.length && !Replay.active ) log.scrollTop = log.scrollHeight;
	},

	// ---- the lobby -----------------------------------------------------------

	renderLobby() {
		const game = this.game;
		const host = game.host_id === this.me.id;
		const seated = game.seats.some( ( seat ) => seat.user_id === this.me.id );
		const full = game.seats.length >= game.max_players;
		Dom.text( Dom.get( "table-lobby-text" ) , this.fill( "lobby.seated" , { n: game.seats.length , max: game.max_players } ) );
		Dom.text( Dom.get( "table-lobby-settings" ) , Games.summary( game ) );
		Dom.text( Dom.get( "table-lobby-hint" ) , I18n.get( game.seats.length < 2 ? "lobby.need_two" : host ? "lobby.ready" : "lobby.waiting" ) );
		Dom.swap( Dom.get( "table-lobby-seats" ) , ...game.seats.map( ( seat ) => {
			const name = Avatar.name( seat.user_id , seat.name );
			const children = [ Avatar.of( seat.user_id , seat.name , "sm" ) , Dom.el( "span" , { text: name } ) ];
			if ( seat.bot ) children.push( Dom.el( "span" , { class: "small text-body-secondary" , text: I18n.get( "games.levels." + ( seat.level || "normal" ) ) } ) );
			if ( seat.bot && host ) {
				const label = this.fill( "lobby.remove_bot" , { name: name } );
				children.push( Dom.el( "button" , { class: "btn-close" , attrs: { type: "button" , "aria-label": label , title: label , "data-write": "" } , on: { click: () => this.lobbyDo( () => Api.removeBot( game.id , seat.user_id ) ) } } ) );
			}
			return Dom.el( "li" , { class: "lobby-seat" , attrs: { "data-key": "lobby-" + seat.user_id } , children: children } );
		} ) );
		Dom.show( Dom.get( "table-bots" ) , host && !full );
		Dom.show( Dom.get( "table-start" ) , host );
		Dom.get( "table-start" ).disabled = game.seats.length < 2;
		Dom.show( Dom.get( "table-join" ) , !seated && !full );
		const link = window.location.origin + "/games/" + encodeURIComponent( game.id );
		if ( Dom.get( "table-link" ).textContent !== link ) Dom.text( Dom.get( "table-link" ) , link );
	},

	async lobbyDo( run ) {
		try {
			await run();
		} catch ( error ) {
			App.showError( error.message );
		}
		await Play.load();
	},

	// ---- moves ---------------------------------------------------------------

	// Sends a move and shows the answer, once wait (a card in the air) is over.
	// The server's reason for a refusal is a toast, and the table is read
	// again: somebody else was quicker.
	async move( move , wait ) {
		if ( this.busy || !this.game || Replay.active ) return false;
		this.busy = true;
		try {
			const [ reply ] = await Promise.all( [ Api.gameMove( this.game.id , move ) , wait ] );
			this.game = reply.game;
			this.take( reply.view );
			Play.showGame();
			return true;
		} catch ( error ) {
			Dom.toast( error.message.charAt( 0 ).toUpperCase() + error.message.slice( 1 ) , "error" );
			Play.loadSoon();
			return false;
		} finally {
			this.busy = false;
		}
	},

	draw() {
		const legal = this.view && this.view.legal;
		if ( !legal || !legal.draw || this.asking ) return false;
		return this.move( { type: "draw" } );
	},

	// Before the card is played the button arms the call; after it, it calls.
	uno() {
		const legal = this.view && this.view.legal;
		if ( !legal || Replay.active ) return false;
		if ( legal.uno ) return this.move( { type: "uno" } );
		if ( !legal.call_uno ) return false;
		this.armed = !this.armed;
		this.renderMine();
		return undefined;
	},

	// From the hand. A wild asks for its color, and a 7 that swaps for whom,
	// while the card lies on the pile.
	async playCard( id , landed ) {
		const card = Cards.parse( id );
		const legal = this.view.legal;
		let choice = {};
		if ( !card.color ) choice = await this.ask( id , "color" );
		else if ( card.kind === "7" && this.view.hand.length > 1 && legal.swap.length ) choice = legal.swap.length === 1 ? { target: legal.swap[ 0 ] } : await this.ask( id , "swap" );
		if ( !choice ) return false;
		const move = Object.assign( { type: "play" , card: id } , choice );
		if ( this.armed ) move.uno = true;
		this.armed = false;
		return this.move( move , landed );
	},

	ask( card , kind ) {
		this.cancel();
		return new Promise( ( resolve ) => {
			this.asking = { card: card , kind: kind , pick: ( choice ) => {
				this.asking = null;
				resolve( choice );
				if ( this.view ) this.renderPrompt();
			} };
			this.renderPrompt();
			const first = Dom.get( "table-prompt" ).querySelector( "button" );
			if ( first ) first.focus( { preventScroll: true } );
		} );
	},

	cancel() {
		if ( this.asking ) this.asking.pick( null );
	},

	async setAuto( on ) {
		try {
			const reply = await Api.seatOptions( this.game.id , { autoplay: on } );
			this.game = reply.game;
			this.take( reply.view );
			Play.showGame();
		} catch ( error ) {
			App.showError( error.message );
		}
	},

	// ---- movement ------------------------------------------------------------

	// Where the top card of the pile lies: its middle, width and tilt.
	pileSlot() {
		const rect = Dom.get( "table-pile" ).getBoundingClientRect();
		return { cx: rect.left + rect.width / 2 , cy: rect.top + rect.height / 2 , width: rect.width , r: 0 };
	},

	spot( seat ) {
		const parts = this.seats.get( seat );
		// A small screen shows a seat's count but not its cards.
		const node = this.mine( seat ) ? Dom.get( "table-hand" ) : parts && ( parts.fan.offsetWidth ? parts.fan : parts.count );
		return node ? node.getBoundingClientRect() : null;
	},

	// A card from one place to another, over everything.
	async fly( id , from , to , delay ) {
		if ( !from || !to ) return;
		const node = Cards.el( id , { class: "flyer" } );
		const width = Math.min( 90 , Dom.get( "table-pile" ).offsetWidth || 72 );
		Dom.vars( node , { "card-w": width + "px" } );
		document.body.appendChild( node );
		const at = ( rect , scale ) => "translate(" + ( rect.left + rect.width / 2 - width / 2 ) + "px," + ( rect.top + rect.height / 2 - width * 0.7 ) + "px) scale(" + scale + ")";
		await Motion.animate( node , [ { transform: at( from , 0.45 ) , opacity: 0.6 } , { transform: at( to , 1 ) , opacity: 1 } ] , { duration: 320 , delay: delay , easing: "cubic-bezier(.2,.8,.25,1)" , fill: "both" } );
		node.remove();
	},

	// What was said at a seat, for a moment.
	bubble( seat , key ) {
		const parts = this.seats.get( seat );
		const node = this.mine( seat ) ? Dom.get( "table-me-bubble" ) : parts && parts.bubble;
		const text = I18n.get( "table.bubble." + key );
		if ( !node || !text ) return;
		Dom.text( node , text );
		node.classList.add( "is-shown" );
		clearTimeout( node.timer );
		node.timer = setTimeout( () => node.classList.remove( "is-shown" ) , 1800 );
	},

	// What happened between two views, as cards moving and words at the seats.
	animate( before , view ) {
		if ( document.hidden || before.you !== view.you ) return;
		const last = before.log.length ? before.log[ before.log.length - 1 ].n : -1;
		const news = view.log.filter( ( entry ) => entry.n > last ).slice( -12 );
		const deck = Dom.get( "table-deck-button" ).getBoundingClientRect();
		const pile = Dom.get( "table-pile" ).getBoundingClientRect();
		let delay = 0;
		news.forEach( ( entry ) => {
			const args = entry.args || {};
			if ( entry.kind === "played" && !this.mine( entry.seat ) ) {
				const top = args.card === view.top ? Dom.get( "table-pile" ).lastElementChild : null;
				if ( top && !Motion.reduced() ) top.classList.add( "is-coming" );
				this.fly( args.card , this.spot( entry.seat ) , pile , delay ).then( () => { if ( top ) top.classList.remove( "is-coming" ); } );
				delay += 160;
				if ( args.jump ) this.bubble( entry.seat , "jump" );
				if ( args.uno ) this.bubble( entry.seat , "uno" );
			} else if ( entry.kind === "drew" || entry.kind === "took" ) {
				for ( let i = 0; i < Math.min( 4 , args.count ) && !this.mine( entry.seat ); i++ ) {
					this.fly( null , deck , this.spot( entry.seat ) , delay );
					delay += 70;
				}
			} else if ( entry.kind === "caught" ) this.bubble( args.seat , "caught" );
			else if ( entry.kind === "challenged" ) this.bubble( entry.seat , args.bluff ? "challenge_won" : "challenge_lost" );
			else this.bubble( entry.seat , entry.kind );
		} );
	},
};
