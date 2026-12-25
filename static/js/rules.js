// The cards on the Rules screen: each kind drawn, with what it does.
const Rules = {
	list: [ [ "R7a" , "number" ] , [ "YSa" , "skip" ] , [ "GVa" , "reverse" ] , [ "BDa" , "draw_two" ] , [ "Wa" , "wild" ] , [ "Fa" , "wild_four" ] ],

	init() {
		Cards.init();
		Dom.swap( Dom.get( "rules-cards" ) , ...this.list.map( ( [ id , key ] ) => Dom.el( "div" , { class: "rules-card" , children: [
			Cards.el( id ),
			Dom.el( "div" , { children: [ Dom.el( "dt" , { text: I18n.get( "rules.cards." + key + "_name" ) } ) , Dom.el( "dd" , { class: "mb-0" , text: I18n.get( "rules.cards." + key ) } ) ] } ),
		] } ) ) );
	},
};
