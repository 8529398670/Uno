// Your hand, fanned along the bottom of the table. Cards are kept by id
// between drawings, so when one is played the rest slide together. Places are
// worked out here and handed to css/table.css as custom properties.
//
// A card is played by tapping it twice, or by picking it up and throwing it
// at the pile (fling.js). Let go short of the table and it springs back. The
// server has the last word: a refused card comes back to the hand.
const Hand = {
	element: null,
	// Plays a card: play( id , landed ) answers whether it stayed played.
	play: null,
	nodes: new Map(),
	order: [],
	selected: null,
	legal: new Set(),
	press: null,
	// Cards on their way to the pile: out of the fan until the answer comes.
	launching: new Set(),
	round: 0,
	sortKey: "uno.sort",
	sort: "color",

	init( element , play ) {
		this.element = element;
		this.play = play;
		try {
			if ( window.localStorage.getItem( this.sortKey ) === "face" ) this.sort = "face";
		} catch ( error ) { /* no storage: the usual order */ }
		element.addEventListener( "pointerdown" , ( event ) => this.onDown( event ) );
		// Followed on the window: a held card travels far outside the hand.
		window.addEventListener( "pointermove" , ( event ) => this.onMove( event ) );
		window.addEventListener( "pointerup" , ( event ) => this.onUp( event ) );
		window.addEventListener( "pointercancel" , ( event ) => this.onCancel( event ) );
		// Enter or Space on a focused card is a click with detail 0; a pointer's
		// taps are handled in onUp.
		element.addEventListener( "click" , ( event ) => {
			const card = event.target.closest( ".playing-card" );
			if ( card && event.detail === 0 ) this.tap( card.getAttribute( "data-card" ) );
		} );
		new ResizeObserver( () => this.layout() ).observe( element );
	},

	reset() {
		if ( this.press && this.press.body ) Fling.remove( this.press.body );
		this.press = null;
		this.nodes.forEach( ( node ) => node.remove() );
		this.nodes.clear();
		this.launching.clear();
		this.order = [];
		this.selected = null;
		this.round = 0;
	},

	// By color then face, or by face then color; wilds last.
	sorted( ids ) {
		const rank = ( id ) => {
			const card = Cards.parse( id );
			if ( !card.color ) return 1000 + ( card.kind === "F" ? 1 : 0 );
			const color = Cards.colors.indexOf( card.color );
			const face = Cards.faces.indexOf( card.kind );
			return this.sort === "face" ? face * 10 + color : color * 20 + face;
		};
		return ids.slice().sort( ( a , b ) => rank( a ) - rank( b ) || ( a < b ? -1 : 1 ) );
	},

	setSort( sort ) {
		this.sort = sort;
		try {
			window.localStorage.setItem( this.sortKey , sort );
		} catch ( error ) { /* kept for this visit only */ }
		if ( Table.view ) this.render( Table.view , this.legal );
	},

	// legal is the ids that can be played now.
	render( view , legal ) {
		const ids = this.sorted( view.hand );
		const keep = new Set( ids );
		const dealt = view.round !== this.round;
		this.round = view.round;
		this.legal = legal;
		this.nodes.forEach( ( node , id ) => {
			if ( keep.has( id ) ) return;
			if ( this.press && this.press.id === id ) this.drop();
			node.remove();
			this.nodes.delete( id );
			this.launching.delete( id );
		} );
		let fresh = 0;
		ids.forEach( ( id , index ) => {
			let node = this.nodes.get( id );
			if ( !node ) {
				node = Cards.el( id , { tag: "button" , class: "is-dealt" } );
				this.nodes.set( id , node );
				Dom.vars( node , { deal: fresh++ } );
				node.addEventListener( "animationend" , () => node.classList.remove( "is-dealt" ) , { once: true } );
			}
			if ( this.element.children[ index ] !== node ) this.element.insertBefore( node , this.element.children[ index ] || null );
		} );
		if ( dealt || !legal.has( this.selected ) ) this.selected = null;
		this.order = ids.filter( ( id ) => !this.launching.has( id ) );
		this.paint();
		this.layout();
	},

	paint() {
		const live = this.legal.size > 0;
		this.nodes.forEach( ( node , id ) => {
			node.classList.toggle( "is-playable" , this.legal.has( id ) );
			node.classList.toggle( "is-blocked" , live && !this.legal.has( id ) );
			node.classList.toggle( "is-selected" , this.selected === id );
			node.classList.toggle( "is-launched" , this.launching.has( id ) );
			node.setAttribute( "aria-pressed" , String( this.selected === id ) );
			node.setAttribute( "aria-disabled" , String( !this.legal.has( id ) ) );
		} );
	},

	// One row while every card keeps enough of its corner to be read and tapped,
	// then two, then three, on smaller cards; the hand's height never changes.
	layout() {
		const count = this.order.length;
		const width = this.element.clientWidth;
		if ( !count || !width ) return;
		const full = parseFloat( window.getComputedStyle( this.element ).getPropertyValue( "--hand-card-w" ) ) || 72;
		const gutter = 12;
		let rows = 1;
		let card = full;
		let per = count;
		for ( ; rows <= 3; rows++ ) {
			card = full * [ 1 , 0.8 , 0.68 ][ rows - 1 ];
			per = Math.ceil( count / rows );
			if ( per < 2 || ( width - gutter * 2 - card ) / ( per - 1 ) >= card * 0.4 || rows === 3 ) break;
		}
		Dom.vars( this.element , { "row-card-w": card.toFixed( 1 ) + "px" } );
		this.order.forEach( ( id , i ) => {
			const row = Math.floor( i / per );
			const at = i - row * per;
			const span = Math.min( per , count - row * per );
			const step = span > 1 ? Math.min( card * 0.68 , ( width - gutter * 2 - card ) / ( span - 1 ) ) : 0;
			const left = ( width - card - step * ( span - 1 ) ) / 2;
			// A gentle arc: tilted and lower toward the ends.
			const t = span > 1 ? ( at * 2 ) / ( span - 1 ) - 1 : 0;
			const bend = rows > 1 ? 3 : 7;
			Dom.vars( this.nodes.get( id ) , {
				x: ( left + step * at ).toFixed( 1 ) + "px" , y: ( t * t * bend - ( rows - 1 - row ) * card * 0.62 ).toFixed( 1 ) + "px",
				r: ( t * bend * Math.min( 1 , span / 6 ) ).toFixed( 2 ) + "deg" , z: i + 1,
			} );
		} );
	},

	playable( id ) { return this.legal.has( id ) && !this.launching.has( id ); },

	tiltOf( node ) { return parseFloat( node.style.getPropertyValue( "--r" ) ) || 0; },

	// ---- the pointer ---------------------------------------------------------

	onDown( event ) {
		const card = event.target.closest( ".playing-card" );
		if ( !card || event.button > 0 || this.press ) return;
		const id = card.getAttribute( "data-card" );
		if ( this.launching.has( id ) ) return;
		this.press = { id: id , card: card , pointer: event.pointerId , x: event.clientX , y: event.clientY , samples: [] , body: null };
		this.sample( event );
		if ( this.playable( id ) ) card.classList.add( "is-pressed" );
	},

	sample( event ) {
		this.press.samples.push( { x: event.clientX , y: event.clientY , t: event.timeStamp } );
		if ( this.press.samples.length > 16 ) this.press.samples.shift();
	},

	// The pointer's speed over the last 70 ms, in px/s: what a throw carries.
	velocity() {
		const samples = this.press.samples;
		const last = samples[ samples.length - 1 ];
		const first = samples.find( ( one ) => last.t - one.t <= 70 ) || last;
		const dt = Math.max( 8 , last.t - first.t ) / 1000;
		return { x: ( last.x - first.x ) / dt , y: ( last.y - first.y ) / dt };
	},

	overTable( y ) { return y < this.element.getBoundingClientRect().top; },

	onMove( event ) {
		const press = this.press;
		if ( !press || event.pointerId !== press.pointer ) return;
		this.sample( event );
		if ( !press.body ) {
			if ( Math.hypot( event.clientX - press.x , event.clientY - press.y ) < 6 || !this.playable( press.id ) ) return;
			press.card.classList.remove( "is-pressed" );
			press.body = Fling.create( press.id , press.card.getBoundingClientRect() , press.card.offsetWidth , this.tiltOf( press.card ) );
			Fling.grab( press.body , press.x , press.y );
			press.card.classList.add( "is-held-out" );
			this.selected = null;
			this.paint();
		}
		const lean = Math.max( -16 , Math.min( 16 , this.velocity().x * 0.012 ) );
		Fling.follow( press.body , event.clientX , event.clientY , lean , 1.12 );
		Dom.get( "felt" ).classList.toggle( "is-drop-ready" , this.overTable( event.clientY ) );
	},

	onUp( event ) {
		const press = this.press;
		if ( !press || event.pointerId !== press.pointer ) return;
		const speed = this.velocity();
		this.press = null;
		press.card.classList.remove( "is-pressed" );
		Dom.get( "felt" ).classList.remove( "is-drop-ready" );
		if ( !press.body ) this.tap( press.id );
		else if ( ( this.overTable( event.clientY ) || speed.y < -650 ) && this.playable( press.id ) ) this.launch( press.id , press.body , speed );
		else this.giveBack( press.id , press.body , speed );
	},

	onCancel( event ) {
		if ( this.press && event.pointerId === this.press.pointer ) this.drop();
	},

	// Whatever is held goes back to the hand.
	drop() {
		const press = this.press;
		this.press = null;
		press.card.classList.remove( "is-pressed" );
		Dom.get( "felt" ).classList.remove( "is-drop-ready" );
		if ( press.body ) this.giveBack( press.id , press.body , { x: 0 , y: 0 } );
	},

	async giveBack( id , body , speed ) {
		const node = this.nodes.get( id );
		if ( node && node.isConnected ) {
			const rect = node.getBoundingClientRect();
			await Fling.throwTo( body , { cx: rect.left + rect.width / 2 , cy: rect.top + rect.height / 2 , r: this.tiltOf( node ) } , speed );
			node.classList.remove( "is-held-out" );
		}
		Fling.remove( body );
	},

	// ---- playing -------------------------------------------------------------

	tap( id ) {
		if ( !this.playable( id ) ) {
			const node = this.nodes.get( id );
			if ( node && this.legal.size ) Motion.animate( node , [ { translate: "0 0" } , { translate: "-5px 0" } , { translate: "5px 0" } , { translate: "0 0" } ] , { duration: 240 } );
			return;
		}
		if ( this.selected !== id ) {
			CardKeys.clear();
			this.selected = id;
			this.paint();
			return;
		}
		const node = this.nodes.get( id );
		const rect = node.getBoundingClientRect();
		const slot = Table.pileSlot();
		const dx = slot.cx - rect.left - rect.width / 2;
		const dy = slot.cy - rect.top - rect.height / 2;
		const reach = Math.max( 1 , Math.hypot( dx , dy ) );
		this.launch( id , Fling.create( id , rect , node.offsetWidth , this.tiltOf( node ) ) , { x: dx / reach * 1500 , y: dy / reach * 1500 } );
	},

	// Into the pile. The fan closes up at once, and the move goes to the server
	// while the card is still in the air.
	async launch( id , body , speed ) {
		const node = this.nodes.get( id );
		node.classList.remove( "is-held-out" );
		this.selected = null;
		this.launching.add( id );
		this.order = this.order.filter( ( card ) => card !== id );
		this.paint();
		this.layout();
		const slot = Table.pileSlot();
		const landed = Fling.throwTo( body , { cx: slot.cx , cy: slot.cy , r: slot.r , s: slot.width / body.w } , speed );
		const stayed = await this.play( id , landed );
		if ( stayed || !this.nodes.has( id ) ) {
			Fling.remove( body );
			return;
		}
		this.launching.delete( id );
		this.order = this.sorted( Table.view.hand ).filter( ( card ) => this.nodes.has( card ) && !this.launching.has( card ) );
		this.layout();
		node.classList.add( "is-held-out" );
		this.paint();
		await this.giveBack( id , body , { x: 0 , y: 0 } );
	},

	// The keyboard: the next card that can be played, lifted and focused, so
	// Enter plays it. False when there is none.
	step( delta ) {
		const open = this.order.filter( ( id ) => this.playable( id ) );
		if ( !open.length ) return false;
		const at = open.indexOf( this.selected );
		const id = at < 0 ? open[ delta > 0 ? 0 : open.length - 1 ] : open[ ( at + delta + open.length ) % open.length ];
		this.pick( id );
		return true;
	},

	// Lifts a card, or none, and gives it the focus.
	pick( id ) {
		const focused = document.activeElement;
		if ( id ) this.nodes.get( id ).focus( { preventScroll: true } );
		else if ( this.element.contains( focused ) ) focused.blur();
		this.selected = id;
		this.paint();
	},
};
