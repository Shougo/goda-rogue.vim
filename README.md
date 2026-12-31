<p align="center">
  <img src="assets/title.gif" width="800" alt="The title screen of the game: GODA ROGUE between two torches in a cave; under it 主 walks to the stairs, defeating a monster of each rank">
</p>

# goda-rogue.vim

A roguelike in Vim and Neovim on
[goda.vim](https://github.com/Shougo/goda.vim). It looks like `rogue`, with no
images: the map is drawn with full-width characters, enemies are kanji, and
their rank is their color.

```
＃＃＃＃＃＃＃＃＃＃＃＃＃
＃．．．．．．．．鼠．．＃　　主  you
＃．．主．．．．．．．．．　　段  the stairs down
＃．．．．草．．．蛇．．＃　　草  an item (a grass)
＃．鬼．．．．．．．．段＃　　鼠 蛇 鬼 竜  enemies: green, blue,
＃．．．．．．竜．．．．＃　　            purple, red by rank
＃＃＃＃＃＃＃＃＃＃＃＃＃
```

> Status: version 0.5.0. The dungeons are balanced, from はじまりの洞窟 (30
> floors), to begin with, to 修羅の洞窟 (99 floors), the hardest: the stars in
> the menu tell how hard each is. The messages are in Japanese, or in English
> (`call goda_rogue#set_option('language', 'en')`); the names of items and
> monsters stay Japanese. The walls, the mini-map and the traces of arrows and
> fire are in braille characters; with a font without them,
> `call goda_rogue#set_option('braille', v:false)`.

What there is: floors made from a seed (big rooms, mazes, monster houses,
shops to buy from, sell to or steal from), 69 families of monsters in up to
four ranks (27 of them in はじまりの洞窟), shopkeepers and their watchdogs
among them, weapons and shields with seals, up to two bracelets, grasses,
scrolls, staffs, pots and food to identify, curses and blessings, traps,
hunger, allies, and the wind that ends a run lingering on a floor. A run can
be suspended and resumed, and watched again as a replay; bots play the
dungeons to show how they play, and to compare with your run. Challenges are
rules to play a run by (no synthesis, at most so much max HP, ...), and
problems are scenes to solve (a floor, an inventory and a goal). Your own
dungeons, challenges and problems can be added as data files.

## Requirements

- Vim 9.1 or Neovim 0.11
- Go 1.26 (to build the binary)
- [goda.vim](https://github.com/Shougo/goda.vim) 0.16.0 or later

## Usage

There are no default mappings: map the actions in the game buffer (its
filetype is `goda-rogue`). `:help goda-rogue-actions` lists the actions;
with none mapped, the game tells where the examples are when it starts.
`<nowait>` keeps a key from waiting for a longer mapping of yours that begins
with it (`<Space>` is often one). For example:

```vim
autocmd FileType goda-rogue call s:goda_rogue_settings()
function s:goda_rogue_settings() abort
  const dirs = #{h: 'left', j: 'down', k: 'up', l: 'right',
        \ y: 'upleft', u: 'upright', b: 'downleft', n: 'downright'}
  for [key, dir] in items(dirs)
    execute $'nnoremap <buffer><nowait> {key} <Cmd>call goda_rogue#do("move", "{dir}")<CR>'
    execute $'nnoremap <buffer><nowait> g{key} <Cmd>call goda_rogue#do("turn", "{dir}")<CR>'
    execute $'nnoremap <buffer><nowait> {key->toupper()} <Cmd>call goda_rogue#do("dash", "{dir}")<CR>'
    execute $'nnoremap <buffer><nowait> z{key} <Cmd>call goda_rogue#do("rush", "{dir}")<CR>'
  endfor
  nnoremap <buffer><nowait> <Space> <Cmd>call goda_rogue#do('attack')<CR>
  " Face an enemy next to the player (again: the next one).
  nnoremap <buffer><nowait> t <Cmd>call goda_rogue#do('turn')<CR>
  nnoremap <buffer><nowait> . <Cmd>call goda_rogue#do('wait')<CR>
  nnoremap <buffer><nowait> > <Cmd>call goda_rogue#do('stairs')<CR>
  nnoremap <buffer><nowait> i <Cmd>call goda_rogue#do('inventory')<CR>
  " What is under the player: the item, a found trap or the stairs.
  nnoremap <buffer><nowait> ; <Cmd>call goda_rogue#do('foot')<CR>
  nnoremap <buffer><nowait> , <Cmd>call goda_rogue#do('pickup')<CR>
  nnoremap <buffer><nowait> f <Cmd>call goda_rogue#do('shoot')<CR>
  nnoremap <buffer><nowait> x <Cmd>call goda_rogue#do('look')<CR>
  nnoremap <buffer><nowait> c <Cmd>call goda_rogue#do('catalog')<CR>
  nnoremap <buffer><nowait> e <Cmd>call goda_rogue#do('monsters')<CR>
  nnoremap <buffer><nowait> E <Cmd>call goda_rogue#zukan()<CR>
  nnoremap <buffer><nowait> o <Cmd>call goda_rogue#do('order')<CR>
  nnoremap <buffer><nowait> w <Cmd>call goda_rogue#memo()<CR>
  nnoremap <buffer><nowait> W <Cmd>call goda_rogue#memo('all')<CR>
  nnoremap <buffer><nowait> m <Cmd>call goda_rogue#do('map')<CR>
  nnoremap <buffer><nowait> ) <Cmd>call goda_rogue#do('map', '+')<CR>
  nnoremap <buffer><nowait> ( <Cmd>call goda_rogue#do('map', '-')<CR>
  nnoremap <buffer><nowait> I <Cmd>call goda_rogue#do('items')<CR>
  nnoremap <buffer><nowait> v <Cmd>call goda_rogue#do('messages')<CR>
  nnoremap <buffer><nowait> X <Cmd>call goda_rogue#do('sights')<CR>
  nnoremap <buffer><nowait> M <Cmd>call goda_rogue#do('log')<CR>
  nnoremap <buffer><nowait> S <Cmd>call goda_rogue#suspend()<CR>
  " A bot plays the run on; again (or any key), the player again.
  nnoremap <buffer><nowait> a <Cmd>call goda_rogue#bot_play()<CR>
  " Watching a replay or a bot: pause, step, ten steps, to the end.
  nnoremap <buffer><nowait> p <Cmd>call goda_rogue#replay_pause()<CR>
  nnoremap <buffer><nowait> ] <Cmd>call goda_rogue#replay_step()<CR>
  nnoremap <buffer><nowait> } <Cmd>call goda_rogue#replay_step(10)<CR>
  nnoremap <buffer><nowait> G <Cmd>call goda_rogue#replay_step(-1)<CR>
  " Twice as fast, half as fast (the bot playing the run too).
  nnoremap <buffer><nowait> + <Cmd>call goda_rogue#replay_speed('*2')<CR>
  nnoremap <buffer><nowait> - <Cmd>call goda_rogue#replay_speed('/2')<CR>
endfunction
```

Then:

```vim
" Choose a dungeon, and start (or resume a suspended run).
call goda_rogue#start()
" The same seed makes the same floors (also from the menu of a dungeon).
call goda_rogue#start(#{dungeon: 'cave', seed: 'vim'})
" The seed of the run, to share: another version that makes other floors tells.
call goda_rogue#share_seed()
" Keep the replay of the last run, and watch it.
call goda_rogue#replay(goda_rogue#save_replay())
" Watch a bot play (also from the menu of a dungeon).
call goda_rogue#watch_bot(#{dungeon: 'cave'})
" Where would a bot have played the last run another way?
call goda_rogue#compare_bot()
" The records of the finished runs, the best first.
call goda_rogue#records()
" The book of the monsters: their pictures, numbers and abilities.
call goda_rogue#zukan()
```

The binary is built on the first start (it takes a while), into a cache
directory. `:help goda-rogue-playing` tells how to play a first run, and
`:help goda-rogue` everything else.

## Dungeons

Dungeons are data: tab-separated text files in `rogue/dungeons/{id}/`
(monsters, which floors they appear on, items, rules, growth tables).
Among them: `cave` (はじまりの洞窟, 30 floors, or a course of its first 10),
`far` (果ての洞窟, a course of 50 floors and one of 99) and `forget`
(物忘れの迷宮, 30 floors, where what is identified is forgotten). A dungeon
can be based on another and have only the files that differ. Your own
dungeons go in the data directory, as `user/{name}`, and are in the menu
with the others.
See `:help goda-rogue-dungeons` and `:help goda-rogue-user-dungeons`.

To see how a dungeon plays, let bots play it many times:

```sh
go run ./cmd/analyze -dungeon cave -runs 200
```

`-dungeon` takes the directory of your own dungeon too, and `-stars` tells
how hard its courses are (`:help goda-rogue-difficulty`).

To see what an edit of the tables changed, before and after (`-against` takes
a git revision, or a copy of the dungeon's directory):

```sh
# How often each monster and item appears, floor by floor.
go run ./cmd/floors -dungeon cave -monsters -items -against HEAD
# How often the bot clears it, and whether that is more than chance.
go run ./cmd/analyze -dungeon cave -bots careful -runs 400 -against HEAD
```

## Reporting a bug, sending a run

Please open an issue with the form "Bug report", or "Run report" to send
the replay of a run (cleared or not): the replays tell how far players get
and what defeats them, for the balance of the dungeons.

`:echo goda_rogue#save_replay()` saves the replay of the last run and prints
its path: it replays the run exactly, with the seed and the version in it.
GitHub does not take `.replay` files: rename it to `.txt` (or zip it) to
attach it.

Impressions are welcome too, as an issue or on social media.

## License

MIT, see [LICENSE](LICENSE).
