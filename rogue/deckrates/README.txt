The rates of the deck of the built-in dungeons (rogue/deckrates.go): a
file <dungeon ID>.tsv each, written by

	go run ./cmd/analyze -dungeon <ID> -bots careful -hands -rates rogue/deckrates/<ID>.tsv

(the cave with -runs 200, the others with the 100 runs of analyze).

A dungeon with none uses those of its base (header.txt 元).

How the scores of the hands tell the deaths (on other seeds than those of
the rates):

	go run ./cmd/analyze -dungeon <ID> -bots careful -hands -ground -seed ground -runs 200
