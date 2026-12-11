The rates of the deck of the built-in dungeons (rogue/deckrates.go): a
file <dungeon ID>.tsv each, written by

	go run ./cmd/analyze -dungeon <ID> -bots careful -hands -rates rogue/deckrates/<ID>.tsv

(the cave with -runs 200, far with the 100 runs of analyze; gogo with
-course 10f, gogofar and gogofar5 with -course 20f, -runs 200 each,
2026-12-11: their own, as their base's scored the hands on the fights of
the shallower floors of the base).

A dungeon with none uses those of its base (header.txt 元).

How the scores of the hands tell the deaths (on other seeds than those of
the rates):

	go run ./cmd/analyze -dungeon <ID> -bots careful -hands -ground -seed ground -runs 200
