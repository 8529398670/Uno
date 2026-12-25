package engine

// The points a game can be played to. TargetRound is a single round.
const (
	TargetRound   = 0
	TargetShort   = 200
	TargetDefault = 500
)

// Options are a table's rules, chosen when it is made. The zero value of each
// switch is the official rule.
type Options struct {
	Target    int  `json:"target" jsonschema:"enum=0,enum=200,enum=500" jsonschema_description:"The points that win the game; 0 plays a single round."`
	Stacking  bool `json:"stacking" jsonschema_description:"A +2 may be answered with a +2 and a +4 with a +4, passing the growing pile on."`
	SevenZero bool `json:"seven_zero" jsonschema_description:"A 7 swaps hands with a player you name; a 0 passes every hand along in the direction of play."`
	JumpIn    bool `json:"jump_in" jsonschema_description:"A card with the same color and face as the one on top may be played out of turn."`
	DrawUntil bool `json:"draw_until" jsonschema_description:"Drawing goes on until a card can be played."`
	AutoUno   bool `json:"auto_uno" jsonschema_description:"UNO is called for everybody, and nobody can be caught."`
}

// DefaultOptions is the official rules.
func DefaultOptions() ( options Options ) {
	options.Target = TargetDefault
	return
}

// ValidTarget is whether a game can be played to target.
func ValidTarget( target int ) ( valid bool ) {
	valid = target == TargetRound || target == TargetShort || target == TargetDefault
	return
}

// Normalize is options with anything unknown put back to its default.
func ( options Options ) Normalize() ( result Options ) {
	result = options
	if !ValidTarget( result.Target ) { result.Target = TargetDefault }
	return
}
