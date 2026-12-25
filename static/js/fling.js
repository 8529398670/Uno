// A card being held or thrown: one loose element over everything, moved by
// springs. While held it stays under the finger at the point it was grabbed
// and swings with the movement; let go, it keeps the hand's speed and settles
// where it is going. Position, tilt and size are custom properties that
// css/table.css turns into a transform.
const Motion = {
	reduced() { return window.matchMedia( "(prefers-reduced-motion: reduce)" ).matches; },

	// element.animate as a promise that never fails, and is over at once when
	// the device asks for less motion.
	animate( element , frames , options ) {
		if ( !element || this.reduced() ) return Promise.resolve();
		return element.animate( frames , options ).finished.catch( () => {} );
	},
};

const Fling = {
	// Stiffness and damping, slightly under-damped: a small quick settle.
	move: { k: 240 , c: 25 },
	tilt: { k: 320 , c: 22 },
	size: { k: 380 , c: 30 },

	// id is the card (null is face down), rect where it is now, width its width
	// before any tilt, rotation its tilt in degrees.
	create( id , rect , width , rotation ) {
		const height = width * 1.4;
		const body = {
			el: Cards.el( id , { class: "held-card" } ) , w: width,
			x: rect.left + rect.width / 2 - width / 2 , y: rect.top + rect.height / 2 - height / 2 , r: rotation || 0 , s: 1,
			vx: 0 , vy: 0 , vr: 0 , vs: 0,
			ox: width / 2 , oy: height / 2,
			mode: "held" , target: null , lean: 0 , scale: 1.1 , frame: 0 , last: 0 , done: null,
		};
		Dom.vars( body.el , { "card-w": width + "px" } );
		body.el.setAttribute( "aria-hidden" , "true" );
		document.body.appendChild( body.el );
		this.draw( body );
		return body;
	},

	draw( body ) {
		Dom.vars( body.el , {
			fx: body.x.toFixed( 2 ) + "px" , fy: body.y.toFixed( 2 ) + "px" , fr: body.r.toFixed( 2 ) + "deg" , fs: body.s.toFixed( 4 ),
			fox: body.ox.toFixed( 1 ) + "px" , foy: body.oy.toFixed( 1 ) + "px",
		} );
	},

	// Moves the pivot without the card visibly moving.
	pivot( body , ox , oy ) {
		const dx = ox - body.ox;
		const dy = oy - body.oy;
		const angle = body.r * Math.PI / 180;
		const cos = Math.cos( angle ) * body.s;
		const sin = Math.sin( angle ) * body.s;
		body.x += cos * dx - sin * dy - dx;
		body.y += sin * dx + cos * dy - dy;
		body.ox = ox;
		body.oy = oy;
	},

	grab( body , x , y ) {
		this.pivot( body , x - body.x , y - body.y );
		body.el.classList.add( "is-held" );
		this.run( body );
	},

	follow( body , x , y , lean , scale ) {
		body.x = x - body.ox;
		body.y = y - body.oy;
		body.lean = lean;
		body.scale = scale;
	},

	// Lets go toward target { cx , cy , r , s } at velocity { x , y } in px/s;
	// resolves once it is there.
	throwTo( body , target , velocity ) {
		this.pivot( body , body.w / 2 , body.w * 0.7 );
		body.mode = "flying";
		body.el.classList.remove( "is-held" );
		body.target = { x: target.cx - body.w / 2 , y: target.cy - body.w * 0.7 , r: target.r || 0 , s: target.s || 1 };
		const speed = Math.hypot( velocity.x , velocity.y );
		const cap = speed > 4000 ? 4000 / speed : 1;
		body.vx = velocity.x * cap;
		body.vy = velocity.y * cap;
		body.vr += Math.max( -500 , Math.min( 500 , velocity.x * cap * 0.12 ) );
		if ( Motion.reduced() ) {
			this.arrive( body );
			return Promise.resolve();
		}
		return new Promise( ( resolve ) => {
			body.done = resolve;
			body.started = performance.now();
			// A tab in the background draws no frames; the card still gets there.
			body.timer = setTimeout( () => this.arrive( body ) , 1600 );
			this.run( body );
		} );
	},

	run( body ) {
		if ( body.frame ) return;
		body.last = performance.now();
		const tick = ( now ) => {
			body.frame = 0;
			if ( !body.el.isConnected || body.mode === "still" ) return;
			// Small fixed steps keep a stiff spring stable on a slow frame.
			for ( let left = Math.min( 0.05 , Math.max( 0 , now - body.last ) / 1000 ); left > 0; left -= 1 / 240 ) this.step( body , Math.min( left , 1 / 240 ) );
			body.last = now;
			this.draw( body );
			if ( body.mode === "flying" && ( this.settled( body ) || now - body.started > 1400 ) ) this.arrive( body );
			else body.frame = requestAnimationFrame( tick );
		};
		body.frame = requestAnimationFrame( tick );
	},

	step( body , dt ) {
		const pull = ( key , target , spring ) => {
			body[ "v" + key ] += ( -spring.k * ( body[ key ] - target ) - spring.c * body[ "v" + key ] ) * dt;
			body[ key ] += body[ "v" + key ] * dt;
		};
		const flying = body.mode === "flying";
		if ( flying ) {
			pull( "x" , body.target.x , this.move );
			pull( "y" , body.target.y , this.move );
		}
		pull( "r" , flying ? body.target.r : body.lean , this.tilt );
		pull( "s" , flying ? body.target.s : body.scale , this.size );
	},

	settled( body ) {
		const to = body.target;
		return Math.abs( body.x - to.x ) < 0.4 && Math.abs( body.y - to.y ) < 0.4 && Math.abs( body.vx ) < 12 && Math.abs( body.vy ) < 12
			&& Math.abs( body.r - to.r ) < 0.3 && Math.abs( body.s - to.s ) < 0.004;
	},

	arrive( body ) {
		if ( body.mode === "still" ) return;
		if ( body.target ) Object.assign( body , body.target );
		body.mode = "still";
		clearTimeout( body.timer );
		this.draw( body );
		if ( body.done ) body.done();
		body.done = null;
	},

	remove( body ) {
		if ( body.frame ) cancelAnimationFrame( body.frame );
		clearTimeout( body.timer );
		body.mode = "still";
		if ( body.done ) body.done();
		body.done = null;
		body.el.remove();
	},
};
