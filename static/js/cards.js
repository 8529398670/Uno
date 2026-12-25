// The deck, drawn once as SVG <symbol>s in a hidden sprite and reused
// everywhere with <use>, so a full table is cheap to redraw on a phone.
//
// Card ids are the server's (server/engine/cards.go): "R7a", "GDb", "Wa",
// "Fc". The last letter only tells copies apart, so a face is the rest.
// Every color also has a shape of its own, so the cards can be told apart
// without seeing the color. The paints are tokens in css/table.css.
const Cards = {
	colors: [ "R" , "Y" , "G" , "B" ],
	faces: [ "0" , "1" , "2" , "3" , "4" , "5" , "6" , "7" , "8" , "9" , "S" , "V" , "D" ],
	font: "ui-rounded, 'SF Pro Rounded', 'Arial Rounded MT Bold', system-ui, sans-serif",

	// { face: "R7" , color: "R" , kind: "7" }; a wild has no color.
	parse( id ) {
		const wild = id.charAt( 0 ) === "W" || id.charAt( 0 ) === "F";
		return wild ? { face: id.charAt( 0 ) , color: "" , kind: id.charAt( 0 ) } : { face: id.slice( 0 , 2 ) , color: id.charAt( 0 ) , kind: id.charAt( 1 ) };
	},

	wild( id ) { return this.parse( id ).color === ""; },

	colorName( color ) { return I18n.get( "cards.colors." + color ); },

	// "Red 7", "Green skip", "Wild".
	name( id ) {
		const card = this.parse( id );
		if ( !card.color ) return I18n.get( "cards.kinds." + card.kind );
		const kind = /[0-9]/.test( card.kind ) ? card.kind : I18n.get( "cards.kinds." + card.kind );
		return I18n.get( "cards.name" ).replace( "{color}" , this.colorName( card.color ) ).replace( "{kind}" , kind );
	},

	init() {
		if ( Dom.get( "card-sprite" ) ) return;
		const symbols = [ this.back() , this.wildFace( "W" ) , this.wildFace( "F" ) ];
		this.colors.forEach( ( color ) => {
			symbols.push( Dom.svg( "symbol" , { id: "mark-" + color , viewBox: "-50 -50 100 100" } , [ this.mark( color , 0 , 0 , 44 , "currentColor" ) ] ) );
			this.faces.forEach( ( kind ) => symbols.push( this.face( color , kind ) ) );
		} );
		document.body.appendChild( Dom.svg( "svg" , { id: "card-sprite" , class: "card-sprite" , width: 0 , height: 0 , "aria-hidden": "true" } , symbols ) );
	},

	symbol( id , children ) {
		return Dom.svg( "symbol" , { id: "card-" + id , viewBox: "0 0 250 350" } , children );
	},

	text( value , x , y , size , fill ) {
		const node = Dom.svg( "text" , { x: x , y: y , fill: fill , "font-family": this.font , "font-weight": 800 , "font-size": size , "text-anchor": "middle" } );
		node.textContent = value;
		return node;
	},

	// A color's shape: triangle, star, diamond, circle.
	mark( color , x , y , r , fill ) {
		const points = ( list ) => list.map( ( [ a , b ] ) => ( x + a * r ).toFixed( 1 ) + "," + ( y + b * r ).toFixed( 1 ) ).join( " " );
		if ( color === "B" ) return Dom.svg( "circle" , { cx: x , cy: y , r: r * 0.86 , fill: fill } );
		if ( color === "G" ) return Dom.svg( "polygon" , { points: points( [ [ 0 , -1 ] , [ 0.85 , 0 ] , [ 0 , 1 ] , [ -0.85 , 0 ] ] ) , fill: fill } );
		if ( color === "R" ) return Dom.svg( "polygon" , { points: points( [ [ 0 , -0.95 ] , [ 0.98 , 0.75 ] , [ -0.98 , 0.75 ] ] ) , fill: fill } );
		const star = [];
		for ( let i = 0; i < 10; i++ ) {
			const reach = i % 2 ? 0.46 : 1.05;
			star.push( [ Math.sin( i * Math.PI / 5 ) * reach , -Math.cos( i * Math.PI / 5 ) * reach ] );
		}
		return Dom.svg( "polygon" , { points: points( star ) , fill: fill } );
	},

	// The picture for a kind, centred on x, y and about 2 * r across.
	sign( kind , x , y , r , ink ) {
		const line = { fill: "none" , stroke: ink , "stroke-width": r * 0.26 , "stroke-linecap": "round" , "stroke-linejoin": "round" };
		if ( kind === "S" ) {
			const d = r * 0.8 * Math.SQRT1_2;
			return Dom.svg( "g" , {} , [
				Dom.svg( "circle" , Object.assign( { cx: x , cy: y , r: r * 0.8 } , line ) ),
				Dom.svg( "line" , Object.assign( { x1: x - d , y1: y + d , x2: x + d , y2: y - d } , line ) ),
			] );
		}
		if ( kind === "V" ) {
			const arrow = ( side ) => {
				const at = y + side * r * 0.42;
				const tip = x - side * r * 0.85;
				return Dom.svg( "path" , Object.assign( { d: "M" + ( x + side * r * 0.85 ) + " " + at + "H" + tip + "M" + ( tip + side * r * 0.4 ) + " " + ( at - r * 0.38 ) + "L" + tip + " " + at + "L" + ( tip + side * r * 0.4 ) + " " + ( at + r * 0.38 ) } , line ) );
			};
			return Dom.svg( "g" , {} , [ arrow( -1 ) , arrow( 1 ) ] );
		}
		const words = { D: "+2" , F: "+4" };
		const size = words[ kind ] ? r * 1.35 : r * 1.75;
		const parts = [ this.text( words[ kind ] || kind , x , y + size * 0.36 , size , ink ) ];
		// A 6 and a 9 are underlined, so neither is read upside down.
		if ( kind === "6" || kind === "9" ) parts.push( Dom.svg( "rect" , { x: x - r * 0.42 , y: y + r * 0.8 , width: r * 0.84 , height: r * 0.13 , rx: r * 0.06 , fill: ink } ) );
		return Dom.svg( "g" , {} , parts );
	},

	// Both corners: the kind over the color's shape. The left one is all that
	// shows of a card overlapped in a hand.
	corners( children ) {
		return [ Dom.svg( "g" , {} , children() ) , Dom.svg( "g" , { transform: "rotate(180 125 175)" } , children() ) ];
	},

	stock( fill ) {
		return Dom.svg( "rect" , { x: 2 , y: 2 , width: 246 , height: 346 , rx: 22 , fill: fill , stroke: "var(--card-edge)" , "stroke-width": 4 } );
	},

	// A number is on its color. The others are pale with a colored rim and
	// their name, so they stand apart from the numbers.
	face( color , kind ) {
		const main = "var(--card-" + color + ")";
		const ink = "var(--card-" + color + "-ink)";
		const over = "var(--card-" + color + "-on)";
		if ( !/[0-9]/.test( kind ) ) {
			return this.symbol( color + kind , [
				this.stock( "var(--card-paper)" ),
				Dom.svg( "rect" , { x: 13 , y: 13 , width: 224 , height: 324 , rx: 14 , fill: "none" , stroke: main , "stroke-width": 16 } ),
				this.sign( kind , 125 , 152 , kind === "D" ? 82 : 62 , ink ),
				this.word( kind , ink ),
				this.sign( kind , 50 , 50 , 22 , ink ),
				this.mark( color , 50 , 90 , 13 , main ),
				this.mark( color , 202 , 50 , 13 , main ),
			] );
		}
		return this.symbol( color + kind , [
			this.stock( main ),
			Dom.svg( "path" , { d: "M4 250C70 205 180 300 246 235V326a20 20 0 0 1-20 20H24a20 20 0 0 1-20-20Z" , fill: "var(--card-shade)" } ),
			Dom.svg( "circle" , { cx: 125 , cy: 175 , r: 84 , fill: "var(--card-paper)" } ),
			this.sign( kind , 125 , 175 , 62 , ink ),
		].concat( this.corners( () => [ this.sign( kind , 38 , 42 , 25 , over ) , this.mark( color , 38 , 90 , 13 , over ) ] ) ) );
	},

	// A card's name across its foot, no wider than the card.
	word( kind , ink ) {
		const value = I18n.get( "cards.words." + kind );
		const node = this.text( value , 125 , 276 , Math.min( 42 , 250 / Math.max( 1 , value.length ) ) , ink );
		node.setAttribute( "letter-spacing" , 1 );
		return node;
	},

	// The four colors around a point, reaching w and h from it, with rounded
	// outer corners: a wild's rim, and the icon on the back.
	tiles( x , y , w , h , r ) {
		return [ [ "R" , 1 , 1 ] , [ "Y" , -1 , 1 ] , [ "B" , 1 , -1 ] , [ "G" , -1 , -1 ] ].map( ( [ color , across , down ] ) => Dom.svg( "path" , {
			d: "M0 0H" + -w + "V" + ( r - h ) + "a" + r + " " + r + " 0 0 1 " + r + " " + -r + "H0Z" , transform: "translate(" + x + " " + y + ") scale(" + across + " " + down + ")" , fill: "var(--card-" + color + ")" } ) );
	},

	// Four quarters, each a color with its shape.
	wheel( x , y , r ) {
		const quarter = ( color , i ) => {
			const from = i * Math.PI / 2;
			const at = ( angle , reach ) => [ x + Math.cos( angle ) * reach , y + Math.sin( angle ) * reach ];
			const [ ax , ay ] = at( from , r );
			const [ bx , by ] = at( from + Math.PI / 2 , r );
			const [ mx , my ] = at( from + Math.PI / 4 , r * 0.62 );
			return [ Dom.svg( "path" , { d: "M" + x + " " + y + "L" + ax + " " + ay + "A" + r + " " + r + " 0 0 1 " + bx + " " + by + "Z" , fill: "var(--card-" + color + ")" , stroke: "var(--card-paper)" , "stroke-width": r * 0.05 } ),
				this.mark( color , mx , my , r * 0.2 , "var(--card-" + color + "-on)" ) ];
		};
		return Dom.svg( "g" , {} , this.colors.map( quarter ).flat() );
	},

	wildFace( kind ) {
		const ink = "var(--card-night)";
		const four = kind === "F";
		return this.symbol( kind , [
			this.stock( "var(--card-paper)" ),
			...this.tiles( 125 , 175 , 121 , 171 , 20 ),
			Dom.svg( "rect" , { x: 21 , y: 21 , width: 208 , height: 308 , rx: 9 , fill: "var(--card-paper)" } ),
			four ? this.sign( "F" , 125 , 152 , 82 , ink ) : this.wheel( 125 , 152 , 60 ),
			this.word( kind , ink ),
			four ? this.sign( "F" , 50 , 50 , 21 , ink ) : this.text( "W" , 48 , 60 , 28 , ink ),
			this.wheel( 48 , 88 , 13 ),
		] );
	},

	// The app's icon (server/brand), small.
	back() {
		return this.symbol( "back" , [
			this.stock( "var(--card-night)" ),
			...this.tiles( 125 , 175 , 45 , 45 , 21 ),
			Dom.svg( "circle" , { cx: 125 , cy: 175 , r: 29 , fill: "var(--card-paper)" } ),
			Dom.svg( "path" , { d: "M116 162V179A9 9 0 0 0 134 179V162" , fill: "none" , stroke: "var(--card-night)" , "stroke-width": 9 , "stroke-linecap": "round" } ),
		] );
	},

	picture( symbol , box ) {
		return Dom.svg( "svg" , { viewBox: box || "0 0 250 350" , "aria-hidden": "true" , focusable: "false" } , [ Dom.svg( "use" , { href: "#" + symbol } ) ] );
	},

	// A color's shape on its own, in the color of the text around it.
	shape( color ) {
		const node = this.picture( "mark-" + color , "0 0 100 100" );
		node.setAttribute( "class" , "card-shape" );
		return node;
	},

	// A card for the table; face down with no id. options: tag, class.
	el( id , options ) {
		const settings = options || {};
		const attrs = id ? { "data-card": id , "aria-label": this.name( id ) , title: this.name( id ) } : {};
		if ( settings.tag === "button" ) attrs.type = "button";
		else if ( id ) attrs.role = "img";
		else attrs[ "aria-hidden" ] = "true";
		return Dom.el( settings.tag || "span" , { class: "playing-card" + ( settings.class ? " " + settings.class : "" ) , attrs: attrs,
			children: [ this.picture( "card-" + ( id ? this.parse( id ).face : "back" ) ) ] } );
	},
};
