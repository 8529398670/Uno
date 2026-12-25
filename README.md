# Uno

A web server for playing UNO with friends or computer players: 2-10 at a table,
to 500 points, 200, or a single round. Written in Go, with a JSON API and MCP
tools.

The official rules are the default, including calling UNO, catching whoever
forgets, and challenging a Wild draw four. Each table can switch on:

| House rule | What it does |
|---|---|
| Stacking | Answer a +2 with a +2, or a +4 with a +4, and pass the pile on |
| Seven-Zero | A 7 swaps hands with a player you pick, a 0 passes every hand along |
| Jump-in | Play an identical card out of turn |
| Draw until you can play | One press draws until a card fits |
| Automatic UNO | UNO is called for everyone, and nobody can be caught |

The app's Rules screen explains them all. Tables have bots at three levels,
chat, and a replay of every move.

A card can be played by typing it (`9`, `g9`, `+4`) or picking it with the arrow
keys, then Enter; with none picked, Enter draws, then keeps the card. Space calls UNO; the Shortcuts screen lists every key. Each
move stays up 2 seconds before a bot plays: everyone has a default for the tables
they open (Account > **Playing**), and the host can change a table's at any time
(Options > **Time between moves**). The host can undo and redo moves, and can let everyone at the table do it too (Options > **Let everyone
undo**). Bots wait after an undo until someone moves or presses Resume.

```bash
scripts/run.sh       # build and run from this checkout
scripts/login.sh     # print the owner's login link
docker/run.sh        # run in Docker, for anything long-lived
```

One server can hold several instances, each a separate set of accounts and data.
The owner can let instances play together (Instances > **Plays with**): their
players then share tables, chat, direct messages and the list of people, while
accounts, settings and admins stay each instance's own.

Settings are in `config/config.yaml`, created on first run;
`config/config.example.yaml` explains each one.

| Folder | What |
|---|---|
| `server/` | The Go code; the game itself is `server/engine/` |
| `static/` | The browser side; the table is `table.js`, `hand.js` and `cards.js` |
| `config/` | Settings, UI text (`language.yaml`) and the generated API reference |
| `scripts/`, `docker/` | Building, running, checking |
