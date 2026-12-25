// Playing a card by typing it, when there is one you can play:
//
//   9 , g9 , 9g    a number, with its color or without
//   s v +2         skip, reverse, draw two, with a color or without
//   w +4           wild, wild draw four
//   Tab / arrows   the next card you can play (the arrows are in play_keys.js)
//   Enter          play the card picked; with none, draw, then keep the card drawn
//   Shift, Esc     let it go
//
// The color can be left off when only one card you can play fits: following
// green, 9 is the green 9. When two could be meant, the line over your hand
// names them. Copies of the same card count as one.
//
// While a color is asked for, r, y, g and b name it.
//
// A key pressed with nothing typed goes to the shortcuts first, so any key a
// person chose for something else on the Shortcuts screen keeps working. Once a
// card is started, its keys come here first: d after g is the green draw two.
const CardKeys = {
	typed: "",
	color: "",
	// A kind as Cards has it, or "+" for a +2 or +4 not finished yet.
	kind: "",
	// Shift pressed and let go with nothing in between.
	shiftAlone: false,

	init() {
		document.addEventListener( "keydown" , ( event ) => {
			this.shiftAlone = event.key === "Shift" && !event.repeat;
			if ( this.typed && this.onKey( event ) ) event.stopPropagation();
		} , true );
		document.addEventListener( "keydown" , ( event ) => { if ( !this.typed && !event.defaultPrevented ) this.onKey( event ); } );
		document.addEventListener( "keyup" , ( event ) => {
			if ( event.key === "Shift" && this.shiftAlone && this.active( event ) ) this.clear();
			this.shiftAlone = false;
		} );
		document.addEventListener( "pointerdown" , () => { this.shiftAlone = false; } );
	},

	active( event ) {
		return Boolean( PlayKeys.legal() ) && !Undo.typing( event.target );
	},

	// True when the key was used.
	onKey( event ) {
		if ( event.ctrlKey || event.metaKey || event.altKey || event.isComposing || Shortcuts.capturing || !this.active( event ) ) return false;
		const used = this.press( event , event.key.length === 1 ? event.key.toLowerCase() : event.key );
		if ( used ) event.preventDefault();
		return used;
	},

	press( event , key ) {
		const letter = "rygb".includes( key ) ? key.toUpperCase() : "";
		const choice = letter && document.querySelector( "#table-prompt .color-choice[data-color=\"" + letter + "\"]" );
		if ( choice ) {
			if ( !event.repeat ) choice.click();
			return true;
		}
		if ( Table.asking ) return false;
		if ( key === "Enter" && !this.typed && !Hand.selected ) return this.drawOrKeep( event );
		if ( !Hand.legal.size ) return false;
		if ( key === "Escape" ) return this.clear();
		// On a button outside the hand, Enter and Tab are that button's.
		const ours = event.target === document.body || Boolean( event.target.closest && event.target.closest( "#table-hand" ) );
		if ( key === "Tab" ) return ours && this.tab( event.shiftKey ? -1 : 1 );
		if ( key === "Enter" ) return ours && this.enter( event );
		if ( key === "Backspace" && this.typed ) return this.clear();
		if ( letter ) return this.type( key , letter , "" );
		if ( /^[0-9sv+w]$/.test( key ) || ( key === "d" && this.color && !this.kind ) ) return this.type( key , "" , key === "d" ? "D" : key.toUpperCase() );
		return false;
	},

	// One more key of a card. A color or a kind there already starts a new one.
	type( key , color , kind ) {
		if ( ( this.kind === "+" || this.kind === "W" ) && ( kind === "4" || ( kind === "2" && this.kind === "+" ) ) ) {
			this.kind = kind === "4" ? "F" : "D";
			this.typed += key;
		} else {
			if ( color ? this.color : this.kind ) this.typed = this.color = this.kind = "";
			this.typed += key;
			if ( color ) this.color = color;
			else this.kind = kind;
		}
		const found = this.found();
		Hand.pick( found.length === 1 ? found[ 0 ] : null );
		Table.renderPrompt();
		return true;
	},

	// The cards you can play that fit what was typed, one of each face.
	found() {
		const faces = new Set();
		return Hand.order.filter( ( id ) => {
			const card = Cards.parse( id );
			const fits = Hand.playable( id ) && ( !this.color || card.color === this.color ) && ( !this.kind || card.kind === this.kind || ( this.kind === "+" && "DF".includes( card.kind ) ) );
			if ( !fits || faces.has( card.face ) ) return false;
			faces.add( card.face );
			return true;
		} );
	},

	// What is typed, in words, for the line over the hand.
	text() {
		if ( !this.typed ) return "";
		const found = this.found();
		const names = found.map( ( id ) => Cards.name( id ) );
		const typed = this.typed;
		if ( !names.length ) return Table.fill( "card_keys.none" , { typed: typed } );
		if ( names.length === 1 ) return Table.fill( "card_keys.preview" , { typed: typed , card: names[ 0 ] } );
		const cards = Table.fill( "card_keys.or" , { first: names.slice( 0 , -1 ).join( ", " ) , last: names[ names.length - 1 ] } );
		return Table.fill( this.color || this.kind === "+" ? "card_keys.which_draw" : "card_keys.which" , { typed: typed , cards: cards } );
	},

	forget() { this.typed = this.color = this.kind = ""; },

	// False when there was nothing to let go of.
	clear() {
		if ( !this.typed && !Hand.selected ) return false;
		this.forget();
		Hand.pick( null );
		Table.renderPrompt();
		return true;
	},

	// The table changed under what was typed.
	refresh() {
		if ( this.typed && ( !Hand.legal.size || !Hand.selected ) ) this.forget();
	},

	// At either end Tab goes on to the rest of the page.
	tab( delta ) {
		const open = Hand.order.filter( ( id ) => Hand.playable( id ) );
		if ( Hand.selected === open[ delta > 0 ? open.length - 1 : 0 ] ) return false;
		return this.step( delta );
	},

	step( delta ) {
		this.forget();
		const moved = Hand.step( delta );
		Table.renderPrompt();
		return moved;
	},

	// Enter with no card picked. On a card you can play it still picks that
	// card, and on any other button it is that button's.
	drawOrKeep( event ) {
		const control = event.target.closest && event.target.closest( "button, a, summary, [role=\"tab\"]" );
		const card = control && control.closest( "#table-hand" );
		if ( control && !card && !control.closest( "#table-deck" ) ) return false;
		if ( card && Hand.order.some( ( id ) => Hand.playable( id ) && Hand.nodes.get( id ) === control ) ) return false;
		const legal = PlayKeys.legal();
		if ( !legal.draw && !legal.pass ) return false;
		// Holding the key down must not draw and keep in one go.
		if ( !event.repeat ) Table.move( { type: legal.pass ? "pass" : "draw" } );
		return true;
	},

	enter( event ) {
		if ( !Hand.selected ) return Boolean( this.typed );
		if ( event.repeat ) return true;
		const id = Hand.selected;
		this.forget();
		Hand.tap( id );
		Table.renderPrompt();
		return true;
	},
};
CardKeys.init();
